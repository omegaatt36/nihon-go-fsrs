// Package mcp serves tools over the Streamable HTTP transport of the Model Context
// Protocol. It keeps no sessions, so any replica can answer any request. Every request
// needs a bearer token, and an Authenticator decides what the token grants.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const Version = "2026-07-28"

var legacyVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

func SupportedVersions() []string {
	return append([]string{Version}, legacyVersions...)
}

const (
	codeParseError         = -32700
	codeInvalidRequest     = -32600
	codeMethodNotFound     = -32601
	codeInvalidParams      = -32602
	codeInternalError      = -32603
	codeHeaderMismatch     = -32020
	codeUnsupportedVersion = -32022
)

type Tool struct {
	Name        string
	Title       string
	Description string
	// InputSchema is the JSON Schema of the arguments. Nil accepts only an empty
	// object.
	InputSchema json.RawMessage
	ReadOnly    bool
	// Additive tells the client that the tool only adds. It is ignored for a ReadOnly
	// tool.
	Additive bool
	// Scope is an OAuth scope needed beyond the server's. Without it, as told by
	// GrantScope, the tool is neither listed nor callable.
	Scope string
	// Call returns a value that encodes to a JSON object. A *ToolError reaches the
	// model as a failed call it can correct; any other error becomes an internal
	// error.
	Call func(ctx context.Context, args json.RawMessage) (any, error)
}

type ToolError struct {
	Message string
}

func (e *ToolError) Error() string { return e.Message }

func DecodeArgs(args json.RawMessage, v any) error {
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}
	if err := decodeStrict(args, v); err != nil {
		return &ToolError{Message: "invalid arguments: " + err.Error()}
	}
	return nil
}

type grantedScopeKey struct{}

// GrantScope records the space-separated scope of the request's token. An
// Authenticator calls it on the context it returns.
func GrantScope(ctx context.Context, scope string) context.Context {
	return context.WithValue(ctx, grantedScopeKey{}, strings.Fields(scope))
}

func allowed(ctx context.Context, tool Tool) bool {
	if tool.Scope == "" {
		return true
	}
	granted, _ := ctx.Value(grantedScopeKey{}).([]string)
	return slices.Contains(granted, tool.Scope)
}

// Authenticator returns the context the tools run with. ErrInvalidToken,
// ErrInsufficientScope and ErrRateLimited pick the HTTP answer, and any other error is
// an internal error.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (context.Context, error)
}

var (
	ErrInvalidToken      = errors.New("mcp: invalid access token")
	ErrInsufficientScope = errors.New("mcp: access token lacks the required scope")
	ErrRateLimited       = errors.New("mcp: too many requests")
)

type Config struct {
	Name             string
	Version          string
	Instructions     string
	Tools            []Tool
	Auth             Authenticator
	ResourceMetadata string
	Scope            string
	// AllowedOrigins are the browser origins allowed besides the server's own host.
	// Any other Origin is refused, to stop DNS rebinding.
	AllowedOrigins []string
}

type Server struct {
	cfg   Config
	tools map[string]Tool
}

func New(cfg Config) (*Server, error) {
	if cfg.Auth == nil {
		return nil, errors.New("mcp: an authenticator is required")
	}
	tools := make(map[string]Tool, len(cfg.Tools))
	for _, tool := range cfg.Tools {
		if tool.Name == "" || tool.Call == nil {
			return nil, fmt.Errorf("mcp: tool %q needs a name and a call", tool.Name)
		}
		if _, dup := tools[tool.Name]; dup {
			return nil, fmt.Errorf("mcp: duplicate tool %q", tool.Name)
		}
		tools[tool.Name] = tool
	}
	cfg.Tools = slices.Clone(cfg.Tools)
	return &Server{cfg: cfg, tools: tools}, nil
}
