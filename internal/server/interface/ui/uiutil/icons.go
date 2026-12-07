package uiutil

import (
	"github.com/maxence-charriere/go-app/v11/pkg/app"
)

// The icons of the modes' panels (task 84): inline SVG, so no icon font and no
// image asset, the stroke follows the button's colour, and data-icon lets a test
// find one. Emoji were rejected for the picker's actions for the same reason
// they are rejected here: their colour and metrics differ across platforms.
const (
	iconBackSVG         = `<svg data-icon="back" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M19 12H5"/><path d="M11 18l-6-6 6-6"/></svg>`
	iconSaveSVG         = `<svg data-icon="save" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><path d="M17 21v-8H7v8"/><path d="M7 3v5h8"/></svg>`
	iconUndoSVG         = `<svg data-icon="undo" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 14L4 9l5-5"/><path d="M4 9h11a5 5 0 0 1 0 10h-3"/></svg>`
	iconRedoSVG         = `<svg data-icon="redo" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 14l5-5-5-5"/><path d="M20 9H9a5 5 0 0 0 0 10h3"/></svg>`
	iconDeploySVG       = `<svg data-icon="deploy" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 16V4"/><path d="M6 10l6-6 6 6"/><path d="M4 20h16"/></svg>`
	iconLayersSVG       = `<svg data-icon="layers" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l9 5-9 5-9-5 9-5z"/><path d="M3 13l9 5 9-5"/></svg>`
	iconDownloadSVG     = `<svg data-icon="download" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4v11"/><path d="M7 10l5 5 5-5"/><path d="M4 20h16"/></svg>`
	iconUploadSVG       = `<svg data-icon="upload" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20V9"/><path d="M7 14l5-5 5 5"/><path d="M4 4h16"/></svg>`
	iconLoadSVG         = `<svg data-icon="load" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8l-5-5z"/><path d="M14 3v5h5"/><path d="M12 11v6"/><path d="M9 14l3 3 3-3"/></svg>`
	iconSavedStatesSVG  = `<svg data-icon="saved-states" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 6h12"/><path d="M9 12h12"/><path d="M9 18h12"/><path d="M3.5 6h.01"/><path d="M3.5 12h.01"/><path d="M3.5 18h.01"/></svg>`
	iconLabelSVG        = `<svg data-icon="label" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20.6 13.4l-7.2 7.2a2 2 0 0 1-2.8 0l-7.2-7.2a2 2 0 0 1-.6-1.4V4a1 1 0 0 1 1-1h8a2 2 0 0 1 1.4.6l7.4 7.4a2 2 0 0 1 0 2.8z"/><circle cx="7.5" cy="7.5" r="1.5"/></svg>`
	iconCheckSVG        = `<svg data-icon="check" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 13l4 4L19 7"/></svg>`
	iconCloseSVG        = `<svg data-icon="close" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18"/></svg>`
	iconPencilSVG       = `<svg data-icon="pencil" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20h4L19 9l-4-4L4 16v4z"/><path d="M14 6l4 4"/></svg>`
	iconImportSVG       = `<svg data-icon="import" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 4h9a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H9"/><path d="M3 12h8"/><path d="M8 9l3 3-3 3"/></svg>`
	iconScenesSVG       = `<svg data-icon="scenes" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z"/><path d="M7 8h4v3H7z"/><path d="M14 8h3v3h-3z"/><path d="M7 14h10v2H7z"/></svg>`
	iconTagsSVG         = `<svg data-icon="tags" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 9h16"/><path d="M4 15h16"/><path d="M10 3L8 21"/><path d="M16 3l-2 18"/></svg>`
	iconMenuSVG         = `<svg data-icon="menu" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M3 12h18"/><path d="M3 18h18"/></svg>`
	iconDevicesSVG      = `<svg data-icon="devices" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="6" y="6" width="12" height="12" rx="2"/><path d="M9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4"/></svg>`
	iconEnvironmentsSVG = `<svg data-icon="environments" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="5" r="2"/><circle cx="5" cy="19" r="2"/><circle cx="19" cy="19" r="2"/><path d="M12 7v5"/><path d="M7 17l4-4"/><path d="M17 17l-4-4"/></svg>`
	iconPlusSVG         = `<svg data-icon="plus" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>`
	iconGripSVG         = `<svg data-icon="grip" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round"><path d="M9 6h.01M9 12h.01M9 18h.01M15 6h.01M15 12h.01M15 18h.01"/></svg>`
	iconTrashSVG        = `<svg data-icon="trash" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h16M9 7V5h6v2"/><path d="M6 7l1 13h10l1-13"/></svg>`
	iconDetailsSVG      = `<svg data-icon="details" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 11v6"/><path d="M12 8h.01"/></svg>`
	iconCodeSVG         = `<svg data-icon="code" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 18l-6-6 6-6"/><path d="M15 6l6 6-6 6"/></svg>`
	iconScriptSVG       = `<svg data-icon="script" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4h16v16H4z"/><path d="M7.5 9.5l3 2.5-3 2.5"/><path d="M13 15h4"/></svg>`
	iconPortsSVG        = `<svg data-icon="ports" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M3 12h6"/><path d="M15 12h6"/></svg>`
	iconInputDataSVG    = `<svg data-icon="input-data" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7h18v10H3z"/><path d="M7 11h.01M11 11h.01M15 11h.01M7 14h.01M11 14h.01M15 14h.01"/></svg>`
	iconCanvasSVG       = `<svg data-icon="canvas" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4h16v16H4z"/><path d="M4 9h16"/><path d="M9 4v16"/></svg>`
	iconPaletteSVG      = `<svg data-icon="palette" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/></svg>`
	iconScenePropsSVG   = `<svg data-icon="scene-properties" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h8"/><circle cx="15" cy="6" r="2"/><path d="M18 6h2"/><path d="M4 12h2"/><circle cx="9" cy="12" r="2"/><path d="M12 12h8"/><path d="M4 18h12"/><circle cx="19" cy="18" r="2"/></svg>`

	// The icons of History (task 45): the Play of the playback, the first and
	// the live entry of the scale, the whole retained history, and the two
	// kinds of a Journal entry.
	iconPlaySVG     = `<svg data-icon="play" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M7 4l13 8-13 8V4z"/></svg>`
	iconPauseSVG    = `<svg data-icon="pause" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M8 5v14"/><path d="M16 5v14"/></svg>`
	iconHomeSVG     = `<svg data-icon="home" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 11l9-7 9 7"/><path d="M5 10v10h14V10"/><path d="M10 20v-6h4v6"/></svg>`
	iconLiveSVG     = `<svg data-icon="live" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 5l8 7-8 7V5z"/><path d="M19 5v14"/></svg>`
	iconFitAllSVG   = `<svg data-icon="fit-all" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 5v14"/><path d="M20 5v14"/><path d="M8 12h8"/><path d="M11 9l-3 3 3 3"/><path d="M13 9l3 3-3 3"/></svg>`
	iconTagStateSVG = `<svg data-icon="tag-state" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12h4l2-5 3 10 2-5h7"/></svg>`
	iconFilterSVG   = `<svg data-icon="filter" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 5h18l-7 8v6l-4 2v-8L3 5z"/></svg>`
)

