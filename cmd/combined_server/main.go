package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/alexflint/go-arg"
	"github.com/kipitix/gracedown"
	"github.com/kipitix/growscada/internal/server/application"
	runtimeapp "github.com/kipitix/growscada/internal/server/application/runtime"
	"github.com/kipitix/growscada/internal/server/domain/event"
	"github.com/kipitix/growscada/internal/server/domain/settings"
	"github.com/kipitix/growscada/internal/server/infrastructure/postgres/outbox"
	"github.com/kipitix/growscada/internal/server/infrastructure/postgres/repositories"
	runtimepg "github.com/kipitix/growscada/internal/server/infrastructure/postgres/runtime"
	"github.com/kipitix/growscada/internal/server/inprocess"
	"github.com/kipitix/growscada/internal/server/interface/eventbus"
	"github.com/kipitix/growscada/internal/server/interface/pwaserve"
	"github.com/kipitix/growscada/internal/server/interface/restapi"
	"github.com/kipitix/growscada/internal/server/interface/ui/root"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	_ "github.com/lib/pq"
)

// apiPort is the port of the REST API, where the UI looks for it unless told
// otherwise (PUBLIC_API_URL).
const apiPort = "9090"

// runtimeEventsQueueSize is how many tag_updated and deployment_created wait
// for the SSE fan-out before the Runtime node's write waits for room.
const runtimeEventsQueueSize = 1024

// iconSmall and iconLarge are the PWA icons served from web/; the Makefile and
// the Dockerfile copy the same files.
const (
	iconSmall = "/web/icon-192.png"
	iconLarge = "/web/icon-512.png"
)

// serverArgs is the server's command-line/environment configuration.
type serverArgs struct {
	MaxSSEClients int    `arg:"env:MAX_SSE_CLIENTS" default:"100" help:"maximum number of concurrent SSE event-stream connections"`
	DatabaseURL   string `arg:"env:DATABASE_URL" default:"postgres://growscada:growscada@localhost:5432/growscada?sslmode=disable" help:"PostgreSQL connection string"`
	PublicAPIURL  string `arg:"env:PUBLIC_API_URL" help:"REST API URL as the browser reaches it; default: port 9090 on the host the UI was loaded from"`
}

type slogAdapter struct{}

func (slogAdapter) Println(v ...any) {
	slog.Info(fmt.Sprint(v...))
}

