package uiutil

import (
	"fmt"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
)

// DeploymentText names one Deployment switch: its number, its cause and, when
// it names one, the saved state it came from.
func DeploymentText(number int, cause apiv0.DeploymentCause, rolledBackFrom, savedStateNumber *int) string {
	text := fmt.Sprintf("Deployment #%d · %s", number, DeploymentCauseText(cause, rolledBackFrom))
	if savedStateNumber != nil {
		text += fmt.Sprintf(" · Saved state #%d", *savedStateNumber)
	}
	return text
}

// RecordDeploymentText names the switch a Journal entry records. The record
// contract mirrors the API's cause instead of importing it, so the translation
// between the two lives here, beside the naming it feeds, rather than in a
// mode that reaches into the record's fields to cast them.
func RecordDeploymentText(deployment *recordv0.Deployment) string {
	if deployment == nil {
		return "Deployment"
	}
	return DeploymentText(deployment.Number, apiv0.DeploymentCause(deployment.Cause), deployment.RolledBackFrom, deployment.SavedStateNumber)
}

// DeploymentCauseText renders why a Deployment exists: a Deploy, or a Rollback
// naming the Deployment it copied. A cause this build does not know is shown as
// it came rather than passed off as a Deploy.
func DeploymentCauseText(cause apiv0.DeploymentCause, rolledBackFrom *int) string {
	switch cause {
	case apiv0.DeploymentCauseDeploy:
		return "Deployed"
	case apiv0.DeploymentCauseRollback:
		if rolledBackFrom != nil {
			return fmt.Sprintf("Rolled back from #%d", *rolledBackFrom)
		}
		return "Rolled back"
	case apiv0.DeploymentCauseFile:
		return "Deployed from file"
	default:
		return string(cause)
	}
}
