package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/observability"
)

// Server is the Mini App HTTP server. It implements coordinator.Server so the
// coordinator can register it next to the Telegram bot.
type Server struct {
	listen string
	params Params
	srv    *http.Server
}

// NewServer creates a Mini App server bound to listen. All dependencies travel
// in Params, the same struct newHandler consumes.
func NewServer(listen string, params Params) *Server {
	if params.Sessions == nil && params.SessionRepo != nil {
		// The server owns its session store unless a caller supplies one; only tests do.
		params.Sessions = newSessionStoreWithJanitor(params.SessionRepo, sessionMaxAge, janitorInterval, janitorTasks(
			buildGuestPurgeCallback(params.Scheduler, params.Allowlist.Unrestricted()),
			buildAccessTokenPurgeCallback(params.AccessTokens),
			buildOAuthPurgeCallback(params.OAuth),
		))
	}
	return &Server{
		listen: listen,
		params: params,
	}
}

func (s *Server) Start(ctx context.Context) error {
	handler, err := newHTTPHandler(s.params)
	if err != nil {
		return err
	}

	s.srv = &http.Server{
		Addr:         s.listen,
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	slog.Info("Mini App server starting", "listen", s.listen, "dev_mode", s.params.DevMode, "allowed_ids", s.params.Allowlist.Size(), "unrestricted", s.params.Allowlist.Unrestricted())

	errCh := make(chan error, 1)
	go func() {
		if err := s.srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		return nil
	case err := <-errCh:
		return err
	}
}

// Stop gracefully shuts down the HTTP server and stops the session janitor so
// the process can exit cleanly.
func (s *Server) Stop(ctx context.Context) error {
	if s.srv == nil {
		return nil
	}
	slog.Info("Mini App server stopping", "listen", s.listen)
	if err := s.srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("mini app server shutdown: %w", err)
	}
	if s.params.Sessions != nil {
		s.params.Sessions.Close()
	}
	return nil
}

func (s *Server) Name() string { return "Mini App Server" }

// newHTTPHandler assembles the shipped middleware chain. Server.Start and the
// end-to-end test share it, so the composition under test is the real one.
func newHTTPHandler(params Params) (http.Handler, error) {
	handler, err := newHandler(params)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	handler.registerRoutes(mux)
	return requestLogging(recoverPanics(rejectCrossOrigin(mux)), handler.cookieName, params.Metrics), nil
}

// Recover at the HTTP boundary so failures retain an honest status and response format.
func recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			slog.Error("mini app handler panic",
				"panic", fmt.Sprint(rec),
				"method", r.Method,
				"path", r.URL.Path,
				"stack", string(debug.Stack()),
			)
			renderError(w, r, http.StatusInternalServerError, localeText(r, "Internal Server Error", "發生錯誤（500 Internal Server Error）"))
		}()
		next.ServeHTTP(w, r)
	})
}

// rejectCrossOrigin refuses state-changing requests a browser marks as
// cross-origin (Sec-Fetch-Site, or Origin against Host). SameSite=Lax alone
// still sends the session cookie to sibling subdomains of the same site, so a
// compromised neighbour could otherwise POST /ui/answer or mint live tokens.
func rejectCrossOrigin(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slog.Warn("rejected cross-origin request", "method", r.Method, "path", r.URL.Path, "sec_fetch_site", r.Header.Get("Sec-Fetch-Site"))
		renderError(w, r, http.StatusForbidden, "cross-origin request rejected")
	}))
	return cop.Handler(next)
}

// statusWriter captures the response status for the request log; WriteHeader
// may legitimately never fire when a handler only calls Write.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 && code >= 200 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// requestLogging emits one INFO line per request with the outcome and whether
// the session cookie rode along — the absence of that cookie on top-level
// navigation is exactly what used to make /ui/admin undiagnosable. Probes are
// skipped: they hit every few seconds and never carry a session.
func requestLogging(next http.Handler, cookieName string, metrics *observability.Metrics) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ui/health" {
			next.ServeHTTP(w, r)
			return
		}
		if metrics != nil {
			metrics.Begin()
		}
		start := time.Now()
		hasSession := false
		if _, err := r.Cookie(cookieName); err == nil {
			hasSession = true
		}
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		elapsed := time.Since(start)
		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		if metrics != nil {
			metrics.End(r.Method, r.Pattern, sw.status, elapsed)
		}
		slog.InfoContext(r.Context(), "mini app request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"duration", elapsed.String(),
			"session_cookie", hasSession,
		)
	})
}

func (s *Server) Description() string {
	if s.params.Allowlist.Unrestricted() {
		return fmt.Sprintf("Serves the nihon-go-fsrs web app on %s (unrestricted: no allowed IDs configured)", s.listen)
	}
	return fmt.Sprintf("Serves the nihon-go-fsrs web app on %s (allowed IDs: %d)", s.listen, s.params.Allowlist.Size())
}
