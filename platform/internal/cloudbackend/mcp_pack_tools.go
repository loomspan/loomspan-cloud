package cloudbackend

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

type cloudUploadPackInput struct {
	cloudApplicationInput
	ZIPBase64 string `json:"zipBase64"`
}

type cloudListPacksInput struct {
	cloudApplicationInput
	IncludeValidation bool `json:"includeValidation,omitempty"`
}

type cloudDownloadPackInput struct {
	cloudApplicationInput
	StagedRevisionID   string `json:"stagedRevisionId,omitempty"`
	PublicationVersion string `json:"publicationVersion,omitempty"`
}

type cloudValidatePackInput struct {
	cloudApplicationInput
	StagedRevisionID string `json:"stagedRevisionId"`
}

type cloudPublishPackInput struct {
	cloudApplicationInput
	SelectedRevisionID      string `json:"selectedRevisionId"`
	CurrentStagedRevisionID string `json:"currentStagedRevisionId,omitempty"`
}

func addPackMCPTools(server *mcpadapter.CloudServer) {
	addCloudTool(server, mcpadapter.CloudTool{Name: "upload_pack", Description: "Stage and validate the original ZIP, supplied as standard padded base64."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudUploadPackInput) (any, error) {
			result, err := call.state.Stage(ctx, call.caller, input.ApplicationID, func() ([]byte, error) {
				return decodeMCPPack(input.ZIPBase64)
			})
			var preflight *publicationpack.PreflightError
			if errors.As(err, &preflight) {
				return nil, mcpadapter.CloudToolError{Message: preflight.Message, Data: preflight}
			}
			return result, err
		})
	list := cloudInputSchema[cloudListPacksInput]()
	list.Properties["includeValidation"].Default = json.RawMessage("false")
	addCloudTool(server, mcpadapter.CloudTool{Name: "list_packs", Description: "List staged revisions and confirmed publications.", ReadOnly: true, InputSchema: list},
		func(ctx context.Context, call cloudMCPAdmission, input cloudListPacksInput) (any, error) {
			return call.state.ListRetainedPacks(ctx, call.caller, input.ApplicationID, inputValue(input.IncludeValidation))
		})
	download := cloudInputSchema[cloudDownloadPackInput]()
	minimumLength := 1
	download.Properties["stagedRevisionId"].MinLength = &minimumLength
	download.Properties["publicationVersion"].MinLength = &minimumLength
	download.OneOf = []*jsonschema.Schema{
		{Required: []string{"stagedRevisionId"}},
		{Required: []string{"publicationVersion"}},
	}
	addCloudTool(server, mcpadapter.CloudTool{Name: "download_pack", Description: "Download the original ZIP by exactly one staged revision ID or publication version.", ReadOnly: true, InputSchema: download},
		func(ctx context.Context, call cloudMCPAdmission, input cloudDownloadPackInput) (any, error) {
			selector := packSelector{kind: stagedPackSelector, id: input.StagedRevisionID}
			if input.PublicationVersion != "" {
				selector = packSelector{kind: publishedPackSelector, id: input.PublicationVersion}
			}
			pack, err := call.state.DownloadRetainedPack(ctx, call.caller, input.ApplicationID, inputValue(selector))
			if err != nil {
				return nil, mcpMissing(err, "Retained pack not found.")
			}
			return map[string]string{"zipBase64": base64.StdEncoding.EncodeToString(pack.data), "sha256": hex.EncodeToString(pack.digest[:])}, nil
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "validate_pack", Description: "Validate the exact staged revision again."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudValidatePackInput) (any, error) {
			result, err := call.state.Validate(ctx, call.caller, input.ApplicationID, inputValue(input.StagedRevisionID))
			return result, mcpMissing(err, "Staged revision not found.")
		})
	publish := cloudInputSchema[cloudPublishPackInput]()
	publish.Properties["selectedRevisionId"].MinLength = &minimumLength
	publish.Properties["currentStagedRevisionId"].MinLength = &minimumLength
	addCloudTool(server, mcpadapter.CloudTool{Name: "publish_pack", Description: "Publish a reviewed staged revision and wait for its outcome. Confirm a stale selection with the current staged revision ID.", InputSchema: publish},
		func(ctx context.Context, call cloudMCPAdmission, input cloudPublishPackInput) (any, error) {
			receipt, err := call.state.Publish(ctx, call.caller, input.ApplicationID, inputValue(publishSelection{
				selectedRevisionID: input.SelectedRevisionID, currentStagedRevisionID: input.CurrentStagedRevisionID,
			}))
			return cloudPublicationResult(receipt, err)
		})
	addCloudTool(server, mcpadapter.CloudTool{Name: "restart_application", Description: "Restart the confirmed publication and wait for its outcome."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudApplicationInput) (any, error) {
			receipt, err := call.state.Restart(ctx, call.caller, input.ApplicationID, inputValue(struct{}{}))
			return cloudPublicationResult(receipt, err)
		})
}

func decodeMCPPack(raw string) ([]byte, error) {
	if len(raw) > base64.StdEncoding.EncodedLen(publicationpack.MaxZIPBytes) {
		return nil, errStageTooLarge
	}
	const invalid = invalidApplicationInput("Send the original ZIP as standard padded base64 in zipBase64.")
	if strings.ContainsAny(raw, "\r\n") {
		return nil, invalid
	}
	data, err := base64.StdEncoding.Strict().DecodeString(raw)
	if err != nil {
		return nil, invalid
	}
	if len(data) > publicationpack.MaxZIPBytes {
		return nil, errStageTooLarge
	}
	return data, nil
}

func cloudPublicationResult(receipt publicationReceipt, err error) (any, error) {
	var selection publicationSelection
	switch {
	case errors.As(err, &selection):
		if selection.Code == "already_published" {
			return selection, nil
		}
		return nil, mcpadapter.CloudToolError{Message: selection.Message, Data: selection}
	case err != nil:
		return nil, err
	case receipt.Status == publicationFailed || receipt.Status == publicationUnknown:
		message := "The publication failed."
		if receipt.Message != nil {
			message = *receipt.Message
		}
		return nil, mcpadapter.CloudToolError{Message: message, Data: receipt}
	default:
		return receipt, nil
	}
}
