package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
)

// emptyObjectSchema accepts only an empty arguments object.
var emptyObjectSchema = json.RawMessage(`{"type":"object","additionalProperties":false}`)

func (s *Server) dispatch(ctx context.Context, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return s.initialize(req)
	case "server/discover":
		if req.modern {
			return s.discover(), nil
		}
	case "ping":
		return s.complete(req, map[string]any{}), nil
	case "tools/list":
		return s.complete(req, map[string]any{"tools": s.toolList(ctx)}), nil
	case "tools/call":
		return s.callTool(ctx, req)
	}
	return nil, &rpcError{Code: codeMethodNotFound, Message: "Method not found: " + req.Method}
}

// complete marks a result of revision Version as final; earlier revisions
// have no resultType.
func (s *Server) complete(req request, result map[string]any) map[string]any {
	if req.modern {
		result["resultType"] = "complete"
	}
	return result
}

func (s *Server) serverInfo() map[string]string {
	return map[string]string{"name": s.cfg.Name, "version": s.cfg.Version}
}

func (s *Server) capabilities() map[string]any {
	return map[string]any{"tools": map[string]any{}}
}

// initialize answers the handshake of revisions before Version. The server
// keeps no session, so the handshake only settles the version.
func (s *Server) initialize(req request) (any, *rpcError) {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(req.Params) > 0 && json.Unmarshal(req.Params, &params) != nil {
		return nil, &rpcError{Code: codeInvalidParams, Message: "invalid initialize params"}
	}
	version := legacyVersions[0]
	if slices.Contains(legacyVersions, params.ProtocolVersion) {
		version = params.ProtocolVersion
	}
	result := map[string]any{
		"protocolVersion": version,
		"capabilities":    s.capabilities(),
		"serverInfo":      s.serverInfo(),
	}
	if s.cfg.Instructions != "" {
		result["instructions"] = s.cfg.Instructions
	}
	return result, nil
}

func (s *Server) discover() map[string]any {
	result := map[string]any{
		"resultType":        "complete",
		"supportedVersions": SupportedVersions(),
		"capabilities":      s.capabilities(),
		"_meta":             map[string]any{"io.modelcontextprotocol/serverInfo": s.serverInfo()},
	}
	if s.cfg.Instructions != "" {
		result["instructions"] = s.cfg.Instructions
	}
	return result
}

type toolInfo struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations map[string]any  `json:"annotations,omitempty"`
}

// toolList lists the tools the request may use, in the order they were
// configured, so clients can cache the list.
func (s *Server) toolList(ctx context.Context) []toolInfo {
	tools := make([]toolInfo, 0, len(s.cfg.Tools))
	for _, tool := range s.cfg.Tools {
		if !allowed(ctx, tool) {
			continue
		}
		info := toolInfo{Name: tool.Name, Title: tool.Title, Description: tool.Description, InputSchema: tool.InputSchema}
		if info.InputSchema == nil {
			info.InputSchema = emptyObjectSchema
		}
		switch {
		case tool.ReadOnly:
			info.Annotations = map[string]any{"readOnlyHint": true, "openWorldHint": false}
		case tool.Additive:
			info.Annotations = map[string]any{"readOnlyHint": false, "destructiveHint": false, "openWorldHint": false}
		}
		tools = append(tools, info)
	}
	return tools
}

func (s *Server) callTool(ctx context.Context, req request) (any, *rpcError) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal(req.Params, &params) != nil || params.Name == "" {
		return nil, &rpcError{Code: codeInvalidParams, Message: "tools/call needs a tool name"}
	}
	tool, ok := s.tools[params.Name]
	if !ok {
		return nil, &rpcError{Code: codeInvalidParams, Message: "Unknown tool: " + params.Name}
	}
	if !allowed(ctx, tool) {
		return s.complete(req, map[string]any{
			"content": []map[string]string{{"type": "text", "text": "This connection was not allowed to use " + tool.Name +
				". The learner can reconnect the app and allow " + tool.Scope + " to use it."}},
			"isError": true,
		}), nil
	}
	out, err := tool.Call(ctx, params.Arguments)
	var toolErr *ToolError
	switch {
	case errors.As(err, &toolErr):
		return s.complete(req, map[string]any{
			"content": []map[string]string{{"type": "text", "text": toolErr.Message}},
			"isError": true,
		}), nil
	case err != nil:
		slog.ErrorContext(ctx, "mcp tool failed", "tool", tool.Name, "error", err)
		return nil, &rpcError{Code: codeInternalError, Message: "the tool failed; try again later"}
	}
	text, err := json.Marshal(out)
	if err != nil {
		slog.ErrorContext(ctx, "mcp tool result does not encode", "tool", tool.Name, "error", err)
		return nil, &rpcError{Code: codeInternalError, Message: "the tool failed; try again later"}
	}
	return s.complete(req, map[string]any{
		"content":           []map[string]string{{"type": "text", "text": string(text)}},
		"structuredContent": json.RawMessage(text),
		"isError":           false,
	}), nil
}

func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data after the arguments object")
	}
	return nil
}
