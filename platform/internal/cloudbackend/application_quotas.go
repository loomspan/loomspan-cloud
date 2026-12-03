package cloudbackend

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
)

type applicationManualQuota struct {
	UsedBytes           string `json:"usedBytes"`
	EffectiveLimitBytes string `json:"effectiveLimitBytes"`
}

type applicationMeasuredQuota struct {
	UsedBytes           *string    `json:"usedBytes"`
	EffectiveLimitBytes string     `json:"effectiveLimitBytes"`
	MeasuredAt          *time.Time `json:"measuredAt"`
}

type ApplicationQuotaView struct {
	ManualUploads        applicationManualQuota   `json:"manualUploads"`
	RetainedEngineTraces applicationMeasuredQuota `json:"retainedEngineTraces"`
	EligiblePackHistory  applicationMeasuredQuota `json:"eligiblePackHistory"`
}

const applicationQuotasUnavailableMessage = "Application quotas are unavailable. Retry the request."

var errApplicationQuotasUnavailable = errors.New(applicationQuotasUnavailableMessage)

func applicationQuotasProblem() map[string]string {
	return map[string]string{
		"code": string(consolecore.CodeLocalStorageUnavailable), "message": applicationQuotasUnavailableMessage,
	}
}

func (state *RuntimeState) ApplicationQuotas(ctx context.Context, caller cloudauth.Caller, namespace string) (ApplicationQuotaView, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return ApplicationQuotaView{}, err
	}
	limits, available := state.Reloadable.QuotasFor(app.Namespace)
	if !available {
		return ApplicationQuotaView{}, errApplicationQuotasUnavailable
	}
	manual, scanError := state.SavedUploads.Usage(app.Namespace)
	if scanError != nil {
		state.logger.Warn("Cloud application quota storage scan failed", "namespace", app.Namespace, "error", errors.Unwrap(scanError))
	}
	observations, measured := state.retentionUsage.get(retentionCreation{namespace: app.Namespace, historyID: app.historyID})

	// The filesystem path can be reused while the scan is in progress.
	current, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return ApplicationQuotaView{}, err
	}
	if current.historyID != app.historyID {
		return ApplicationQuotaView{}, ErrApplicationNotFound
	}
	if scanError != nil {
		return ApplicationQuotaView{}, errApplicationQuotasUnavailable
	}
	return ApplicationQuotaView{
		ManualUploads:        applicationManualQuota{strconv.FormatInt(manual, 10), strconv.FormatInt(limits.ManualUploadBytes, 10)},
		RetainedEngineTraces: measuredApplicationQuota(limits.EngineTraceBytes, observations.Engine, measured),
		EligiblePackHistory:  measuredApplicationQuota(limits.PackHistoryBytes, observations.Packs, measured),
	}, nil
}

func measuredApplicationQuota(limit int64, observation retentionObservation, measured bool) applicationMeasuredQuota {
	quota := applicationMeasuredQuota{EffectiveLimitBytes: strconv.FormatInt(limit, 10)}
	if measured {
		bytes := strconv.FormatInt(observation.Bytes, 10)
		quota.UsedBytes, quota.MeasuredAt = &bytes, &observation.MeasuredAt
	}
	return quota
}
