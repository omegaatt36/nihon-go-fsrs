package telegrambot

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestReminderAdminRunOnceReportsHonestDedupSkip(t *testing.T) {
	now := time.Date(2026, 8, 27, 12, 0, 0, 0, time.Local)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {domain.ItemKana: 5},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	dedup.days[1] = userLocalDay(now, "UTC")
	deps := testDeps([]int64{1}, counter, sender, dedup, now)
	admin := NewReminderAdmin(&deps)

	res, err := admin.AdminRunOnce(context.Background())
	if err != nil {
		t.Fatalf("AdminRunOnce: %v", err)
	}
	if len(sender.sent) != 0 || len(counter.calls) != 0 {
		t.Fatal("already-sent user was queried or sent again during manual trigger")
	}
	if res.SkippedDedup != 1 || res.Scanned != 1 || res.Sent != 0 {
		t.Fatalf("result = %+v, want scanned 1 / skipped_dedup 1 / sent 0", res)
	}
}

func TestReminderAdminRunOnceCountsAndRecordsLast(t *testing.T) {
	now := time.Date(2026, 8, 27, 12, 0, 0, 0, time.Local)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {domain.ItemKana: 3},
		2: {domain.ItemVocab: 2},
		3: {},
	}}
	sender := &senderStub{err: errors.New("telegram down")}
	dedup := newDedupFake()
	deps := testDeps([]int64{1, 2, 3}, counter, sender, dedup, now)
	admin := NewReminderAdmin(&deps)

	res, err := admin.AdminRunOnce(context.Background())
	if err != nil {
		t.Fatalf("AdminRunOnce: %v", err)
	}
	if res.Sent != 1 || res.Failed != 1 || res.SkippedSilent != 1 || res.Scanned != 3 {
		t.Fatalf("result = %+v, want sent 1 / failed 1 / silent 1 / scanned 3", res)
	}
	if _, ok := admin.LastCycle(); !ok {
		t.Fatal("LastCycle after manual run = missing, want recorded")
	}
}

func TestReminderAdminScheduledCyclesAreRecorded(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.Local)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {domain.ItemKana: 1},
	}}
	deps := testDeps([]int64{1}, counter, &senderStub{}, newDedupFake(), now)
	admin := NewReminderAdmin(&deps)

	if _, ok := admin.LastCycle(); ok {
		t.Fatal("LastCycle before any cycle = present, want absent")
	}
	if err := runOnce(context.Background(), deps, now); err != nil {
		t.Fatalf("runOnce: %v", err)
	}
	last, ok := admin.LastCycle()
	if !ok || last.Sent != 1 {
		t.Fatalf("LastCycle = (%+v, %v), want a recorded cycle with sent 1", last, ok)
	}
}

func TestReminderAdminUserStatusesShowDueAndDedup(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.Local)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {domain.ItemKana: 2, domain.ItemVocab: 1},
		2: {},
	}}
	dedup := newDedupFake()
	dedup.days[2] = userLocalDay(now, "UTC")
	deps := testDeps([]int64{1, 2}, counter, &senderStub{}, dedup, now)
	admin := NewReminderAdmin(&deps)

	statuses, err := admin.AdminUserStatuses(context.Background())
	if err != nil {
		t.Fatalf("AdminUserStatuses: %v", err)
	}
	if len(statuses) != 2 {
		t.Fatalf("statuses = %d rows, want 2", len(statuses))
	}
	first := statuses[0]
	if first.UserID != 1 || first.TotalDue != 3 ||
		first.DueCounts[domain.ItemKana] != 2 || first.DueCounts[domain.ItemVocab] != 1 {
		t.Fatalf("user 1 status = %+v, want total 3 with kana 2 vocab 1", first)
	}
	if !statuses[1].RemindedToday {
		t.Fatalf("user 2 RemindedToday = false, want true (marked today)")
	}
}

