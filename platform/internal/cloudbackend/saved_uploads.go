package cloudbackend

import (
	"context"
	"errors"
	"io"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

type manualUploadQuotaError struct {
	CurrentUsageBytes   int64  `json:"currentUsageBytes"`
	EffectiveLimitBytes int64  `json:"effectiveLimitBytes"`
	ExcessBytes         uint64 `json:"excessBytes"`
}

type manualUploadQuotaRejection struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	*manualUploadQuotaError
}

func (quota *manualUploadQuotaError) rejection() manualUploadQuotaRejection {
	return manualUploadQuotaRejection{"manual_upload_quota_exceeded", quota.Error(), quota}
}

func (*manualUploadQuotaError) Error() string {
	return "The save would exceed the application's manual upload quota."
}

const manualUploadQuotaUnavailableMessage = "The application's manual upload quota is unavailable."

var errManualUploadQuotaUnavailable = errors.New("the application's manual upload quota is unavailable")

func (state *RuntimeState) PreviewSavedUpload(ctx context.Context, caller cloudauth.Caller, namespace string,
	read operationInput[savedupload.Stream],
) (savedupload.PreviewResult, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return savedupload.PreviewResult{}, err
	}
	stream, err := read()
	if err != nil {
		return savedupload.PreviewResult{}, err
	}
	apps, err := state.Applications.discoverApplications(ctx, caller)
	if err != nil {
		return savedupload.PreviewResult{}, err
	}
	allowed := make([]string, 0, len(apps))
	for _, candidate := range apps {
		if candidate.state != ApplicationDeleting && (candidate.role == ManagerRole || candidate.role == OwnerRole) {
			allowed = append(allowed, candidate.namespace)
		}
	}
	result, domain := state.SavedUploads.PreviewFor(ctx, app.Namespace, allowed, stream)
	return result, uploadDomain(domain)
}

type savedUploadInput struct {
	stream       savedupload.Stream
	confirmation savedupload.Confirmation
}

func (backend *Backend) SaveUpload(ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace string,
	read operationInput[savedUploadInput],
) (savedupload.Upload, error) {
	app, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return savedupload.Upload{}, err
	}
	input, err := read()
	if err != nil {
		return savedupload.Upload{}, err
	}
	if _, ok := backend.manualUploadLimit(app.Namespace); !ok {
		return savedupload.Upload{}, errManualUploadQuotaUnavailable
	}
	result, domain := state.SavedUploads.ConfirmSave(ctx, app.Namespace, input.stream, input.confirmation,
		backend.checkManualUploadQuota(state.SavedUploads, app.Namespace))
	return result, uploadDomain(domain)
}

func (backend *Backend) manualUploadLimit(namespace string) (int64, bool) {
	state := backend.runtime.Load()
	if state == nil || state.Reloadable == nil {
		return 0, false
	}
	quotas, ok := state.Reloadable.QuotasFor(namespace)
	return quotas.ManualUploadBytes, ok
}

func (backend *Backend) checkManualUploadQuota(store *savedupload.Store, namespace string) func(context.Context, savedupload.SaveObservation) *consolecore.Error {
	return func(_ context.Context, observation savedupload.SaveObservation) *consolecore.Error {
		limit, ok := backend.manualUploadLimit(namespace)
		if !ok {
			return consolecore.NewError(consolecore.CodeLocalStorageUnavailable, manualUploadQuotaUnavailableMessage, namespace, consolecore.Details{}, errManualUploadQuotaUnavailable)
		}
		delta := observation.IncomingSizeBytes
		if observation.Replaced != nil {
			delta -= observation.Replaced.SizeBytes
		}
		if delta <= 0 {
			return nil
		}
		current, domain := store.Usage(namespace)
		if domain != nil {
			return domain
		}
		proposed := uint64(current) + uint64(delta)
		if proposed <= uint64(limit) {
			return nil
		}
		rejected := &manualUploadQuotaError{current, limit, proposed - uint64(limit)}
		return consolecore.NewError(consolecore.CodeLimitExceeded, rejected.Error(), namespace, consolecore.Details{}, rejected)
	}
}

func (state *RuntimeState) ListSavedUploads(ctx context.Context, caller cloudauth.Caller, namespace string) ([]savedupload.Entry, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return nil, err
	}
	result, domain := state.SavedUploads.List(app.Namespace)
	return result, uploadDomain(domain)
}

func (state *RuntimeState) InspectSavedUpload(ctx context.Context, caller cloudauth.Caller, namespace, traceID string) (savedupload.Upload, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return savedupload.Upload{}, err
	}
	result, domain := state.SavedUploads.Inspect(ctx, app.Namespace, traceID)
	return result, uploadDomain(domain)
}

func (state *RuntimeState) OpenSavedUpload(ctx context.Context, caller cloudauth.Caller, namespace, traceID string) (io.ReadSeekCloser, savedupload.Entry, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return nil, savedupload.Entry{}, err
	}
	file, entry, domain := state.SavedUploads.OpenRaw(app.Namespace, traceID)
	return file, entry, uploadDomain(domain)
}

func (state *RuntimeState) openSavedUploadRange(ctx context.Context, caller cloudauth.Caller, namespace, uploadID string) (traceanalysis.RawSnapshot, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return traceanalysis.RawSnapshot{}, err
	}
	snapshot, domain := state.SavedUploads.OpenRawRange(app.Namespace, uploadID)
	return snapshot, uploadDomain(domain)
}

func (state *RuntimeState) DeleteSavedUpload(ctx context.Context, caller cloudauth.Caller, namespace, traceID string) error {
	return state.deleteSavedUpload(ctx, caller, namespace, traceID, state.SavedUploads.Delete)
}

func (state *RuntimeState) deleteSavedUpload(ctx context.Context, caller cloudauth.Caller, namespace, id string, remove func(string, string) *consolecore.Error) error {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return err
	}
	return uploadDomain(remove(app.Namespace, id))
}

func (state *RuntimeState) authorizeSavedUploadAnalysis(ctx context.Context, caller cloudauth.Caller, namespace string,
	resolve func(context.Context, *artifact.Service, string, string) (evidence.Reference, artifact.Handle, savedupload.Entry, *consolecore.Error),
) (
	func(string) (evidence.Reference, artifact.Handle, savedupload.Entry, *consolecore.Error), error,
) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return nil, err
	}
	return func(id string) (evidence.Reference, artifact.Handle, savedupload.Entry, *consolecore.Error) {
		return resolve(ctx, state.savedAnalysis.artifacts, app.Namespace, id)
	}, nil
}

func uploadDomain(domain *consolecore.Error) error {
	if domain == nil {
		return nil
	}
	return domain
}
