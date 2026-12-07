package project

import (
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
)

// The helpers of the Devices page (task 66_2): the sorted list, the token
// lookups and the configuration's working copy. The operations are
// devices_ops.go, the rendering devices_render.go and
// devices_config_render.go.

// sortedDevices is the list the page shows: by name, without a letter case
// and without a handle of a personal order, which the Devices do not have.
func (p *Project) sortedDevices() []apiv0.DeviceResponse {
	devices := slices.Clone(p.devices)
	slices.SortFunc(devices, func(a, b apiv0.DeviceResponse) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})
	return devices
}

// deviceToken is the token of the Device, as the project's token list holds
// it; false when the Device has none.
func (p *Project) deviceToken(deviceID uuid.UUID) (apiv0.DeviceTokenMetadataResponse, bool) {
	for _, token := range p.deviceTokens {
		if token.DeviceID == deviceID {
			return token, true
		}
	}
	return apiv0.DeviceTokenMetadataResponse{}, false
}

// orphanTokens are the tokens of the Devices the Draft no longer holds: they
// act until revoked, and the group «Device not in the Draft» lists them.
func (p *Project) orphanTokens() []apiv0.DeviceTokenMetadataResponse {
	orphans := []apiv0.DeviceTokenMetadataResponse{}
	for _, token := range p.deviceTokens {
		if _, ok := p.findDevice(token.DeviceID); !ok {
			orphans = append(orphans, token)
		}
	}
	return orphans
}

// tagsSuppliedBy are the Tags the Device supplies, in the list's order: what
// the confirmation of its deletion names (task 66_2).
func (p *Project) tagsSuppliedBy(deviceID uuid.UUID) []apiv0.TagResponse {
	supplied := []apiv0.TagResponse{}
	for _, t := range p.tags.List() {
		if t.SupplierDeviceID != nil && *t.SupplierDeviceID == deviceID {
			supplied = append(supplied, t)
		}
	}
	return supplied
}

// syncDeviceConfig replaces the configuration's working copy with the parse
// of the Device's config; a config the form cannot represent is marked
// read-only.
func (p *Project) syncDeviceConfig(d apiv0.DeviceResponse) {
	p.configParsedFrom = string(d.Config)
	rows, ok := parseSimConfig(d.Config)
	p.configRows, p.configReadable = rows, ok
	p.configError = ""
	p.addingConfigRow = false
}

// mergeDeviceConfig follows the config of a reread Device when the person has
// not edited the rows since it was parsed; an unsaved edit is kept.
func (p *Project) mergeDeviceConfig(old, current apiv0.DeviceResponse) {
	if string(old.Config) == string(current.Config) {
		return
	}
	oldRows, ok := parseSimConfig(old.Config)
	if ok && simConfigRowsEqual(oldRows, p.configRows) {
		p.syncDeviceConfig(current)
	}
}

// isDraftConflict reports whether err is the 409 of a stale Draft Version
// (draft_conflict): the refusal that rereads the content and the stack
// instead of landing under a field.
func isDraftConflict(err error) bool {
	var se *apiclient.StatusError
	return errors.Is(err, apiclient.ErrConflict) && errors.As(err, &se) && se.Problem.Draft != nil
}
