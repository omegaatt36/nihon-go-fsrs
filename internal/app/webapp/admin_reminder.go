package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reminder"
)

// AdminReminderStatusSource provides read-only data for the admin status page.
type AdminReminderStatusSource interface {
	UserStatuses(ctx context.Context) ([]reminder.UserStatus, error)
	LastCycle() (reminder.CycleResult, bool)
}

// AdminReminderTrigger runs reminder work with exactly the scheduled
// semantics, including dedup queries and per-user error isolation.
// SendUser reminds one specific user instead of the whole base.
type AdminReminderTrigger interface {
	RunOnce(ctx context.Context) (reminder.CycleResult, error)
	SendUser(ctx context.Context, userID int64) (reminder.SendOutcome, error)
}

type adminView struct {
	RemindersConfigured bool
	Users               []reminder.UserStatus
	StatusError         string
	HasLast             bool
	Last                reminder.CycleResult
	Triggered           *reminder.CycleResult `json:",omitempty"`
	TriggerError        string
	// SendResult is the outcome of a single-user send, when the trigger was
	// scoped to one user rather than the whole base.
	SendResult *reminder.SendOutcome `json:",omitempty"`
	// RequestsOpen says strangers may ask to join.
	RequestsOpen bool
	Requests     []adminRequestView
	Accounts     []adminAccountView
	Events       []adminEventView
	AccessError  string
	status       int
}

func (h *Handler) handleAdmin(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	h.renderAdmin(w, r, adminView{})
}

func (h *Handler) handleAdminTrigger(w http.ResponseWriter, r *http.Request) {
	adminID, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}
	view := adminView{}
	if h.adminTrigger == nil {
		renderError(w, r, http.StatusServiceUnavailable, "reminder feature is not enabled")
		return
	}
	// A user_id query param scopes the trigger to one learner; without it the
	// whole base gets the standard cycle.
	if raw := r.URL.Query().Get("user_id"); raw != "" {
		userID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || userID <= 0 {
			renderError(w, r, http.StatusBadRequest, "invalid user_id")
			return
		}
		outcome, err := h.adminTrigger.SendUser(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "admin single reminder failed",
				"admin_id", adminID,
				"user_id", userID,
				"error", err,
			)
			view.TriggerError = localeText(r, "Failed to send reminder. Please try again.", "提醒傳送失敗，請再試一次。")
		} else {
			slog.Info("admin triggered single reminder",
				"admin_id", adminID,
				"user_id", userID,
				"sent", outcome.Sent,
				"reason", outcome.Reason,
			)
			view.SendResult = &outcome
		}
		h.renderAdmin(w, r, view)
		return
	}
	result, err := h.adminTrigger.RunOnce(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "admin reminder trigger failed",
			"admin_id", adminID,
			"error", err,
		)
		view.TriggerError = localeText(r, "Failed to run reminders. Please try again.", "提醒執行失敗，請再試一次。")
	} else {
		slog.Info("admin triggered immediate reminder cycle",
			"admin_id", adminID,
			"triggered_at", result.At.Format(time.RFC3339),
			"scanned", result.Scanned,
			"sent", result.Sent,
			"failed", result.Failed,
			"skipped_dedup", result.SkippedDedup,
			"skipped_silent", result.SkippedSilent,
			"skipped_opted_out", result.SkippedOptedOut,
			"skipped_waiting", result.SkippedWaiting,
			"skipped_errored", result.SkippedErrored,
		)
		view.Triggered = &result
	}
	h.renderAdmin(w, r, view)
}

func (h *Handler) renderAdmin(w http.ResponseWriter, r *http.Request, view adminView) {
	if h.adminStatus != nil {
		users, err := h.adminStatus.UserStatuses(r.Context())
		if err != nil {
			slog.WarnContext(r.Context(), "failed to assemble admin status", "error", err)
			view.StatusError = localeText(r, "Could not load user statuses.", "無法載入使用者狀態。")
		}
		view.Users = users
		view.Last, view.HasLast = h.adminStatus.LastCycle()
	}
	if err := h.loadAdminAccess(r.Context(), &view); err != nil {
		slog.ErrorContext(r.Context(), "failed to load accounts", "error", err)
		view.AccessError, view.status = localeText(r, "Could not load the accounts.", "無法載入帳號。"), http.StatusInternalServerError
	}
	view.RemindersConfigured = h.adminStatus != nil && h.adminTrigger != nil

	if err := h.render(w, r, "admin", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render admin", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
