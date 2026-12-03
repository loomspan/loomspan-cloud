package console

import (
	"context"
	"errors"
	"slices"
	"sort"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/target"
)

type localSavedUploads struct {
	*savedupload.Store
	target    *target.Context
	artifacts *artifact.Service
}

func (uploads localSavedUploads) PreviewUpload(ctx context.Context, namespace string, stream savedupload.Stream) (savedupload.PreviewResult, *consolecore.Error) {
	scope, allowed, domain := uploads.destinations(ctx, namespace)
	if domain != nil {
		return savedupload.PreviewResult{}, domain
	}
	ctx, done := savedUploadContext(ctx, scope)
	defer done()
	result, domain := uploads.PreviewFor(ctx, namespace, allowed, stream)
	if changed := scope.RequireCurrent(); changed != nil {
		return savedupload.PreviewResult{}, changed
	}
	return result, domain
}

func (uploads localSavedUploads) SaveUpload(ctx context.Context, namespace string, stream savedupload.Stream, confirmation savedupload.Confirmation) (savedupload.Upload, *consolecore.Error) {
	if domain := confirmation.Validate(namespace); domain != nil {
		return savedupload.Upload{}, domain
	}
	scope, _, domain := uploads.destinations(ctx, namespace)
	if domain != nil {
		return savedupload.Upload{}, domain
	}
	ctx, done := savedUploadContext(ctx, scope)
	defer done()
	result, domain := uploads.ConfirmSave(ctx, namespace, stream, confirmation, func(context.Context, savedupload.SaveObservation) *consolecore.Error {
		return scope.RequireCurrent()
	})
	if domain != nil {
		if changed := scope.RequireCurrent(); changed != nil {
			return savedupload.Upload{}, changed
		}
	}
	return result, domain
}

func (uploads localSavedUploads) SelectAnalysis(ctx context.Context, namespace, traceID string) (evidence.Reference, artifact.Handle, savedupload.Entry, *consolecore.Error) {
	return uploads.ResolveAnalysis(ctx, uploads.artifacts, namespace, traceID)
}

func (uploads localSavedUploads) SelectAnalysisByID(ctx context.Context, namespace, uploadID string) (evidence.Reference, artifact.Handle, savedupload.Entry, *consolecore.Error) {
	return uploads.ResolveAnalysisByID(ctx, uploads.artifacts, namespace, uploadID)
}

func (uploads localSavedUploads) destinations(ctx context.Context, namespace string) (target.Scope, []string, *consolecore.Error) {
	scope, domain := uploads.target.Capture()
	if domain != nil {
		if domain.Code == consolecore.CodeInvalidArgument {
			domain = consolecore.NewError(consolecore.CodeTargetUnavailable, "Connect an authenticated target to save uploads.", "", consolecore.Details{}, domain)
		}
		return target.Scope{}, nil, domain
	}
	instance, err := scope.Probe(ctx)
	if domain := scope.RequireCurrent(); domain != nil {
		return target.Scope{}, nil, domain
	}
	if err != nil {
		var failure *applicationclient.Failure
		switch {
		case errors.As(err, &failure):
			domain = failure.ConsoleError(string(scope.ID))
		case errors.As(err, &domain):
		default:
			domain = consolecore.NewError(consolecore.CodeTargetUnavailable, "The selected target is unavailable.", string(scope.ID), consolecore.Details{}, err)
		}
		return target.Scope{}, nil, domain
	}
	if scope.InstanceID != "" && instance.InstanceID != scope.InstanceID {
		return target.Scope{}, nil, consolecore.NewError(consolecore.CodeTargetChanged,
			"The selected target instance changed. Recheck the target and try again.", string(scope.ID), consolecore.Details{}, nil)
	}
	allowed := make([]string, 0, len(instance.Namespaces))
	for _, row := range instance.Namespaces {
		allowed = append(allowed, row.Namespace)
	}
	if !slices.Contains(allowed, namespace) {
		return target.Scope{}, nil, consolecore.NewError(consolecore.CodeTargetAccessBlocked,
			"The selected target does not permit this destination.", string(scope.ID), consolecore.Details{}, nil)
	}
	sort.Strings(allowed)
	return scope, allowed, nil
}

func savedUploadContext(parent context.Context, scope target.Scope) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(scope.Context, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}
