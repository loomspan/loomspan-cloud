package mcpadapter

import (
	"context"
	"net/http"

	"github.com/loomspan/loomspan-cloud/platform/internal/release"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewCloudDiscoveryServer adapts the signed user's shared discovery operation.
// The Cloud HTTP composition authenticates requests before reaching this handler.
func NewCloudDiscoveryServer[Discovery any](maxBodyBytes int64, list func(context.Context) (Discovery, error)) http.Handler {
	sdk := mcp.NewServer(&mcp.Implementation{Name: "loomspan-cloud", Version: release.ProductVersion()}, nil)
	mcp.AddTool(sdk, &mcp.Tool{
		Name:        "list_applications",
		Description: "List applications accessible to the signed-in user.",
		Annotations: readOnlyAnnotations,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, Discovery, error) {
		result, err := list(ctx)
		return nil, result, err
	})
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return sdk }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxBodyBytes, PropagateRequestCancellation: true,
	})
}
