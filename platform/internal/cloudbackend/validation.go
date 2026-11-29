package cloudbackend

import (
	"context"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

const validationUnavailableMessage = "The ZIP remains staged. Validation was unavailable. An explicit Publish runs fresh validation before installation."
const explicitValidationUnavailableMessage = "Validation was unavailable. Any previous completed report is unchanged. Retry validation."

type stageValidation struct {
	Status      string     `json:"status"`
	Message     string     `json:"message,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	*CompletedValidation
	shuttingDown bool
}

type CompletedValidation struct {
	EngineReport     applicationclient.ValidationReport   `json:"engineReport"`
	CloudIssues      []applicationclient.ValidationIssue  `json:"cloudIssues"`
	MissingVariables []publicationpack.VariableOccurrence `json:"missingVariables"`
}

func completedFeedback(report *CompletedValidation, checkedAt *time.Time) stageValidation {
	return stageValidation{Status: "completed", CompletedValidation: report, CompletedAt: checkedAt}
}

func unavailableFeedback(shuttingDown bool) stageValidation {
	return unavailableValidationFeedback(shuttingDown, validationUnavailableMessage)
}

func unavailableValidationFeedback(shuttingDown bool, message string) stageValidation {
	if shuttingDown {
		message += " An execution engine pod is shutting down, so no validation request was sent. Submit a new request when the engine is available."
	}
	return stageValidation{Status: "unavailable", Message: message, shuttingDown: shuttingDown}
}

func effectivePublicationSettings(app Application, policy cloudconfig.MissionTimeoutPolicy) applicationclient.RuntimeSettings {
	return applicationclient.RuntimeSettings{
		Session: applicationclient.SessionSettings{
			MissionTimeout: missionTimeoutString(effectiveMissionTimeout(policy, app.MissionTimeoutOverride)),
			MaxDepth:       32,
			Attachments:    applicationclient.AttachmentSettings{MaxSize: "20971520B"},
			Quotas: applicationclient.RuntimeQuotas{
				MaxSkillInvocations: 64,
				MaxToolInvocations:  128,
				MaxLinterRetries:    32,
				MaxModelCalls:       64,
				MaxProviderAttempts: 192,
				MaxUsageUnits:       200000,
			},
		},
		ExecutionTrace: applicationclient.TraceSettings{Persistence: app.TracePersistence},
	}
}

// validatePack is shared with fresh validation of a selected revision at Publish.
func validatePack(ctx context.Context, target EngineTarget, namespace string, data []byte,
	settings applicationclient.RuntimeSettings, variables publicationpack.Discovery, configured func(string) bool,
) (*CompletedValidation, error) {
	report, err := target.Client.Validate(ctx, namespace, data, settings)
	if err != nil {
		return nil, err
	}
	return &CompletedValidation{
		EngineReport:     report,
		CloudIssues:      []applicationclient.ValidationIssue{},
		MissingVariables: missingVariables(variables, configured),
	}, nil
}

func missingVariables(variables publicationpack.Discovery, configured func(string) bool) []publicationpack.VariableOccurrence {
	missing := make([]publicationpack.VariableOccurrence, 0)
	for _, occurrence := range variables.Occurrences {
		if !configured(occurrence.Name) {
			missing = append(missing, occurrence)
		}
	}
	return missing
}
