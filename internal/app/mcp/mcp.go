// Package mcp serves tools over the Model Context Protocol's Streamable HTTP
// transport.
//
// The server is stateless: every POST carries one JSON-RPC message and gets
// one JSON answer. It keeps no sessions and opens no event streams, so any
// replica can answer any request. It speaks revision 2026-07-28, where each
// request names its own protocol version, and still answers the initialize
// handshake of earlier revisions, so clients that have not moved yet connect
// too.
//
// Every request needs a bearer token; an Authenticator decides what the
// token grants. The package knows nothing about the tools it serves.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Version is the protocol revision the server speaks natively.
const Version = "2026-07-28"

// legacyVersions are the earlier revisions served after an initialize
// handshake, newest first.
var legacyVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

// SupportedVersions lists every protocol revision the server accepts, newest
// first.
func SupportedVersions() []string {
	return append([]string{Version}, legacyVersions...)
}

// JSON-RPC error codes, and the ones MCP reserves for itself.
const (
	codeParseError         = -32700
	codeInvalidRequest     = -32600
	codeMethodNotFound     = -32601
	codeInvalidParams      = -32602
	codeInternalError      = -32603
	codeHeaderMismatch     = -32020
	codeUnsupportedVersion = -32022
)

// Tool is one tool a client may call.
type Tool struct {
	// Name identifies the tool: ASCII letters, digits, '_', '-' and '.'.
	Name        string
	Title       string
	Description string
	// InputSchema is the JSON Schema of the arguments. Nil accepts only an
	// empty object.
	InputSchema json.RawMessage
	// ReadOnly tells the client the tool changes nothing.
	ReadOnly bool
	// Additive tells the client the tool only adds and never changes or
	// removes anything. It is ignored for a ReadOnly tool.
	Additive bool
	// Scope, when set, is the OAuth scope the tool needs beyond the server's.
	// A request whose token does not grant it, as told by GrantScope, does not
	// see the tool listed and cannot call it.
	Scope string
	// Call runs the tool with the raw arguments object. Its result is sent as
	// structured content and repeated as JSON text, so it must encode to a
	// JSON object. A *ToolError is shown to the model as a failed call it can
	// correct; any other error becomes an internal error.
	Call func(ctx context.Context, args json.RawMessage) (any, error)
}

// ToolError is a failure the model can act on, such as a bad argument. It is
// returned as a tool result marked as an error, not as a protocol error.
type ToolError struct {
	Message string
}

func (e *ToolError) Error() string { return e.Message }

// DecodeArgs decodes a tool's arguments into v, rejecting unknown fields. A
// failure is a *ToolError, so a tool can return it as is.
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

// GrantScope records the space-separated scope the request's token grants,
// so tools with a Scope of their own are offered only when it is granted. An
// Authenticator calls it on the context it returns.
func GrantScope(ctx context.Context, scope string) context.Context {
	return context.WithValue(ctx, grantedScopeKey{}, strings.Fields(scope))
}

// allowed reports whether the request may use tool.
func allowed(ctx context.Context, tool Tool) bool {
	if tool.Scope == "" {
		return true
	}
	granted, _ := ctx.Value(grantedScopeKey{}).([]string)
	return slices.Contains(granted, tool.Scope)
}

// Authenticator decides what a bearer token grants. It returns the context
// the tools run with, typically carrying the token's owner.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (context.Context, error)
}

// Errors an Authenticator returns to pick the HTTP answer. Any other error is
// an internal error.
var (
	// ErrInvalidToken answers 401: the token is unknown, expired or revoked,
	// or its owner may no longer sign in.
	ErrInvalidToken = errors.New("mcp: invalid access token")
	// ErrInsufficientScope answers 403: the token is valid but does not grant
	// the server's scope.
	ErrInsufficientScope = errors.New("mcp: access token lacks the required scope")
	// ErrRateLimited answers 429.
	ErrRateLimited = errors.New("mcp: too many requests")
)

// Config describes a Server.
type Config struct {
	// Name and Version identify the server to clients.
	Name    string
	Version string
	// Instructions tell the model how to use the tools.
	Instructions string
	Tools        []Tool
	// Auth checks the bearer token of every request. Required.
	Auth Authenticator
	// ResourceMetadata is the URL of the server's OAuth protected resource
	// metadata (RFC 9728), named in 401 answers so a client can find where
	// to sign in. Empty leaves it out.
	ResourceMetadata string
	// Scope is the OAuth scope the tools need, named in 401 and 403 answers.
	Scope string
	// AllowedOrigins are the browser origins, such as "https://example.com",
	// allowed besides the server's own host. A request with any other Origin
	// header is refused, to stop DNS rebinding.
	AllowedOrigins []string
}

// Server is an http.Handler serving one MCP endpoint.
type Server struct {
	cfg   Config
	tools map[string]Tool
}

// New builds a Server.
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