// IconBack is the way back to a mode's selection page.
func IconBack() app.UI { return app.Raw(iconBackSVG) }

// IconSave is the Save of a Draft as the next saved state.
func IconSave() app.UI { return app.Raw(iconSaveSVG) }

// IconUndo and IconRedo step the DraftChange stack.
func IconUndo() app.UI { return app.Raw(iconUndoSVG) }
func IconRedo() app.UI { return app.Raw(iconRedoSVG) }

// IconDeploy makes a saved state the running Deployment.
func IconDeploy() app.UI { return app.Raw(iconDeploySVG) }

// IconLayers opens the Deployments of a Project.
func IconLayers() app.UI { return app.Raw(iconLayersSVG) }

// IconDownload saves a Draft or a saved state as a project file (task 104).
func IconDownload() app.UI { return app.Raw(iconDownloadSVG) }

// IconUpload opens a project file into the Draft (task 105).
func IconUpload() app.UI { return app.Raw(iconUploadSVG) }

// IconLoad loads a saved state into the Draft.
func IconLoad() app.UI { return app.Raw(iconLoadSVG) }

// IconSavedStates opens the saved states of the Draft.
func IconSavedStates() app.UI { return app.Raw(iconSavedStatesSVG) }

// IconLabel opens the labels of a saved state or the Labels page.
func IconLabel() app.UI { return app.Raw(iconLabelSVG) }

