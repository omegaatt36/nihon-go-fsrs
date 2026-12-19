package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// maxBody bounds a request body; every request this server takes is small.
const maxBody = 64 << 10

// Header names of the Streamable HTTP transport.
const (
	headerProtocolVersion = "MCP-Protocol-Version"
	headerMethod          = "Mcp-Method"
	headerName            = "Mcp-Name"
)

// metaProtocolVersion is the _meta key a modern request names its version in.
const metaProtocolVersion = "io.modelcontextprotocol/protocolVersion"

// message is any JSON-RPC message a client may send.
type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// request is one JSON-RPC request being answered.
type request struct {
	message
	// modern is set when the request names revision Version, and its
	// results then carry resultType.
	modern bool
}

// ServeHTTP answers one POST to the MCP endpoint.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.originAllowed(r) {
		writeJSON(w, http.StatusForbidden, response{JSONRPC: "2.0", Error: &rpcError{Code: codeInvalidRequest, Message: "origin not allowed"}})
		return
	}
	if r.Method != http.MethodPost {
		// Revision 2026-07-28 has no GET stream and no sessions to DELETE.
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	ctx, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, http.StatusText(http.StatusRequestEntityTooLarge), http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "could not read the request body", http.StatusBadRequest)
		return
	}
	var msg message
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && trimmed[0] == '[' {
		writeError(w, http.StatusBadRequest, nil, codeInvalidRequest, "batches are not supported", nil)
		return
	}
	if err := json.Unmarshal(body, &msg); err != nil {
		writeError(w, http.StatusBadRequest, nil, codeParseError, "parse error", nil)
		return
	}
	if msg.JSONRPC != "2.0" {
		writeError(w, http.StatusBadRequest, nil, codeInvalidRequest, `jsonrpc must be "2.0"`, nil)
		return
	}
	if msg.Method == "" || isNull(msg.ID) {
		// A notification, or a response an older client sent back: nothing
		// here needs either.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if !validID(msg.ID) {
		writeError(w, http.StatusBadRequest, nil, codeInvalidRequest, "id must be a string or a number", nil)
		return
	}
	req, status, rerr := s.classify(r, msg)
	if rerr != nil {
		writeError(w, status, msg.ID, rerr.Code, rerr.Message, rerr.Data)
		return
	}
	result, rerr := s.dispatch(ctx, req)
	if rerr != nil {
		status := http.StatusOK
		if req.modern {
			status = modernStatus(rerr.Code)
		}
		writeError(w, status, msg.ID, rerr.Code, rerr.Message, rerr.Data)
		return
	}
	writeJSON(w, http.StatusOK, response{JSONRPC: "2.0", ID: msg.ID, Result: result})
}

