package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/OpenTodoApp/opentodo/internal/agenttools"
	"github.com/OpenTodoApp/opentodo/internal/extensions"
	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
)

const extensionNamePrefix = "gameoftodo."
const extensionURIPrefix = "gameoftodo://extensions/"

// ExtensionCaller gates both listings and calls. Extension data is scoped to
// the account, so workspace-limited and dedicated agent credentials cannot
// access it.
func ExtensionCaller(ctx context.Context, c agenttools.Caller) bool {
	return c.UserID != "" && !c.IsAgentAccount && !opsync.Reached(ctx)
}

func (s *Server) extensionList(ctx context.Context, c agenttools.Caller, surface string) []extensions.Contribution {
	if !ExtensionCaller(ctx, c) {
		return nil
	}
	list, err := s.extensions.Contributions(ctx, surface)
	if err != nil {
		s.log.Warn("MCP extension catalog unavailable", "err", err)
	}
	return list
}

func (s *Server) extensionTools(ctx context.Context, c agenttools.Caller, base []any) []any {
	for _, d := range s.extensionList(ctx, c, extensions.MCPTool) {
		base = append(base, map[string]any{
			"name":        extensionNamePrefix + d.PluginID + "." + d.Name,
			"description": d.Description, "inputSchema": d.Schema(),
		})
	}
	return base
}

func (s *Server) extensionResources(ctx context.Context, c agenttools.Caller, base []resource) []resource {
	for _, d := range s.extensionList(ctx, c, extensions.MCPResource) {
		base = append(base, resource{
			URI:   extensionURIPrefix + d.PluginID + "/" + d.Name,
			Name:  extensionNamePrefix + d.PluginID + "." + d.Name,
			Title: d.Name, Description: d.Description, MimeType: jsonMime,
		})
	}
	return base
}

func (s *Server) extensionPrompts(ctx context.Context, c agenttools.Caller, base []promptInfo) []promptInfo {
	for _, d := range s.extensionList(ctx, c, extensions.MCPPrompt) {
		args := make([]promptArg, 0, len(d.Arguments))
		for _, name := range slices.Sorted(maps.Keys(d.Arguments)) {
			spec := d.Arguments[name]
			args = append(args, promptArg{Name: name, Description: spec.Description, Required: spec.Required})
		}
		base = append(base, promptInfo{Name: extensionNamePrefix + d.PluginID + "." + d.Name, Title: d.Name, Description: d.Description, Arguments: args})
	}
	return base
}

// extensionRequest returns handled=false for original MCP names and URIs.
func (s *Server) extensionRequest(ctx context.Context, c agenttools.Caller, surface string, params json.RawMessage) (any, bool, error) {
	var p struct {
		Name      string          `json:"name"`
		URI       string          `json:"uri"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal(params, &p) != nil {
		return nil, false, nil
	}
	prefix, separator, identifier := extensionNamePrefix, ".", p.Name
	if surface == extensions.MCPResource {
		prefix, separator, identifier = extensionURIPrefix, "/", p.URI
	}
	path, reserved := strings.CutPrefix(identifier, prefix)
	if !reserved {
		return nil, false, nil
	}
	id, name, valid := strings.Cut(path, separator)
	err := extensions.ErrUnavailable
	var out any
	if valid && ExtensionCaller(ctx, c) {
		out, err = s.extensions.Call(ctx, c.UserID, surface, id, name, p.Arguments)
	}
	if errors.Is(err, extensions.ErrUnavailable) {
		switch surface {
		case extensions.MCPResource:
			return nil, true, notFound(p.URI)
		case extensions.MCPTool:
			return toolResult{Content: []content{{Type: "text", Text: err.Error()}}, IsError: true}, true, nil
		}
		return nil, true, invalidParams("unknown extension prompt")
	}
	if errors.Is(err, extensions.ErrArguments) {
		return nil, true, invalidParams(err.Error())
	}
	if err != nil {
		if surface == extensions.MCPTool {
			return toolResult{Content: []content{{Type: "text", Text: extensions.ErrExecution.Error()}}, IsError: true}, true, nil
		}
		return nil, true, &rpcError{Code: CodeInternalError, Message: extensions.ErrExecution.Error()}
	}
	if surface == extensions.MCPPrompt {
		text, ok := out.(string)
		if !ok {
			return nil, true, &rpcError{Code: CodeInternalError, Message: "invalid extension prompt result"}
		}
		return map[string]any{"messages": []promptMessage{{Role: "user", Content: content{Type: "text", Text: text}}}}, true, nil
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, true, &rpcError{Code: CodeInternalError, Message: extensions.ErrExecution.Error()}
	}
	if surface == extensions.MCPResource {
		return map[string]any{"contents": []resourceContent{{URI: p.URI, MimeType: jsonMime, Text: string(raw)}}}, true, nil
	}
	result := toolResult{Content: []content{{Type: "text", Text: string(raw)}}}
	if raw[0] == '{' {
		result.StructuredContent = out
	}
	return result, true, nil
}
