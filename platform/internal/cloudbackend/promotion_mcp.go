package cloudbackend

import (
	"context"
	"errors"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

type cloudPromotePackInput struct {
	promotionSelection
	DestinationApplicationID string `json:"destinationApplicationId"`
}

func addPromotionMCPTool(server *mcpadapter.CloudServer) {
	addCloudTool(server, mcpadapter.CloudTool{Name: "promote_pack", Description: "Stage a retained source publication for review in the destination application."},
		func(ctx context.Context, call cloudMCPAdmission, input cloudPromotePackInput) (any, error) {
			result, err := call.state.Promote(ctx, call.caller, input.DestinationApplicationID, inputValue(input.promotionSelection))
			var preflight *publicationpack.PreflightError
			var sourceErr promotionSourceError
			switch {
			case errors.As(err, &preflight):
				return nil, mcpadapter.CloudToolError{Message: preflight.Message, Data: preflight}
			case errors.As(err, &sourceErr):
				return nil, mcpMissing(sourceErr.error, "Retained pack not found.")
			default:
				return result, err
			}
		})
}