// authenticate checks the bearer token and writes the refusal when it does
// not pass.
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (context.Context, bool) {
	token, found := bearerToken(r)
	if !found {
		s.challenge(w, http.StatusUnauthorized, "")
		return nil, false
	}
	ctx, err := s.cfg.Auth.Authenticate(r.Context(), token)
	switch {
	case err == nil:
		return ctx, true
	case errors.Is(err, ErrInvalidToken):
		s.challenge(w, http.StatusUnauthorized, "invalid_token")
	case errors.Is(err, ErrInsufficientScope):
		s.challenge(w, http.StatusForbidden, "insufficient_scope")
	case errors.Is(err, ErrRateLimited):
		w.Header().Set("Retry-After", "60")
		http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
	default:
		slog.ErrorContext(r.Context(), "mcp authentication failed", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
	return nil, false
}

// challenge refuses a request with a Bearer challenge that points the client
// to the resource metadata, so it can sign in (RFC 6750, RFC 9728).
func (s *Server) challenge(w http.ResponseWriter, status int, code string) {
	var params []string
	if code != "" {
		params = append(params, `error="`+code+`"`)
	}
	if s.cfg.ResourceMetadata != "" {
		params = append(params, `resource_metadata="`+s.cfg.ResourceMetadata+`"`)
	}
	if s.cfg.Scope != "" {
		params = append(params, `scope="`+s.cfg.Scope+`"`)
	}
	value := "Bearer"
	if len(params) > 0 {
		value += " " + strings.Join(params, ", ")
	}
	w.Header().Set("WWW-Authenticate", value)
	http.Error(w, http.StatusText(status), status)
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	token = strings.TrimSpace(token)
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}

// originAllowed accepts a request with no Origin header, one from the
// server's own host, or one from a configured origin.
func (s *Server) originAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if slices.Contains(s.cfg.AllowedOrigins, origin) {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host)
}

// classify picks the protocol revision of a request and, for revision
// Version, checks that the mirrored headers match the body.
func (s *Server) classify(r *http.Request, msg message) (request, int, *rpcError) {
	req := request{message: msg}
	if msg.Method == "initialize" {
		// The legacy handshake names its version in the body.
		return req, 0, nil
	}
	version := r.Header.Get(headerProtocolVersion)
	switch {
	case version == "":
		// Clients older than 2025-06-18 sent no version header.
		return req, 0, nil
	case slices.Contains(legacyVersions, version):
		return req, 0, nil
	case version != Version:
		return req, http.StatusBadRequest, &rpcError{
			Code: codeUnsupportedVersion, Message: "Unsupported protocol version",
			Data: map[string]any{"supported": SupportedVersions(), "requested": version},
		}
	}
	req.modern = true
	if got := r.Header.Get(headerMethod); got != msg.Method {
		return req, http.StatusBadRequest, mismatch("Mcp-Method header " + quote(got) + " does not match method " + quote(msg.Method))
	}
	var params struct {
		Meta map[string]json.RawMessage `json:"_meta"`
		Name *string                    `json:"name"`
		URI  *string                    `json:"uri"`
	}
	if len(msg.Params) > 0 && json.Unmarshal(msg.Params, &params) != nil {
		return req, http.StatusBadRequest, &rpcError{Code: codeInvalidParams, Message: "params must be an object"}
	}
	var bodyVersion string
	if raw, ok := params.Meta[metaProtocolVersion]; ok {
		_ = json.Unmarshal(raw, &bodyVersion)
	}
	if bodyVersion != version {
		return req, http.StatusBadRequest, mismatch(headerProtocolVersion + " header " + quote(version) + " does not match _meta version " + quote(bodyVersion))
	}
	switch msg.Method {
	case "tools/call", "prompts/get", "resources/read":
		want := params.Name
		if msg.Method == "resources/read" {
			want = params.URI
		}
		got, ok := decodeHeaderValue(r.Header.Get(headerName))
		if !ok || want == nil || got != *want {
			return req, http.StatusBadRequest, mismatch("Mcp-Name header does not match the request body")
		}
	}
	return req, 0, nil
}

func mismatch(message string) *rpcError {
	return &rpcError{Code: codeHeaderMismatch, Message: "Header mismatch: " + message}
}

func quote(s string) string { return "'" + s + "'" }

// decodeHeaderValue undoes the =?base64?…?= encoding clients use for values
// that are not plain ASCII.
func decodeHeaderValue(v string) (string, bool) {
	if v == "" {
		return "", false
	}
	inner, ok := strings.CutPrefix(v, "=?base64?")
	if !ok {
		return v, true
	}
	inner, ok = strings.CutSuffix(inner, "?=")
	if !ok {
		return "", false
	}
	decoded, err := base64.StdEncoding.DecodeString(inner)
	if err != nil {
		return "", false
	}
	return string(decoded), true
}

// modernStatus is the HTTP status revision Version gives a JSON-RPC error.
func modernStatus(code int) int {
	switch code {
	case codeMethodNotFound:
		return http.StatusNotFound
	case codeInternalError:
		return http.StatusInternalServerError
	case codeInvalidRequest, codeInvalidParams, codeHeaderMismatch, codeUnsupportedVersion:
		return http.StatusBadRequest
	default:
		return http.StatusOK
	}
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

func validID(raw json.RawMessage) bool {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	switch v.(type) {
	case string, float64:
		return true
	default:
		return false
	}
}

func writeError(w http.ResponseWriter, status int, id json.RawMessage, code int, message string, data any) {
	writeJSON(w, status, response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message, Data: data}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