// TestReminderAdminRunOnceSkipsDisabledUser: a manual full cycle goes through runCycle's settings gate, so a disabled user is neither
// messaged nor counted as failed.
func TestReminderAdminRunOnceSkipsDisabledUser(t *testing.T) {
	now := time.Date(2026, 8, 27, 12, 0, 0, 0, time.Local)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {domain.ItemKana: 5},
		2: {domain.ItemVocab: 3},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	deps := testDeps([]int64{1, 2}, counter, sender, dedup, now)
	deps.Settings.(*settingsFake).byUser[2] = domain.ReminderSettings{Enabled: false}
	admin := NewReminderAdmin(&deps)

	res, err := admin.AdminRunOnce(context.Background())
	if err != nil {
		t.Fatalf("AdminRunOnce: %v", err)
	}
	if _, ok := sender.sent[2]; ok || len(counter.calls) > 1 {
		t.Fatalf("disabled user touched on manual trigger: sent=%v calls=%v", sender.sent, counter.calls)
	}
	if res.Sent != 1 || res.Failed != 0 || res.Scanned != 2 {
		t.Fatalf("result = %+v, want sent 1 / failed 0 / scanned 2", res)
	}
}

// TestReminderAdminSendUserDisabled: on the single-send path, an explicit
// admin trigger must not message an opted-out user.
func TestReminderAdminSendUserDisabled(t *testing.T) {
	now := time.Date(2026, 8, 27, 12, 0, 0, 0, time.Local)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {domain.ItemKana: 5},
	}}
	sender := &senderStub{}
	deps := testDeps([]int64{1}, counter, sender, newDedupFake(), now)
	deps.Settings.(*settingsFake).byUser[1] = domain.ReminderSettings{Enabled: false}
	admin := NewReminderAdmin(&deps)

	out, err := admin.AdminSendUser(context.Background(), 1)
	if err != nil {
		t.Fatalf("AdminSendUser: %v", err)
	}
	if out.Sent || out.Reason != webapp.SendReasonDisabled {
		t.Fatalf("outcome = %+v, want reason disabled and no send", out)
	}
	if len(sender.sent) != 0 || len(counter.calls) != 0 {
		t.Fatal("disabled user was queried or messaged by admin single send")
	}
}

// TestReminderAdminSendUserMarksLocalDayForLoop: a single admin send claims the user's LOCAL calendar day, so the scheduled loop — even
// once the user's own fire time arrives — does not re-send the same day.
func TestReminderAdminSendUserMarksLocalDayForLoop(t *testing.T) {
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {domain.ItemKana: 5},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	settings := newSettingsFake()
	settings.byUser[1] = enabledSettings(0, "Asia/Taipei") // 00:00 local at UTC+8
	deps := ReminderDeps{
		Users:    &listerStub{users: []int64{1}},
		Dues:     counter,
		Sender:   sender,
		Dedup:    dedup,
		Settings: settings,
		Now:      fixedClock(time.Time{}),
	}
	admin := NewReminderAdmin(&deps)

	// 21:00 UTC = 05:00 local on 2026-08-27, before the user's fire time —
	// the loop would not have sent yet, but an admin send may.
	adminAt := time.Date(2026, 8, 26, 21, 0, 0, 0, time.UTC)
	deps.Now = fixedClock(adminAt)
	out, err := admin.AdminSendUser(context.Background(), 1)
	if err != nil || !out.Sent {
		t.Fatalf("admin send outcome = (%+v, %v), want sent", out, err)
	}
	if !dedup.days[1].Equal(userLocalDay(adminAt, "Asia/Taipei")) {
		t.Fatalf("dedup day = %v, want the user's local day %v", dedup.days[1], userLocalDay(adminAt, "Asia/Taipei"))
	}

	// 21:30 UTC = 05:30 local, past the fire minute of the same local day:
	// the loop must see the admin send's mark and stay silent.
	loopAt := adminAt.Add(30 * time.Minute)
	deps.Now = fixedClock(loopAt)
	if err := runOnce(context.Background(), deps, loopAt); err != nil {
		t.Fatalf("loop runOnce after admin send: %v", err)
	}
	if len(sender.sent) != 1 {
		t.Fatalf("sends = %d, want only the admin send (loop re-sent same local day)", len(sender.sent))
	}
}

