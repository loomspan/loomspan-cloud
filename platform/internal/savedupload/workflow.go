package savedupload

import (
	"context"
	"io"
	"slices"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
)

type Stream struct {
	Raw            io.Reader
	DeclaredLength int64
}

type RecordedFacts struct {
	UploadID          string `json:"uploadId"`
	RecordedNamespace string `json:"recordedNamespace"`
}

type PreviewResult struct {
	RecordedFacts
	TraceID               string   `json:"traceId"`
	ProposedDestination   string   `json:"proposedDestination"`
	PermittedDestinations []string `json:"permittedDestinations"`
}

type Confirmation struct {
	RecordedFacts
	Destination string
	Overwrite   bool
}

func (confirmation Confirmation) Validate(namespace string) *consolecore.Error {
	if confirmation.Destination != namespace || !skillidentity.ValidNamespace(namespace) || !validUploadID(confirmation.UploadID) {
		return consolecore.NewError(consolecore.CodeInvalidArgument,
			"Confirm the selected destination, trace ID, and recorded namespace.", namespace, consolecore.Details{}, nil)
	}
	return nil
}

func recordedFacts(metadata artifact.TraceMetadata) RecordedFacts {
	return RecordedFacts{UploadID: IDForTrace(metadata.TraceID), RecordedNamespace: metadata.EntryNamespace}
}

func (store *Store) ImportLimit() int64 { return store.limit }

func (store *Store) PreviewFor(ctx context.Context, current string, permitted []string, stream Stream) (PreviewResult, *consolecore.Error) {
	metadata, domain := store.Preview(ctx, stream.Raw, stream.DeclaredLength)
	if domain != nil {
		return PreviewResult{}, domain
	}
	result := PreviewResult{
		RecordedFacts:         recordedFacts(metadata),
		TraceID:               metadata.TraceID,
		PermittedDestinations: append([]string{}, permitted...),
	}
	switch {
	case slices.Contains(permitted, metadata.EntryNamespace):
		result.ProposedDestination = metadata.EntryNamespace
	case slices.Contains(permitted, current):
		result.ProposedDestination = current
	}
	return result, nil
}

func (store *Store) ConfirmSave(ctx context.Context, namespace string, stream Stream, confirmation Confirmation,
	admit func(context.Context, SaveObservation) *consolecore.Error,
) (Upload, *consolecore.Error) {
	if domain := confirmation.Validate(namespace); domain != nil {
		return Upload{}, domain
	}
	return store.Save(ctx, SaveRequest{
		Namespace: namespace, Raw: stream.Raw, DeclaredLength: stream.DeclaredLength, ConfirmedAt: time.Now().UTC(),
		Recorded: &confirmation.RecordedFacts, Overwrite: confirmation.Overwrite, Admit: admit,
	})
}

type Metadata struct {
	TraceID                   string            `json:"traceId"`
	SessionID                 string            `json:"sessionId"`
	EntrySkill                string            `json:"entrySkill"`
	GenerationID              string            `json:"generationId"`
	EntryNamespace            string            `json:"entryNamespace"`
	NamespaceGenerationIDs    map[string]string `json:"namespaceGenerationIds"`
	Outcome                   string            `json:"outcome"`
	FinalizedAt               time.Time         `json:"finalizedAt"`
	SizeBytes                 int64             `json:"sizeBytes"`
	PersistencePolicy         string            `json:"persistencePolicy"`
	ApplicationTraceExpiresAt time.Time         `json:"applicationTraceExpiresAt"`
}

type UploadResult struct {
	Entry
	Source   evidence.Source `json:"source"`
	Metadata Metadata        `json:"metadata"`
}

func (upload Upload) Result() UploadResult {
	return UploadResult{Entry: upload.Entry, Source: evidence.SourceSavedUpload, Metadata: Metadata(upload.Metadata)}
}
