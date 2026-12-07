package project

import (
	"slices"
	"strings"

	"github.com/google/uuid"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
)

// The helpers of the Environments page (task 66_3): the sorted list, the names
// of the Devices its pairs name and the choice of the Device a pair adds. The
// operations are environments_ops.go and the rendering environments_render.go.

// environmentOfProject is the key of the pair list (uiutil.LoadFor): the
// Environment EnvironmentID of the project whose content Content is the client
// of.
type environmentOfProject struct {
	Content       *apiclient.ProjectClient
	EnvironmentID uuid.UUID
}

// sortedEnvironments is the list the page shows: by name, without a letter case
// and without a handle of a personal order, which the Environments do not have.
func (p *Project) sortedEnvironments() []apiv0.EnvironmentResponse {
	environments := slices.Clone(p.environments)
	slices.SortFunc(environments, func(a, b apiv0.EnvironmentResponse) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})
	return environments
}

// deviceProtocol is the protocol the Devices list holds for the Device, empty
// while the list has not answered yet.
func (p *Project) deviceProtocol(deviceID uuid.UUID) string {
	if d, ok := p.findDevice(deviceID); ok {
		return d.Protocol
	}
	return ""
}

// environmentDevice returns the pair of the Environment selected with the
// Device, false when it holds none.
func (p *Project) environmentDevice(deviceID uuid.UUID) (apiv0.EnvironmentDeviceResponse, bool) {
	for _, pair := range p.environmentDevices {
		if pair.DeviceID == deviceID {
			return pair, true
		}
	}
	return apiv0.EnvironmentDeviceResponse{}, false
}

// freeDevices are the Devices the Environment selected does not hold yet, by
// name: the choice a new pair offers (task 66_3).
func (p *Project) freeDevices() []apiv0.DeviceResponse {
	free := []apiv0.DeviceResponse{}
	for _, d := range p.sortedDevices() {
		if _, held := p.environmentDevice(d.ID); !held {
			free = append(free, d)
		}
	}
	return free
}

// environmentPairDevice is the Device the open row of a new pair would add: the
// one chosen while it is still free, else the first free one, uuid.Nil when
// there is none.
func (p *Project) environmentPairDevice() uuid.UUID {
	free := p.freeDevices()
	if len(free) == 0 {
		return uuid.Nil
	}
	for _, d := range free {
		if d.ID == p.newEnvironmentDeviceID {
			return d.ID
		}
	}
	return free[0].ID
}