func main() {
	// Server setup for serving the client-side app (PWA)
	app.Route("/", func() app.Composer {
		r := root.NewRoot(apiURL())
		return r
	})

	// Required go-app framework call to initialize the PWA
	app.RunWhenOnBrowser()

	var cliArgs serverArgs
	arg.MustParse(&cliArgs)

	// Create a graceful shutdown manager
	gracedownManager := gracedown.NewManager(gracedown.WithLogger(slogAdapter{}))

	// INFRASTRUCTURE COMPONENTS

	// Create database connection
	sqlDB, err := sql.Open("postgres", cliArgs.DatabaseURL)
	// Add hook to shutdown database connection
	gracedownManager.RegisterInfrastructure("Database", 15*time.Second, func(ctx context.Context) error {
		if sqlDB != nil {
			return sqlDB.Close()
		}
		return nil
	})
	// Check DB open error
	if err != nil {
		slog.Error("Database connection error", "error", err)
		emergencyExit(gracedownManager, gracedown.ExitIOErr)
	}
	// Check DB connection
	err = sqlDB.Ping()
	if err != nil {
		slog.Error("Database ping error", "error", err)
		emergencyExit(gracedownManager, gracedown.ExitIOErr)
	}

	// Create message broker connection
	// TODO
	// Add hook to shutdown message broker connection
	// Create event bus: the SSE stream's source of events
	eventBus := eventbus.NewEventBus()
	// Create the outbox dispatcher: it delivers the events of committed
	// changes to the event bus and enqueues the policies' jobs (ADR 0008).
	// Repositories wake it after each commit that wrote events
	dispatcher := outbox.NewDispatcher(sqlDB, eventBus.Publish)
	notifyDispatcher := repositories.NotifyOnCommit(dispatcher.Notify)
	projectRepository := repositories.NewProjectRepositoryPostgres(sqlDB, notifyDispatcher)
	// The libraries and the repositories of a library's Draft, opened per
	// Library (ADR 0007)
	libraryRepository := repositories.NewLibraryRepositoryPostgres(sqlDB, notifyDispatcher)
	widgetTypeRepositories := repositories.NewWidgetTypeRepositories(sqlDB)
	// The repositories of a Project's content (Tags, Scenes, Library Imports) are opened per
	// Project (ADR 0006) for reads; every write goes through the Drafts
	// (ADR 0016).
	projectScopes := repositories.NewProjectScopes(sqlDB, notifyDispatcher)
	draftRepository := repositories.NewDraftRepositoryPostgres(sqlDB, notifyDispatcher)
	// The per-user settings of the server (task 81, ADR 0024): one person's
	// view of the content, stored apart from it. Until authentication exists
	// every request acts as settings.SingleUser.
	userSettingsRepository := repositories.NewUserSettingsRepositoryPostgres(sqlDB)
	// The labels of the Organization (task 85_2; ADR 0025): metadata on saved
	// states, not content, written in one transaction of their own.
	labelRepository := repositories.NewLabelRepositoryPostgres(sqlDB, notifyDispatcher)
	// The one Organization the server runs with until Users exist
	organizationID, err := repositories.FindSoleOrganization(context.Background(), sqlDB)
	if err != nil {
		slog.Error("Organization error", "error", err)
		emergencyExit(gracedownManager, gracedown.ExitConfig)
	}
	// The Runtime node, in this process: the Tag states, the Deployments and
	// the Device Tokens (ADR 0011). It publishes tag_updated and
	// deployment_created to the event bus itself, bypassing the outbox, through
	// a queue: a Device's write or a Deploy does not wait for the SSE fan-out.
	// The Engineering node reaches it only through the RuntimeNode port.
	runtimeEvents := eventbus.NewAsyncPublisher(eventBus, runtimeEventsQueueSize)
	runtimeEventsCtx, stopRuntimeEvents := context.WithCancel(context.Background())
	runtimeEventsDone := make(chan struct{})
	go func() {
		runtimeEvents.Run(runtimeEventsCtx)
		close(runtimeEventsDone)
	}()
	tagStateService := runtimeapp.NewTagStateService(runtimepg.NewTagStateRepositoryPostgres(sqlDB), organizationID, runtimeEvents.Publish)
	deploymentService := runtimeapp.NewDeploymentService(runtimepg.NewDeploymentRepositoryPostgres(sqlDB), runtimeEvents.Publish)
	// The Device Tokens are the Runtime node's too: a Gateway authenticates
	// with one, and its management (issue, rotate, revoke) lives here
	deviceTokenService := runtimeapp.NewDeviceTokenService(runtimepg.NewDeviceTokenRepositoryPostgres(sqlDB))
	runtimeNode := inprocess.NewRuntimeNode(tagStateService, deviceTokenService, deploymentService)
	// The Journal is the Runtime node's operational record: its read side is
	// served to the API as it is, never through the RuntimeNode port (ADR 0019).
	journalService := runtimeapp.NewJournalService(runtimepg.NewJournalRepositoryPostgres(sqlDB))
	// Activity is the Runtime node's record of people's actions beside the
	// Journal and the in-memory presence registry of Operation's live stream
	// (task 47, ADR 0030). A Deployment clears every live highlight.
	activityService := runtimeapp.NewActivityService(runtimepg.NewActivityRepositoryPostgres(sqlDB), journalService, deploymentService)
	eventBus.Subscribe(event.EventTypeDeploymentCreated, func(e event.Event) {
		if created, ok := e.(runtimeapp.DeploymentCreatedEvent); ok {
			activityService.Reset(created.ProjectID().UUID())
		}
	})
	// The Operation read model is the Runtime node's too: it composes the
	// Journal position, the running Deployment and its Tag states in one answer
	// for the Player (task 43, ADR 0020). The Engineering node never reads it.
	checkpointRepository := runtimepg.NewCheckpointRepositoryPostgres(sqlDB)
	operationStateService := runtimeapp.NewOperationStateService(journalService, deploymentService, tagStateService, checkpointRepository)
	// Registry of the policies: changes spanning aggregates, run as jobs
	// apart from event delivery (ADR 0008)
	policyRunner := outbox.NewPolicyRunner(sqlDB, []application.Policy{
		application.NewLibraryCleanupPolicy(libraryRepository),
		application.NewProjectCleanupPolicy(projectRepository, draftRepository, runtimeNode),
	})
	dispatcher.SetPolicyRunner(policyRunner)
	dispatcherCtx, stopDispatcher := context.WithCancel(context.Background())
	dispatcherDone := make(chan struct{})
	go func() {
		dispatcher.Run(dispatcherCtx)
		close(dispatcherDone)
	}()
	// stopOutbox stops the dispatcher and delivers what is left in the outbox
	stopOutbox := func(ctx context.Context) {
		stopDispatcher()
		select {
		case <-dispatcherDone:
		case <-ctx.Done():
			slog.Error("Outbox dispatcher did not stop on shutdown", "error", ctx.Err())
			return
		}
		if _, err := dispatcher.DrainOnce(ctx); err != nil {
			slog.Error("Outbox not drained on shutdown", "error", err)
		}
	}
	// Run the policy jobs. On shutdown the job running is stopped and runs
	// again after the next start. It stops with the interface layer, so
	// before the database closes in the infrastructure layer
	policyCtx, stopPolicies := context.WithCancel(context.Background())
	policiesDone := make(chan struct{})
	go func() {
		policyRunner.Run(policyCtx)
		close(policiesDone)
	}()
	gracedownManager.RegisterInterface("Policy Runner", 15*time.Second, func(ctx context.Context) error {
		stopPolicies()
		select {
		case <-policiesDone:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	// The periodic Checkpoints of the Runtime node: a snapshot of every Project
	// whose Journal position moved far enough past its latest one, so History
	// never replays a Project from position 0 (task 44, ADR 0023). A Deploy
	// writes its own Checkpoint in its transaction; this service adds the ones
	// between Deployments. It is not the outbox and runs no policy.
	checkpointService := runtimeapp.NewCheckpointService(checkpointRepository)
	checkpointCtx, stopCheckpoints := context.WithCancel(context.Background())
	checkpointsDone := make(chan struct{})
	go func() {
		checkpointService.Run(checkpointCtx)
		close(checkpointsDone)
	}()
	gracedownManager.RegisterInterface("Checkpoint Service", 15*time.Second, func(ctx context.Context) error {
		stopCheckpoints()
		select {
		case <-checkpointsDone:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})

	// INTERFACE COMPONENTS
	// API server
	// Create services
	projectContent := application.NewProjectContent(projectRepository, projectScopes, draftRepository, organizationID)
	libraryContent := application.NewLibraryContent(libraryRepository, draftRepository, organizationID)
	projectService := application.NewProjectService(projectRepository, draftRepository, organizationID)
	tagService := application.NewTagService(projectContent, runtimeNode)
	// Deploy, Discard and Revert (task 35, task 85_4): a Deploy hands a saved
	// state's ProjectFile to the Runtime node, which stores it as a Deployment;
	// the Engineering node keeps no copy of what it sent (ADR 0014). Discard
	// falls back to the last saved state, Revert to the running Deployment.
	projectFileBuilder := application.NewProjectFileBuilder(projectContent)
	discardService := application.NewDiscardService(projectContent, runtimeNode, libraryRepository)
	deployService := application.NewDeployService(projectContent, runtimeNode)
	projectFileService := application.NewProjectFileService(projectContent, projectFileBuilder, runtimeNode,
		libraryRepository)
	draftChangesService := application.NewDraftChangesService(projectContent, libraryContent)
	// The labels of a saved state are read through the service that serves
	// them, by the history that draws their chips (task 85_3; ADR 0025).
	labelService := application.NewLabelService(labelRepository, draftRepository, organizationID)
	// Create router
	apiRouter := restapi.NewRouter(restapi.Services{
		Projects:       projectService,
		Tags:           tagService,
		TagStates:      tagStateService,
		Libraries:      application.NewLibraryService(libraryContent, libraryRepository, widgetTypeRepositories, runtimeNode),
		WidgetTypes:    application.NewWidgetTypeService(libraryContent, widgetTypeRepositories),
		LibraryImports: application.NewLibraryImportService(projectContent, libraryRepository, labelService),
		Scenes:         application.NewSceneService(projectContent),
		Devices:        application.NewDeviceService(projectContent),
		Environments:   application.NewEnvironmentService(projectContent),
		Draft:          application.NewDraftService(projectContent),
		DraftChanges:   draftChangesService,
		Discard:        discardService,
		ProjectFiles:   projectFileService,
		SavedStates:    application.NewSavedStateService(projectContent, libraryContent, projectFileBuilder, widgetTypeRepositories, labelService),
		Settings:       application.NewSettingsService(userSettingsRepository, settings.SingleUser(), organizationID),
		Labels:         labelService,
		Deploy:         deployService,
		Deployments:    deploymentService,
		DeviceConfig:   runtimeapp.NewDeviceConfigService(runtimepg.NewDeviceConfigRepositoryPostgres(sqlDB)),
		DeviceTokens:   deviceTokenService,
		Journal:        journalService,
		Activity:       activityService,
		Operation:      operationStateService,
	}, eventBus, cliArgs.MaxSSEClients)
	// Register the event hub shutdown handler. The outbox is drained first,
	// while SSE clients are still connected, so what is left in it reaches
	// them; a change committed after the drain (the API server stops
	// concurrently) stays in the outbox until the next start. The drain gets
	// outboxDrainTimeout of the API server's 15 s, so the hub is closed in
	// time even if the database hangs. The tag_updated still queued are
	// delivered too, later ones dropped. Then the hub ends every open SSE
	// stream: the API server's Shutdown, running concurrently, waits for
	// those handlers and is released here. The database closes later, in
	// the infrastructure layer.
	const outboxDrainTimeout = 5 * time.Second
	gracedownManager.RegisterInterface("Event Hub", 15*time.Second, func(ctx context.Context) error {
		drainCtx, cancel := context.WithTimeout(ctx, outboxDrainTimeout)
		defer cancel()
		stopOutbox(drainCtx)
		stopRuntimeEvents()
		select {
		case <-runtimeEventsDone:
		case <-drainCtx.Done():
			slog.Error("Runtime events not delivered on shutdown", "error", drainCtx.Err())
		}
		apiRouter.Close()
		return nil
	})
	// Start HTTP server for API
	apiServer := &http.Server{
		Addr:    ":" + apiPort,
		Handler: apiRouter.ServeMux(),
	}

	// Register the API server shutdown handler. Connections still open when
	// Shutdown gives up are closed, so no handler outlives the shutdown
	gracedownManager.RegisterInterface("API HTTP Server", 15*time.Second, func(ctx context.Context) error {
		err := apiServer.Shutdown(ctx)
		if err != nil {
			apiServer.Close() //nolint:errcheck
		}
		return err
	})

	// Start the API server in a separate goroutine
	go func() {
		slog.Info("API Server starting on :" + apiPort)
		if err := apiServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("API Server error", "error", err)
		}
	}()

	// Server for serving the PWA client
	pwaServer := &http.Server{
		Addr: ":8080",
		Handler: pwaserve.Gzip(&app.Handler{
			Name:        "GrowSCADA",
			Description: "SCADA to Go",
			Icon: app.Icon{
				Default:  iconSmall,
				Large:    iconLarge,
				Maskable: iconLarge,
			},
			Env: pwaEnv(cliArgs.PublicAPIURL),
			// gzip makes the transferred app.wasm smaller than the bytes the
			// browser's reader yields: the loader counts those, so it must read
			// the length pwaserve.Gzip states rather than Content-Length.
			WasmContentLengthHeader: pwaserve.UncompressedLengthHeader,
		}),
	}
	// Register the PWA server shutdown handler
	gracedownManager.RegisterInterface("PWA HTTP Server", 15*time.Second, func(ctx context.Context) error {
		return pwaServer.Shutdown(ctx)
	})
	// Start the PWA server in a separate goroutine
	go func() {
		slog.Info("PWA Server starting on :8080")
		if err := pwaServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("PWA Server error", "error", err)
		}
	}()

	// Wait for shutdown signal
	err = gracedownManager.WaitForSignalAndShutdown()
	if err != nil {
		slog.Error("Error on graceful shutdown", "error", err)
		os.Exit(gracedown.ExitFailure)
	}

	slog.Info("Server stopped gracefully")

	os.Exit(gracedown.ExitSuccess)
}

// apiURLEnv is the PWA environment key holding PUBLIC_API_URL.
const apiURLEnv = "API_URL"

// pwaEnv is the environment handed to the PWA: API_URL if the REST API's
// public URL is set.
func pwaEnv(publicAPIURL string) map[string]string {
	if publicAPIURL == "" {
		return nil
	}
	return map[string]string{apiURLEnv: publicAPIURL}
}

// apiURL is the REST API URL for the UI, without a trailing slash (the UI
// appends paths to it): API_URL from the server, or else port 9090 on the host
// the page was loaded from. One build then works behind any address.
func apiURL() string {
	if u := strings.TrimRight(app.Getenv(apiURLEnv), "/"); u != "" {
		return u
	}
	page := app.Window().URL()
	return page.Scheme + "://" + net.JoinHostPort(page.Hostname(), apiPort)
}

// emergencyExit shuts down all registered components and exits with the given code.
func emergencyExit(manager *gracedown.Manager, exitCode int) {
	if shutdownErr := manager.EmergencyShutdown(); shutdownErr != nil {
		slog.Error("Emergency shutdown error", "error", shutdownErr)
	}
	os.Exit(exitCode)
}
