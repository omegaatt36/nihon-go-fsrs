package webapp

import (
	"log/slog"
	"net/http"
)

// securityMessage and the event and reason names below are read by log
// watchers such as CrowdSec, as docs/security.md describes. Treat them as an
// interface: add names, but do not rename them.
const securityMessage = "security event"

const (
	eventSignInFailed = "sign_in_failed"
	eventRateLimited  = "rate_limited"
	eventJoin         = "join"
	eventAdminDenied  = "admin_denied"

	reasonCode       = "code"
	reasonTelegram   = "telegram"
	reasonProvider   = "provider"
	reasonNotAllowed = "not_allowed"
	reasonGuest      = "guest"
	reasonJoin       = "join"
	reasonOAuth      = "oauth"
	reasonRequested  = "requested"
	reasonRepeated   = "repeated"
	reasonQueueFull  = "queue_full"
	reasonNotAdmin   = "not_admin"
)

// logSecurity writes the one line a log watcher acts on. It names the client's
// address and nothing about the account or the credential, so the log can
// leave the machine.
func (p Proxies) logSecurity(r *http.Request, event, reason string) {
	client := ""
	if addr := p.client(r); addr.IsValid() {
		client = addr.WithZone("").String()
	}
	slog.WarnContext(r.Context(), securityMessage, "event", event, "reason", reason, "client_ip", client)
}
