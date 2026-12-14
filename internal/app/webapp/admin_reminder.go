package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// AdminUserStatus is one learner's read-only row for the admin status page.
type AdminUserStatus struct {
	UserID        int64
	DueCounts     map[domain.ItemKind]int
	TotalDue      int
	RemindedToday bool
}

// AdminCycleResult summarizes one reminder cycle with the counters the
// scheduled path reports, so manual triggers cannot pretend different numbers.
type AdminCycleResult struct {
	At              time.Time
	Scanned         int
	Sent            int
	Failed          int
	SkippedDedup    int
	SkippedSilent   int
	SkippedOptedOut int
	// SkippedWaiting and SkippedErrored round out the partition of Scanned:
	// enabled users not yet at their local fire minute, and users whose
	// settings could not be read.
	SkippedWaiting int
	SkippedErrored int
}

// AdminReminderStatusSource provides read-only data for the admin status page
// It lives here because webapp cannot import the bot package.
type AdminReminderStatusSource interface {
	AdminUserStatuses(ctx context.Context) ([]AdminUserStatus, error)
	LastCycle() (AdminCycleResult, bool)
}

// AdminReminderTrigger runs reminder work with exactly the scheduled
// semantics, including dedup queries and per-user error isolation.
// AdminSendUser reminds one specific user instead of the whole base.
type AdminReminderTrigger interface {
	AdminRunOnce(ctx context.Context) (AdminCycleResult, error)
	AdminSendUser(ctx context.Context, userID int64) (AdminSendOutcome, error)
}

// SendReason explains why AdminSendOutcome.Sent is false.
const (
	SendReasonAlreadySent = "already_sent"
	SendReasonNothingDue  = "nothing_due"
	SendReasonFailed      = "failed"
	SendReasonDisabled    = "disabled"
)

// AdminSendOutcome is the per-user result the admin page renders after a
// single-user send.
type AdminSendOutcome struct {
	UserID   int64
	Sent     bool
	Reason   string // one of the SendReason constants, "" when Sent
	TotalDue int
}

type adminView struct {
	RemindersConfigured bool
	Users               []AdminUserStatus
	StatusError         string
	HasLast             bool
	Last                AdminCycleResult
	Triggered           *AdminCycleResult
	TriggerError        string
	// SendResult is the outcome of a single-user send, when the trigger was
	// scoped to one user rather than the whole base.
	SendResult *AdminSendOutcome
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
		outcome, err := h.adminTrigger.AdminSendUser(r.Context(), userID)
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
	result, err := h.adminTrigger.AdminRunOnce(r.Context())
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
		users, err := h.adminStatus.AdminUserStatuses(r.Context())
		if err != nil {
			slog.WarnContext(r.Context(), "failed to assemble admin status", "error", err)
			view.StatusError = localeText(r, "Could not load user statuses.", "無法載入使用者狀態。")
		}
		view.Users = users
		view.Last, view.HasLast = h.adminStatus.LastCycle()
	}
	view.RemindersConfigured = h.adminStatus != nil && h.adminTrigger != nil

	if err := h.render(w, r, "admin", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render admin", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
