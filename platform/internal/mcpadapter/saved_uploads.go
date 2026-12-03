package mcpadapter

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	ImportTraceToolName       = "import_trace"
	DeleteSavedUploadToolName = "delete_saved_upload"
	savedUploadSource         = string(evidence.SourceSavedUpload)
	retainedRunSource         = string(evidence.SourceRetainedRun)
)

// PersistentTraceOperations carries the operations authorized by each profile.
// Raw and analysis use the same explicit selectors and open independent snapshots.
type PersistentTraceOperations struct {
	Retained   RetainedTraceOperations
	Namespaces func() ([]string, error)
	List       func(context.Context, string) ([]savedupload.Entry, error)
	Resolve    func(context.Context, string, string) (evidence.Reference, artifact.Handle, savedupload.Entry, error)
	OpenRaw    func(context.Context, string, string) (traceanalysis.RawSnapshot, error)
	Preview    func(context.Context, string, func() (savedupload.Stream, error)) (savedupload.PreviewResult, error)
	Save       func(context.Context, string, func() (savedupload.Stream, savedupload.Confirmation, error)) (savedupload.Upload, error)
	Delete     func(context.Context, string, string) error
}

type RetainedTraceOperations struct {
	List    func(context.Context, string, string) (RetainedTraceList, error)
	Resolve func(context.Context, string, string, bool) (evidence.Reference, artifact.Handle, error)
	OpenRaw func(context.Context, string, string) (traceanalysis.RawSnapshot, evidence.Reference, error)
}

type RetainedTraceList struct {
	Items     []RetainedTrace
	Loading   bool
	CreatedAt time.Time
}

type RetainedTrace struct {
	TraceID       string
	SessionID     string
	EntrySkill    string
	Outcome       string
	StartedAt     time.Time
	ElapsedMillis float64
}

type LocalSavedUploadService interface {
	Namespaces() ([]string, *consolecore.Error)
	List(string) ([]savedupload.Entry, *consolecore.Error)
	SelectAnalysisByID(context.Context, string, string) (evidence.Reference, artifact.Handle, savedupload.Entry, *consolecore.Error)
	OpenRawRange(string, string) (traceanalysis.RawSnapshot, *consolecore.Error)
	PreviewUpload(context.Context, string, savedupload.Stream) (savedupload.PreviewResult, *consolecore.Error)
	SaveUpload(context.Context, string, savedupload.Stream, savedupload.Confirmation) (savedupload.Upload, *consolecore.Error)
	DeleteByID(string, string) *consolecore.Error
}

func localSavedOperations(service LocalSavedUploadService) PersistentTraceOperations {
	if service == nil {
		return PersistentTraceOperations{}
	}
	return PersistentTraceOperations{
		Namespaces: func() ([]string, error) {
			names, domain := service.Namespaces()
			return names, savedDomain(domain)
		},
		List: func(_ context.Context, namespace string) ([]savedupload.Entry, error) {
			entries, domain := service.List(namespace)
			return entries, savedDomain(domain)
		},
		Resolve: func(ctx context.Context, namespace, uploadID string) (evidence.Reference, artifact.Handle, savedupload.Entry, error) {
			ref, handle, entry, domain := service.SelectAnalysisByID(ctx, namespace, uploadID)
			return ref, handle, entry, savedDomain(domain)
		},
		OpenRaw: func(_ context.Context, namespace, uploadID string) (traceanalysis.RawSnapshot, error) {
			snapshot, domain := service.OpenRawRange(namespace, uploadID)
			return snapshot, savedDomain(domain)
		},
		Preview: func(ctx context.Context, namespace string, read func() (savedupload.Stream, error)) (savedupload.PreviewResult, error) {
			stream, err := read()
			if err != nil {
				return savedupload.PreviewResult{}, err
			}
			preview, domain := service.PreviewUpload(ctx, namespace, stream)
			return preview, savedDomain(domain)
		},
		Save: func(ctx context.Context, namespace string, read func() (savedupload.Stream, savedupload.Confirmation, error)) (savedupload.Upload, error) {
			stream, confirmation, err := read()
			if err != nil {
				return savedupload.Upload{}, err
			}
			upload, domain := service.SaveUpload(ctx, namespace, stream, confirmation)
			return upload, savedDomain(domain)
		},
		Delete: func(_ context.Context, namespace, uploadID string) error {
			return savedDomain(service.DeleteByID(namespace, uploadID))
		},
	}
}

func savedDomain(domain *consolecore.Error) error {
	if domain == nil {
		return nil
	}
	return domain
}

type importTraceInput struct {
	destinationInput
	Mode              string  `json:"mode"`
	TraceBase64       string  `json:"traceBase64"`
	TraceID           string  `json:"traceId,omitempty"`
	RecordedNamespace *string `json:"recordedNamespace,omitempty"`
	Overwrite         *bool   `json:"overwrite,omitempty"`
}

type savedMutationResult struct {
	destinationInput
	UploadID string `json:"uploadId"`
	Source   string `json:"source"`
}

func destinationSchema(schema *jsonschema.Schema, cloud, required bool) {
	field, excluded := "namespace", "applicationId"
	if cloud {
		field, excluded = excluded, field
	}
	delete(schema.Properties, excluded)
	minimum := 1
	schema.Properties[field].MinLength = &minimum
	if required {
		schema.Required = append(schema.Required, field)
	}
}

func (scope destinationInput) destination(cloud bool) string {
	if cloud {
		return scope.ApplicationID
	}
	return scope.Namespace
}

func destinationFields(cloud bool, namespace string) destinationInput {
	if cloud {
		return destinationInput{ApplicationID: namespace}
	}
	return destinationInput{Namespace: namespace}
}

