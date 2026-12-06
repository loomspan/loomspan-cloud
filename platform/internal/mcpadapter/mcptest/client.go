// Package mcptest drives the official SDK client against local HTTP fixtures.
package mcptest

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Session struct{ client *mcp.ClientSession }

func Connect(ctx context.Context, endpoint, bearer string) (*Session, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "local-test-companion", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: endpoint,
		HTTPClient: &http.Client{
			Transport:     bearerTransport(bearer),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		return nil, err
	}
	return &Session{client: session}, nil
}

type bearerTransport string

func (bearer bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", string(bearer))
	return http.DefaultTransport.RoundTrip(clone)
}

func (session *Session) Close() error { return session.client.Close() }

func (session *Session) ServerInfo() *mcp.Implementation {
	return session.client.InitializeResult().ServerInfo
}

type Tool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	Annotations *mcp.ToolAnnotations
}

func (session *Session) Tools(ctx context.Context) ([]Tool, error) {
	var tools []Tool
	for tool, err := range session.client.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		schema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			return nil, err
		}
		tools = append(tools, Tool{Name: tool.Name, Description: tool.Description, InputSchema: schema, Annotations: tool.Annotations})
	}
	return tools, nil
}

func (session *Session) Call(ctx context.Context, name string, arguments map[string]any) (json.RawMessage, bool, error) {
	result, err := session.CallResult(ctx, name, arguments)
	return result.Structured, result.IsError, err
}

type ToolResult struct {
	Structured json.RawMessage
	Text       string
	IsError    bool
}

func (session *Session) CallResult(ctx context.Context, name string, arguments any) (ToolResult, error) {
	result, err := session.client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		return ToolResult{}, err
	}
	structured, err := json.Marshal(result.StructuredContent)
	var lines []string
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			lines = append(lines, text.Text)
		}
	}
	return ToolResult{structured, strings.Join(lines, "\n"), result.IsError}, err
}
