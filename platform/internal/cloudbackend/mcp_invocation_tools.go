package cloudbackend

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
)

type cloudInvokeFile struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	DataBase64  string `json:"dataBase64"`
	Path        string `json:"path"`
}

type cloudInvokeInput struct {
	cloudApplicationInput
	Skill     string            `json:"skill"`
	Arguments json.RawMessage   `json:"arguments"`
	Files     []cloudInvokeFile `json:"files,omitempty"`
}

type cloudExecutionViewsInput struct {
	cloudApplicationInput
	ExecutionViewsEnabled bool `json:"executionViewsEnabled"`
}

func (backend *Backend) addInvocationMCPTools(server *mcpadapter.CloudServer) {
	schema := cloudInputSchema[cloudInvokeInput]()
	schema.Properties["arguments"] = &jsonschema.Schema{Type: "object"}
	schema.Properties["files"].Type, schema.Properties["files"].Types = "array", nil
	addCloudTool(server, mcpadapter.CloudTool{
		Name: "invoke_skill", Description: "Invoke one published skill by its local name.", InputSchema: schema,
	}, backend.invokeMCP)
	addCloudTool(server, mcpadapter.CloudTool{
		Name: "get_execution_views", Description: "Read the application's execution views setting.", ReadOnly: true,
	}, func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
		return call.state.GetApplicationExecutionViews(ctx, call.caller, input.ApplicationID)
	})
	addCloudTool(server, mcpadapter.CloudTool{
		Name: "set_execution_views", Description: "Set whether callers receive their invocation execution views.",
	}, func(ctx context.Context, call cloudMCPAdmission, input cloudExecutionViewsInput) (any, error) {
		err := call.state.SetApplicationExecutionViews(ctx, call.caller, input.ApplicationID, inputValue(input.ExecutionViewsEnabled))
		return executionViewsSetting{Enabled: input.ExecutionViewsEnabled}, err
	})
}

func (backend *Backend) invokeMCP(ctx context.Context, call cloudMCPAdmission, input cloudInvokeInput) (any, error) {
	ctx, cancel := context.WithDeadline(ctx, httpRequestArrival(ctx).Add(call.state.Startup.MissionTimeout.PublicInvokeBudget()))
	defer cancel()
	result, rejection, err := backend.Invoke(ctx, call.state, call.caller, input.ApplicationID, call.arrival, func() (invocationBody, error) {
		// Preserve the raw arguments so large integers and exact decimals reach Java.
		return encodeMCPInvoke(mcpadapter.CloudArguments(ctx))
	})
	var sizeRejection invocationRejection
	switch {
	case rejection != nil:
		return nil, mcpInvokeError(rejection.status, rejectedInvocation(*rejection))
	case errors.As(err, &sizeRejection):
		return nil, mcpInvokeError(sizeRejection.status, rejectedInvocation(sizeRejection))
	case err != nil:
		return nil, err
	}
	status, response := invocationWireResult(result)
	if status != http.StatusOK {
		return nil, mcpInvokeError(status, response)
	}
	return response, nil
}

func mcpInvokeError(status int, response invocationResponse) mcpadapter.CloudToolError {
	return mcpadapter.CloudToolError{Message: *response.Message, Data: struct {
		invocationResponse
		Status int `json:"status"`
	}{response, status}}
}

func encodeMCPInvoke(arguments json.RawMessage) (invocationBody, error) {
	var input cloudInvokeInput
	if !utf8.Valid(arguments) || json.Unmarshal(arguments, &input) != nil || !validJSONUnicodeEscapes(arguments) {
		return invocationBody{}, errInvalidInvocation
	}
	metadata := struct {
		Skill string                                `json:"skill"`
		Input json.RawMessage                       `json:"input"`
		Files []applicationclient.InvokeFileMapping `json:"files,omitempty"`
	}{Skill: input.Skill, Input: input.Arguments}
	if len(input.Files) == 0 {
		payload, err := json.Marshal(metadata)
		if err != nil {
			return invocationBody{}, errInvalidInvocation
		}
		return invocationBody{"application/json", bytes.NewReader(payload)}, nil
	}
	files := make([]applicationclient.InvokeFile, 0, len(input.Files))
	for _, file := range input.Files {
		if strings.ContainsAny(file.DataBase64, "\r\n") {
			return invocationBody{}, invalidApplicationInput("Each file's dataBase64 must use standard padded base64.")
		}
		payload, err := base64.StdEncoding.Strict().DecodeString(file.DataBase64)
		if err != nil {
			return invocationBody{}, invalidApplicationInput("Each file's dataBase64 must use standard padded base64.")
		}
		if !applicationclient.ValidInvokeFileHeaders(file.Filename, file.ContentType) {
			return invocationBody{}, invalidApplicationInput("Each file requires a valid filename and content type.")
		}
		files = append(files, applicationclient.InvokeFile{
			Path: file.Path, Filename: file.Filename, ContentType: file.ContentType, Data: payload,
		})
	}
	mediaType, payload, err := applicationclient.EncodeInvokeMultipart(files, func(mappings []applicationclient.InvokeFileMapping) ([]byte, error) {
		metadata.Files = mappings
		return json.Marshal(metadata)
	})
	if err != nil {
		return invocationBody{}, errInvalidInvocation
	}
	return invocationBody{mediaType, bytes.NewReader(payload)}, nil
}