// TestReminderAdminUserStatusesReflectEnabled covers the settings-driven
// RemindedToday display: only enabled users report a dedup state, even if a
// stale mark exists for a disabled user.
func TestReminderAdminUserStatusesReflectEnabled(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.Local)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {domain.ItemKana: 1},
		2: {domain.ItemKana: 1},
	}}
	dedup := newDedupFake()
	dedup.days[1] = userLocalDay(now, "UTC")
	dedup.days[2] = userLocalDay(now, "UTC")
	deps := testDeps([]int64{1, 2}, counter, &senderStub{}, dedup, now)
	deps.Settings.(*settingsFake).byUser[2] = domain.ReminderSettings{Enabled: false}
	admin := NewReminderAdmin(&deps)

	statuses, err := admin.AdminUserStatuses(context.Background())
	if err != nil {
		t.Fatalf("AdminUserStatuses: %v", err)
	}
	if !statuses[0].RemindedToday {
		t.Fatalf("enabled user 1 RemindedToday = false, want true")
	}
	if statuses[1].RemindedToday {
		t.Fatalf("disabled user 2 RemindedToday = true, want false (settings-gated)")
	}
}

func TestReminderAdminListErrorPropagates(t *testing.T) {
	deps := ReminderDeps{
		Users:  &listerStub{err: errors.New("db down")},
		Dues:   &counterStub{},
		Sender: &senderStub{},
		Dedup:  newDedupFake(),
		Now:    fixedClock(time.Now()),
	}
	admin := NewReminderAdmin(&deps)

	if _, err := admin.AdminUserStatuses(context.Background()); err == nil {
		t.Fatal("want error when known users cannot be listed")
	}
}

// The single-user send honors the same dedup/silence rules as a cycle but
// never touches the cycle bookkeeping, and it delivers to exactly one user.
func TestReminderAdminSendUser(t *testing.T) {
	now := time.Date(2026, 8, 27, 12, 0, 0, 0, time.Local)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {domain.ItemKana: 4},
		2: {domain.ItemVocab: 2},
		3: {},
	}}
	dedup := newDedupFake()
	dedup.days[2] = userLocalDay(now, "UTC")
	sender := &senderStub{}
	deps := testDeps([]int64{1, 2, 3}, counter, sender, dedup, now)
	admin := NewReminderAdmin(&deps)

	out, err := admin.AdminSendUser(context.Background(), 1)
	if err != nil || !out.Sent || out.Reason != "" {
		t.Fatalf("user 1 outcome = (%+v, %v), want sent", out, err)
	}
	out, err = admin.AdminSendUser(context.Background(), 2)
	if err != nil || out.Sent || out.Reason != webapp.SendReasonAlreadySent {
		t.Fatalf("user 2 outcome = (%+v, %v), want already_sent skip", out, err)
	}
	out, err = admin.AdminSendUser(context.Background(), 3)
	if err != nil || out.Sent || out.Reason != webapp.SendReasonNothingDue {
		t.Fatalf("user 3 outcome = (%+v, %v), want nothing_due skip", out, err)
	}

	if _, ok := sender.sent[1]; !ok || len(sender.sent) != 1 {
		t.Fatalf("sent = %v, want only user 1", sender.sent)
	}
	if !dedup.marked[1] {
		t.Fatal("delivered single send did not claim the day in dedup")
	}
	if _, ok := admin.LastCycle(); ok {
		t.Fatal("single-user send must not record itself as a cycle")
	}
}