// IconCheck saves the edit of a field in place.
func IconCheck() app.UI { return app.Raw(iconCheckSVG) }

// IconClose drops the edit of a field in place.
func IconClose() app.UI { return app.Raw(iconCloseSVG) }

// IconPencil edits a field in place.
func IconPencil() app.UI { return app.Raw(iconPencilSVG) }

// IconImport opens the Imports page of a Project (task 98).
func IconImport() app.UI { return app.Raw(iconImportSVG) }

// IconScenes returns to the scenes of a Project, the screen its other pages
// stand beside (task 101).
func IconScenes() app.UI { return app.Raw(iconScenesSVG) }

// IconTags opens the Tags page of a Project (task 98).
func IconTags() app.UI { return app.Raw(iconTagsSVG) }

// IconDevices opens the Devices page of a Project (task 66).
func IconDevices() app.UI { return app.Raw(iconDevicesSVG) }

// IconEnvironments opens the Environments page of a Project: the places its
// Devices stand in (task 66_3).
func IconEnvironments() app.UI { return app.Raw(iconEnvironmentsSVG) }

// IconPlus creates an entity of a list (the WidgetTypes of a library, task 93).
func IconPlus() app.UI { return app.Raw(iconPlusSVG) }

// IconGrip is the handle an arranged row is dragged by (task 93).
func IconGrip() app.UI { return app.Raw(iconGripSVG) }

// IconMenu opens the main menu (task 89).
func IconMenu() app.UI { return app.Raw(iconMenuSVG) }

// IconTrash deletes an entity: the danger block of a page, as the picker's is
// (task 101).
func IconTrash() app.UI { return app.Raw(iconTrashSVG) }

// The icons of the screens of a WidgetType (task 101): the tabs of the editor
// name them by picture, with the name as the hover and accessible text.
func IconDetails() app.UI   { return app.Raw(iconDetailsSVG) }
func IconCode() app.UI      { return app.Raw(iconCodeSVG) }
func IconScript() app.UI    { return app.Raw(iconScriptSVG) }
func IconPorts() app.UI     { return app.Raw(iconPortsSVG) }
func IconInputData() app.UI { return app.Raw(iconInputDataSVG) }

// The icons of the pages of a Scene (task 101), as the WidgetType's screens
// have theirs: a grid for the canvas, four shapes for the palette of the
// WidgetTypes and sliders for the Properties of the Scene or of the Widget
// selected.
func IconCanvas() app.UI          { return app.Raw(iconCanvasSVG) }
func IconPalette() app.UI         { return app.Raw(iconPaletteSVG) }
func IconSceneProperties() app.UI { return app.Raw(iconScenePropsSVG) }

// The icons of History (task 45): Play and Pause of the playback, the first
// entry of the scale (Home) and its live edge (Now), the whole retained
// history (All) and the two kinds of a Journal entry.
func IconPlay() app.UI     { return app.Raw(iconPlaySVG) }
func IconPause() app.UI    { return app.Raw(iconPauseSVG) }
func IconHome() app.UI     { return app.Raw(iconHomeSVG) }
func IconLive() app.UI     { return app.Raw(iconLiveSVG) }
func IconFitAll() app.UI   { return app.Raw(iconFitAllSVG) }
func IconTagState() app.UI { return app.Raw(iconTagStateSVG) }
func IconFilter() app.UI   { return app.Raw(iconFilterSVG) }
