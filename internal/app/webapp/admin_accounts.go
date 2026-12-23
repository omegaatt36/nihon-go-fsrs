package webapp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
)

// adminEventLimit is how many past decisions the admin page shows.
const adminEventLimit = 20

type adminRequestView struct {
	ID    int64
	Email string
	// EmailVerified is false when the provider does not vouch for Email.
	EmailVerified bool
	RequestedAt   time.Time
}

// adminAccountView spells account IDs as text, which JavaScript cannot round.
type adminAccountView struct {
	ID string
	// Labels are the email addresses of the linked outside sign-ins.
	Labels []string
	Admin  bool
	// Listed says the server's settings let the account in, rather than an
	// approved request.
	Listed     bool
	Suspended  bool
	AI         bool
	Audio      bool
	Devices    int
	LastUsedAt *time.Time `json:",omitempty"`
}

type adminEventView struct {
	At     time.Time
	Action domain.AccessAction
	UserID string
	Label  string
}

// handleAdminAccess answers a join request (action=approve or decline, with
// id) or changes an account (every other action, with user_id), then shows the
// admin page again.
func (h *Handler) handleAdminAccess(w http.ResponseWriter, r *http.Request) {
	adminID, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "invalid form")
		return
	}
	action := domain.AccessAction(r.PostForm.Get("action"))
	field := "user_id"
	if action == domain.AccessApprove || action == domain.AccessDecline {
		field = "id"
	}
	target, err := strconv.ParseInt(r.PostForm.Get(field), 10, 64)
	if err != nil {
		renderError(w, r, http.StatusBadRequest, "invalid form")
		return
	}
	change, known := h.accessChange(action)
	if !known {
		renderError(w, r, http.StatusBadRequest, "unknown action")
		return
	}
	view := adminView{}
	switch err := change(r.Context(), adminID, target); {
	case err == nil:
	case errors.Is(err, access.ErrNotFound):
		view.AccessError, view.status = localeText(r, "That request or account is no longer there.", "這筆申請或帳號已經不在了。"), http.StatusNotFound
	case errors.Is(err, access.ErrAdmin):
		view.AccessError, view.status = localeText(r, "The admin account can only be changed in the server's settings.", "管理員帳號只能在伺服器設定裡更改。"), http.StatusForbidden
	default:
		slog.ErrorContext(r.Context(), "failed to change account access", "action", action, "error", err)
		view.AccessError, view.status = localeText(r, "Could not save the change. Please try again.", "無法儲存變更，請再試一次。"), http.StatusInternalServerError
	}
	h.renderAdmin(w, r, view)
}

func (h *Handler) accessChange(action domain.AccessAction) (change func(ctx context.Context, adminID, target int64) error, known bool) {
	set := func(change func(ctx context.Context, adminID, userID int64, on bool) error, on bool) func(context.Context, int64, int64) error {
		return func(ctx context.Context, adminID, userID int64) error { return change(ctx, adminID, userID, on) }
	}
	switch action {
	case domain.AccessApprove:
		return h.access.Approve, true
	case domain.AccessDecline:
		return h.access.Decline, true
	case domain.AccessSuspend:
		return h.suspendAccount, true
	case domain.AccessRestore:
		return h.access.Restore, true
	case domain.AccessSignOut:
		return h.access.SignOut, true
	case domain.AccessAIOn, domain.AccessAIOff:
		return set(h.access.SetAI, action == domain.AccessAIOn), true
	case domain.AccessAudioOn, domain.AccessAudioOff:
		return set(h.access.SetAudio, action == domain.AccessAudioOn), true
	default:
		return nil, false
	}
}

// suspendAccount also voids the authorization codes an AI app has not traded
// for a token yet, which are only in memory.
func (h *Handler) suspendAccount(ctx context.Context, adminID, userID int64) error {
	if err := h.access.Suspend(ctx, adminID, userID); err != nil {
		return err
	}
	if h.oauth != nil {
		h.oauth.service.Forget(userID)
	}
	return nil
}

// loadAdminAccess fills in who may use the server and who asks to.
func (h *Handler) loadAdminAccess(ctx context.Context, view *adminView) error {
	view.RequestsOpen = h.access.RequestsOpen()
	pending, err := h.access.Pending(ctx)
	if err != nil {
		return err
	}
	for _, req := range pending {
		view.Requests = append(view.Requests, adminRequestView{ID: req.ID, Email: req.Email, EmailVerified: req.EmailVerified, RequestedAt: req.RequestedAt})
	}
	accounts, err := h.access.Accounts(ctx)
	if err != nil {
		return err
	}
	for _, a := range accounts {
		account := adminAccountView{
			ID: strconv.FormatInt(a.UserID, 10), Admin: a.Admin, Listed: a.Listed,
			Suspended: !a.SuspendedAt.IsZero(), AI: a.AI, Audio: a.Audio,
		}
		sessions, err := h.sessions.List(ctx, a.UserID)
		if err != nil {
			return err
		}
		if account.Devices = len(sessions); account.Devices > 0 {
			// Sessions come with the last used first.
			account.LastUsedAt = &sessions[0].LastUsedAt
		}
		if h.identities != nil {
			linked, err := h.identities.UserIdentities(ctx, a.UserID)
			if err != nil {
				return err
			}
			for _, id := range linked {
				account.Labels = append(account.Labels, id.Label)
			}
		}
		view.Accounts = append(view.Accounts, account)
	}
	events, err := h.access.Events(ctx, adminEventLimit)
	if err != nil {
		return err
	}
	for _, e := range events {
		event := adminEventView{At: e.At, Action: e.Action, Label: e.Label}
		if e.UserID != 0 {
			event.UserID = strconv.FormatInt(e.UserID, 10)
		}
		view.Events = append(view.Events, event)
	}
	return nil
}