func addSavedUploadTools(server *mcp.Server, cloud bool, options func(context.Context) ServerOptions) {
	limit := "1 MiB"
	if cloud {
		limit = "32 MiB"
	}
	mutation := func(destructive bool) *mcp.ToolAnnotations {
		world := false
		return &mcp.ToolAnnotations{DestructiveHint: &destructive, OpenWorldHint: &world}
	}
	importSchema := traceInputSchema[importTraceInput]()
	destinationSchema(importSchema, cloud, true)
	enumProperty(importSchema, "mode", "preview", "save")
	importSchema.Properties["recordedNamespace"] = compactString()
	importSchema.Properties["overwrite"] = compactBoolean()
	importTool := &mcp.Tool{Name: ImportTraceToolName, Annotations: mutation(true), InputSchema: importSchema,
		Description: "Preview or save padded base64. Confirm traceId and recordedNamespace; set overwrite to replace. Encoded HTTP limit: " + limit + ". Use raw REST or the browser for larger files."}
	mcp.AddTool(server, importTool, func(ctx context.Context, _ *mcp.CallToolRequest, input importTraceInput) (*mcp.CallToolResult, any, error) {
		return importTrace(ctx, options(ctx), input)
	})
	deleteSchema := traceInputSchema[getTraceInput]()
	delete(deleteSchema.Properties, "traceId")
	deleteSchema.Required = []string{"source", "uploadId"}
	destinationSchema(deleteSchema, cloud, true)
	enumProperty(deleteSchema, "source", savedUploadSource)
	deleteTool := &mcp.Tool{Name: DeleteSavedUploadToolName, Annotations: mutation(true), InputSchema: deleteSchema,
		Description: "Delete one saved original from its destination."}
	mcp.AddTool(server, deleteTool, func(ctx context.Context, _ *mcp.CallToolRequest, input getTraceInput) (*mcp.CallToolResult, any, error) {
		opts := options(ctx)
		namespace := input.destination(opts.cloud)
		if opts.persistent.Delete == nil {
			return savedMutationOutcome(ctx, opts, nil, unavailableInspectionError(""))
		}
		return savedMutationOutcome(ctx, opts, savedMutationResult{destinationFields(opts.cloud, namespace), input.UploadID, input.Source},
			opts.persistent.Delete(ctx, namespace, input.UploadID))
	})
}

func importTrace(ctx context.Context, options ServerOptions, input importTraceInput) (*mcp.CallToolResult, any, error) {
	namespace := input.destination(options.cloud)
	read := func() (savedupload.Stream, error) {
		if input.TraceBase64 == "" || strings.ContainsAny(input.TraceBase64, "\r\n") {
			return savedupload.Stream{}, invalidTraceArgument("Send the original NDJSON as standard padded base64 in traceBase64.")
		}
		raw, err := base64.StdEncoding.Strict().DecodeString(input.TraceBase64)
		if err != nil {
			return savedupload.Stream{}, invalidTraceArgument("Send the original NDJSON as standard padded base64 in traceBase64.")
		}
		return savedupload.Stream{Raw: bytes.NewReader(raw), DeclaredLength: int64(len(raw))}, nil
	}
	var outcome any
	var err error
	if input.Mode == "preview" && options.persistent.Preview != nil {
		outcome, err = options.persistent.Preview(ctx, namespace, func() (savedupload.Stream, error) {
			if input.TraceID != "" || input.RecordedNamespace != nil || input.Overwrite != nil {
				return savedupload.Stream{}, invalidTraceArgument("Preview accepts the original and current destination only.")
			}
			return read()
		})
	} else if input.Mode == "save" && options.persistent.Save != nil {
		var upload savedupload.Upload
		upload, err = options.persistent.Save(ctx, namespace, func() (savedupload.Stream, savedupload.Confirmation, error) {
			if input.RecordedNamespace == nil || strings.TrimSpace(input.TraceID) == "" {
				return savedupload.Stream{}, savedupload.Confirmation{}, invalidTraceArgument("Confirm the selected destination, trace ID, and recorded namespace.")
			}
			stream, err := read()
			return stream, savedupload.Confirmation{
				Destination: namespace, Overwrite: input.Overwrite != nil && *input.Overwrite,
				RecordedFacts: savedupload.RecordedFacts{UploadID: savedupload.IDForTrace(input.TraceID), RecordedNamespace: *input.RecordedNamespace},
			}, err
		})
		outcome = upload.Result()
	} else {
		err = unavailableInspectionError("")
	}
	var domain *consolecore.Error
	if errors.As(err, &domain) && domain.Code == consolecore.CodeLimitExceeded && domain.Details.LimitName == "traceImportBytes" {
		err = consolecore.NewError(domain.Code, domain.Message+" Use raw REST or the browser for larger transfers within the applicable import limits.", domain.TargetScopeID, domain.Details, domain.Unwrap())
	}
	return savedMutationOutcome(ctx, options, outcome, err)
}

func savedMutationOutcome(ctx context.Context, options ServerOptions, value any, failure error) (*mcp.CallToolResult, any, error) {
	if failure != nil {
		var outcome CloudToolError
		if errors.As(failure, &outcome) {
			result := &mcp.CallToolResult{StructuredContent: outcome.Data}
			result.SetError(outcome)
			return result, nil, nil
		}
		result, envelope, err := checkedTraceFailure[any](ctx, options, failure)
		return result, envelope, err
	}
	if err := authenticationGenerationError(ctx, options); err != nil {
		return nil, nil, err
	}
	if options.cloud {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: mechanicalTraceText(value)}}}, value, nil
	}
	return successResult(value, mechanicalTraceText(value))
}
