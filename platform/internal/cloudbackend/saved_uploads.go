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
)

type manualUploadQuotaError struct {
	CurrentUsageBytes   int64  `json:"currentUsageBytes"`
	EffectiveLimitBytes int64  `json:"effectiveLimitBytes"`
	ExcessBytes         uint64 `json:"excessBytes"`
}

func (*manualUploadQuotaError) Error() string {
	return "The save would exceed the application's manual upload quota."
}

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
			return consolecore.NewError(consolecore.CodeLocalStorageUnavailable, "The application's manual upload quota is unavailable.", namespace, consolecore.Details{}, errManualUploadQuotaUnavailable)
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

func (state *RuntimeState) DeleteSavedUpload(ctx context.Context, caller cloudauth.Caller, namespace, traceID string) error {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return err
	}
	return uploadDomain(state.SavedUploads.Delete(app.Namespace, traceID))
}

func (state *RuntimeState) authorizeSavedUploadAnalysis(ctx context.Context, caller cloudauth.Caller, namespace string) (
	func(string) (evidence.Reference, artifact.Handle, *consolecore.Error), error,
) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return nil, err
	}
	return func(traceID string) (evidence.Reference, artifact.Handle, *consolecore.Error) {
		return state.SavedUploads.ResolveAnalysis(ctx, state.savedAnalysis.artifacts, app.Namespace, traceID)
	}, nil
}

func uploadDomain(domain *consolecore.Error) error {
	if domain == nil {
		return nil
	}
	return domain
}
