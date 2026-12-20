package openai_compat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ApprovalHandler must present the exact MCP elicitation request to the user
// and return accept, decline or cancel. It is required before write tools are
// exposed to an OpenAI-compatible function-calling host.
type ApprovalHandler func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error)

// Function describes a function in the OpenAI Chat Completions tools format.
type Function struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

// Tool is directly serializable into the OpenAI-compatible Chat Completions
// tools array. Safety metadata is available to the host but omitted from the
// JSON sent to model providers.
type Tool struct {
	Type                 string   `json:"type"`
	Function             Function `json:"function"`
	ReadOnly             bool     `json:"-"`
	RequiresConfirmation bool     `json:"-"`
	Destructive          bool     `json:"-"`
	Idempotent           bool     `json:"-"`
}

// ResponsesTool is the OpenAI Responses API function-tool shape.
type ResponsesTool struct {
	Type                 string          `json:"type"`
	Name                 string          `json:"name"`
	Description          string          `json:"description,omitempty"`
	Parameters           json.RawMessage `json:"parameters"`
	ReadOnly             bool            `json:"-"`
	RequiresConfirmation bool            `json:"-"`
	Destructive          bool            `json:"-"`
	Idempotent           bool            `json:"-"`
}

// FunctionResult is ready to use as the content of a Chat Completions
// tool-result message. IsError should be passed through to host-side logging;
// the textual output remains visible to the model for correction.
type FunctionResult struct {
	Output  string `json:"output"`
	IsError bool   `json:"is_error,omitempty"`
}

type Bridge struct {
	serverSession *mcp.ServerSession
	clientSession *mcp.ClientSession
	tools         map[string]Tool
}

// New creates an in-process MCP client for an already-configured TRMM MCP
// server. No TCP listener, external service or additional credential is used.
// If approve is nil, only read-only tools are exported. If approve is set,
// write tools are exported and each call must pass through that handler.
func New(ctx context.Context, server *mcp.Server, approve ApprovalHandler) (*Bridge, error) {
	if server == nil {
		return nil, fmt.Errorf("MCP server is required")
	}
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		return nil, fmt.Errorf("connect in-process MCP server: %w", err)
	}
	options := &mcp.ClientOptions{}
	if approve != nil {
		options.ElicitationHandler = func(ctx context.Context, request *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
			return approve(ctx, request)
		}
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "trmm-openai-function-bridge", Version: "1"}, options)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		_ = serverSession.Close()
		return nil, fmt.Errorf("initialize in-process MCP client: %w", err)
	}
	bridge := &Bridge{serverSession: serverSession, clientSession: clientSession, tools: make(map[string]Tool)}
	// Tools iterates every tools/list page and surfaces any paging error.
	for item, listErr := range clientSession.Tools(ctx, nil) {
		if listErr != nil {
			_ = bridge.Close()
			return nil, fmt.Errorf("list MCP tools: %w", listErr)
		}
		if item == nil || strings.TrimSpace(item.Name) == "" {
			continue
		}
		readOnly := item.Annotations != nil && item.Annotations.ReadOnlyHint
		if !readOnly && approve == nil {
			continue
		}
		parameters, err := json.Marshal(item.InputSchema)
		if err != nil {
			_ = bridge.Close()
			return nil, fmt.Errorf("encode schema for MCP tool %q: %w", item.Name, err)
		}
		if len(parameters) == 0 || string(parameters) == "null" {
			parameters = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		tool := Tool{Type: "function", Function: Function{Name: item.Name, Description: item.Description, Parameters: parameters}, ReadOnly: readOnly, RequiresConfirmation: !readOnly, Destructive: !readOnly}
		if item.Annotations != nil {
			if item.Annotations.DestructiveHint != nil {
				tool.Destructive = *item.Annotations.DestructiveHint
			}
			tool.Idempotent = item.Annotations.IdempotentHint
		}
		bridge.tools[item.Name] = tool
	}
	return bridge, nil
}

// Tools returns Chat Completions-compatible function tools in stable name order.
func (b *Bridge) Tools() []Tool {
	if b == nil {
		return nil
	}
	out := make([]Tool, 0, len(b.tools))
	for _, tool := range b.tools {
		out = append(out, tool)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Function.Name < out[j-1].Function.Name; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// ResponsesTools returns the equivalent flat Responses API tool definitions.
func (b *Bridge) ResponsesTools() []ResponsesTool {
	chatTools := b.Tools()
	out := make([]ResponsesTool, 0, len(chatTools))
	for _, tool := range chatTools {
		out = append(out, ResponsesTool{Type: "function", Name: tool.Function.Name, Description: tool.Function.Description, Parameters: tool.Function.Parameters, ReadOnly: tool.ReadOnly, RequiresConfirmation: tool.RequiresConfirmation, Destructive: tool.Destructive, Idempotent: tool.Idempotent})
	}
	return out
}

// Call executes one previously exported function through the original MCP
// server. Arguments must be a JSON object, as required by MCP and OpenAI tools.
func (b *Bridge) Call(ctx context.Context, name string, arguments json.RawMessage) (FunctionResult, error) {
	if b == nil || b.clientSession == nil {
		return FunctionResult{}, fmt.Errorf("function bridge is closed")
	}
	if _, ok := b.tools[name]; !ok {
		return FunctionResult{}, fmt.Errorf("function %q is not exported by this bridge", name)
	}
	if len(arguments) == 0 {
		arguments = json.RawMessage(`{}`)
	}
	var values map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(arguments)))
	decoder.UseNumber()
	if err := decoder.Decode(&values); err != nil {
		return FunctionResult{}, fmt.Errorf("function arguments must be a JSON object: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return FunctionResult{}, fmt.Errorf("function arguments must contain exactly one JSON object")
		}
		return FunctionResult{}, fmt.Errorf("function arguments contain trailing data: %w", err)
	}
	if values == nil {
		return FunctionResult{}, fmt.Errorf("function arguments must be a JSON object")
	}
	result, err := b.clientSession.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: values})
	if err != nil {
		return FunctionResult{}, fmt.Errorf("execute MCP tool %q: %w", name, err)
	}
	if result == nil {
		return FunctionResult{Output: "(empty tool result)"}, nil
	}
	return FunctionResult{Output: resultText(result), IsError: result.IsError}, nil
}

func resultText(result *mcp.CallToolResult) string {
	if result == nil {
		return "(empty tool result)"
	}
	if result.StructuredContent != nil {
		if data, err := json.Marshal(result.StructuredContent); err == nil {
			return string(data)
		}
	}
	var parts []string
	for _, content := range result.Content {
		if textContent, ok := content.(*mcp.TextContent); ok {
			parts = append(parts, textContent.Text)
			continue
		}
		if data, err := json.Marshal(content); err == nil {
			parts = append(parts, string(data))
		}
	}
	if len(parts) == 0 {
		return "(empty tool result)"
	}
	return strings.Join(parts, "\n")
}

// Close releases both ends of the in-memory MCP session.
func (b *Bridge) Close() error {
	if b == nil {
		return nil
	}
	var first error
	if b.clientSession != nil {
		if err := b.clientSession.Close(); err != nil {
			first = err
		}
		b.clientSession = nil
	}
	if b.serverSession != nil {
		if err := b.serverSession.Close(); err != nil && first == nil {
			first = err
		}
		b.serverSession = nil
	}
	return first
}
