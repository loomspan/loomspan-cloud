package cloudbackend

import (
	"context"
	"errors"
	"io"
	"os"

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
	return backend.saveUpload(ctx, state, caller, namespace, read, backend.checkManualUploadQuota(state.SavedUploads, namespace))
}

func (backend *Backend) saveUpload(ctx context.Context, state *RuntimeState, caller cloudauth.Caller, namespace string,
	read operationInput[savedUploadInput], admitQuota func(context.Context, savedupload.SaveObservation) *consolecore.Error,
) (savedupload.Upload, error) {
	app, err := state.Applications.requireActiveApplication(ctx, caller, namespace, ManagerPermission)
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
	result, domain := state.SavedUploads.ConfirmSave(ctx, app.Namespace, input.stream, input.confirmation, admitQuota)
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
	return scopedApplicationRead(ctx, state.Applications, app, result, uploadDomain(domain))
}

func (state *RuntimeState) InspectSavedUpload(ctx context.Context, caller cloudauth.Caller, namespace, uploadID string) (savedupload.Upload, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return savedupload.Upload{}, err
	}
	result, domain := state.SavedUploads.Inspect(ctx, app.Namespace, uploadID)
	return scopedApplicationRead(ctx, state.Applications, app, result, uploadDomain(domain))
}

func (state *RuntimeState) OpenSavedUpload(ctx context.Context, caller cloudauth.Caller, namespace, uploadID string) (io.ReadSeekCloser, os.FileInfo, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return nil, nil, err
	}
	file, info, domain := state.SavedUploads.OpenRaw(app.Namespace, uploadID)
	if err := state.Applications.requireSameCreation(ctx, app); err != nil {
		if file != nil {
			_ = file.Close()
		}
		return nil, nil, err
	}
	return file, info, uploadDomain(domain)
}

func (state *RuntimeState) openSavedUploadRange(ctx context.Context, caller cloudauth.Caller, namespace, uploadID string) (traceanalysis.RawSnapshot, error) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return traceanalysis.RawSnapshot{}, err
	}
	snapshot, domain := state.SavedUploads.OpenRawRange(app.Namespace, uploadID)
	if err := state.Applications.requireSameCreation(ctx, app); err != nil {
		if domain == nil {
			_ = snapshot.Close()
		}
		return traceanalysis.RawSnapshot{}, err
	}
	return snapshot, uploadDomain(domain)
}

func (state *RuntimeState) DeleteSavedUpload(ctx context.Context, caller cloudauth.Caller, namespace, uploadID string) error {
	app, _, release, err := state.Applications.admitWrite(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return err
	}
	defer release()
	return uploadDomain(state.SavedUploads.DeleteByID(app.Namespace, uploadID))
}

func (state *RuntimeState) authorizeSavedUploadAnalysis(ctx context.Context, caller cloudauth.Caller, namespace string) (
	func(string) (evidence.Reference, artifact.Handle, savedupload.Entry, *consolecore.Error), error,
) {
	app, err := state.Applications.RequireApplication(ctx, caller, namespace, ManagerPermission)
	if err != nil {
		return nil, err
	}
	return func(uploadID string) (evidence.Reference, artifact.Handle, savedupload.Entry, *consolecore.Error) {
		ref, handle, entry, domain := state.SavedUploads.ResolveAnalysisByID(ctx, state.savedAnalysis.artifacts, app.Namespace, uploadID)
		if err := state.Applications.requireSameCreation(ctx, app); err != nil {
			return evidence.Reference{}, "", savedupload.Entry{}, diagnosticMCPError(state, err)
		}
		return ref, handle, entry, domain
	}, nil
}

func uploadDomain(domain *consolecore.Error) error {
	if domain == nil {
		return nil
	}
	return domain
}
