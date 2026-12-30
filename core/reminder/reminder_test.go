package reminder

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func assertLogRecord(t *testing.T, buf *bytes.Buffer, msg string, want map[string]any) {
	t.Helper()
	found := false
	for line := range bytes.SplitSeq(buf.Bytes(), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatalf("log line is not JSON: %v: %q", err, line)
		}
		if rec["msg"] != msg {
			continue
		}
		found = true
		for k, v := range want {
			if got := rec[k]; got != v {
				t.Fatalf("%s %s = %v (%T), want %v (%T)", msg, k, got, got, v, v)
			}
		}
		break
	}
	if !found {
		t.Fatalf("no %q record in logs:\n%s", msg, buf.String())
	}
}

func TestRunOnceEmitsStructuredSummary(t *testing.T) {
	buf := captureLogs(t)
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 3},
		2: {"vocab": 2},
		3: {},
	}}
	sender := &senderStub{err: errors.New("telegram down")}
	dedup := newDedupFake()
	dedup.days[4] = userLocalDay(now, "UTC")
	deps := testDeps([]int64{1, 2, 3, 4}, counter, sender, dedup, now)

	if err := runOnce(context.Background(), deps, now); err != nil {
		t.Fatalf("runOnce: %v", err)
	}
	assertLogRecord(t, buf, "daily reminder summary", map[string]any{
		"scanned":        float64(4),
		"sent":           float64(1),
		"failed":         float64(1),
		"skipped_dedup":  float64(1),
		"skipped_silent": float64(1),
	})
}

func TestRunCycleMixedOutcomesCountsExact(t *testing.T) {
	buf := captureLogs(t)
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 3},
		2: {"vocab": 2},
		4: {"kana": 4},
		5: {"kana": 5},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	dedup.days[2] = userLocalDay(now, "UTC")
	settings := newSettingsFake()
	settings.byUser[1] = enabledSettings(0, "UTC")
	settings.byUser[2] = enabledSettings(0, "UTC")
	settings.errOn[6] = errors.New("db down")
	settings.byUser[4] = learner.ReminderSettings{Enabled: false, MinuteOfDay: 0, Timezone: "UTC"}
	settings.byUser[5] = enabledSettings(9*60+30, "UTC")
	deps := Deps{
		Users:    &listerStub{users: []int64{1, 2, 3, 4, 5, 6}},
		Dues:     counter,
		Writer:   writerStub{},
		Telegram: sender,
		Dedup:    dedup,
		Settings: settings,
		Now:      fixedClock(now),
	}

	res, completed, err := runCycle(context.Background(), deps, now)
	if err != nil || !completed {
		t.Fatalf("runCycle: completed=%v err=%v", completed, err)
	}
	want := CycleResult{
		At:              now,
		Scanned:         6,
		Sent:            1,
		SkippedDedup:    1,
		SkippedSilent:   0,
		SkippedOptedOut: 2,
		SkippedWaiting:  1,
		SkippedErrored:  1,
	}
	if res != want {
		t.Fatalf("result = %+v, want %+v", res, want)
	}
	assertLogRecord(t, buf, "daily reminder summary", map[string]any{
		"scanned":           float64(6),
		"sent":              float64(1),
		"failed":            float64(0),
		"skipped_dedup":     float64(1),
		"skipped_silent":    float64(0),
		"skipped_opted_out": float64(2),
		"skipped_waiting":   float64(1),
		"skipped_errored":   float64(1),
	})
}

func TestRunOnceCanceledContextLogsAbortRecord(t *testing.T) {
	buf := captureLogs(t)
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	deps := testDeps([]int64{1}, &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 1},
	}}, &senderStub{}, newDedupFake(), now)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runOnce(ctx, deps, now); err != nil {
		t.Fatalf("runOnce: %v", err)
	}
	assertLogRecord(t, buf, "daily reminder cycle aborted", map[string]any{
		"scanned": float64(1),
	})
}

type listerStub struct {
	users []int64
	err   error
}

func (s *listerStub) KnownUsers(context.Context) ([]int64, error) { return s.users, s.err }

type counterStub struct {
	counts map[int64]map[study.ItemKind]int
	err    error

	calls []int64
}

func (s *counterStub) DueCounts(_ context.Context, userID int64, _ time.Time) (map[study.ItemKind]int, error) {
	s.calls = append(s.calls, userID)
	if s.err != nil {
		return nil, s.err
	}
	return s.counts[userID], nil
}

type senderStub struct {
	err   error
	sent  map[int64]string
	order []int64
}

func fixedClock(at time.Time) func() time.Time {
	return func() time.Time { return at }
}

func stepClock(start time.Time, step time.Duration) func() time.Time {
	n := 0
	return func() time.Time {
		at := start.Add(time.Duration(n) * step)
		n++
		return at
	}
}

func (s *senderStub) SendReminder(_ context.Context, userID int64, text, _ string) error {
	if s.err != nil && userID == 2 {
		return s.err
	}
	if s.sent == nil {
		s.sent = map[int64]string{}
	}
	s.sent[userID] = text
	s.order = append(s.order, userID)
	return nil
}

type dedupFake struct {
	marked   map[int64]bool
	days     map[int64]time.Time
	readErr  bool
	markErrs map[int64]error
}

func newDedupFake() *dedupFake {
	return &dedupFake{marked: map[int64]bool{}, days: map[int64]time.Time{}, markErrs: map[int64]error{}}
}

func (f *dedupFake) MarkReminderSent(_ context.Context, userID int64, day time.Time) error {
	if err := f.markErrs[userID]; err != nil {
		return err
	}
	f.marked[userID] = true
	f.days[userID] = day
	return nil
}

func (f *dedupFake) ReminderSent(_ context.Context, userID int64, day time.Time) (bool, error) {
	if f.readErr {
		return false, errors.New("dedup down")
	}
	if recorded, ok := f.days[userID]; ok && recorded.Equal(day) {
		return true, nil
	}
	return false, nil
}

type settingsFake struct {
	byUser map[int64]learner.ReminderSettings
	errOn  map[int64]error
}

func newSettingsFake() *settingsFake {
	return &settingsFake{byUser: map[int64]learner.ReminderSettings{}, errOn: map[int64]error{}}
}

func (s *settingsFake) Get(_ context.Context, userID int64) (learner.ReminderSettings, error) {
	if err, ok := s.errOn[userID]; ok {
		return learner.ReminderSettings{}, err
	}
	if settings, ok := s.byUser[userID]; ok {
		return settings, nil
	}
	return learner.DefaultReminderSettings(), nil
}

func (s *settingsFake) Save(_ context.Context, userID int64, settings learner.ReminderSettings) error {
	s.byUser[userID] = settings
	return nil
}

func enabledSettings(minuteOfDay int, timezone string) learner.ReminderSettings {
	return learner.ReminderSettings{Enabled: true, MinuteOfDay: minuteOfDay, Timezone: timezone, Telegram: true}
}

type writerStub struct{}

func (writerStub) WriteReminder(_ context.Context, _ int64, due map[study.ItemKind]int, now time.Time) (Message, bool) {
	total := 0
	for _, n := range due {
		total += n
	}
	return Message{Text: fmt.Sprintf("%d due at %s", total, now.Format(time.DateTime)), Button: "Open", Due: total}, total > 0
}

func testDeps(users []int64, counter *counterStub, sender *senderStub, dedup *dedupFake, now time.Time) Deps {
	settings := newSettingsFake()
	for _, id := range users {
		settings.byUser[id] = enabledSettings(0, "UTC")
	}
	return Deps{
		Users:    &listerStub{users: users},
		Dues:     counter,
		Writer:   writerStub{},
		Telegram: sender,
		Dedup:    dedup,
		Settings: settings,
		Now:      fixedClock(now),
	}
}

func TestRunOnceSendsOnlyWhenDueAndMarksAfterSend(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 3},
		2: {},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	deps := testDeps([]int64{1, 2}, counter, sender, dedup, now)

	if err := runOnce(context.Background(), deps, now); err != nil {
		t.Fatalf("runOnce: %v", err)
	}
	if len(sender.sent) != 1 || sender.sent[1] == "" {
		t.Fatalf("sent = %v, want only user 1", sender.sent)
	}
	if !dedup.marked[1] || dedup.marked[2] {
		t.Fatalf("marked = %v, want only user 1 after send", dedup.marked)
	}
}

func TestRunOnceSkipsAlreadySent(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 5},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	deps := testDeps([]int64{1}, counter, sender, dedup, now)
	dedup.days[1] = userLocalDay(now, "UTC")

	if err := runOnce(context.Background(), deps, now); err != nil {
		t.Fatalf("runOnce: %v", err)
	}
	if len(sender.sent) != 0 || len(counter.calls) != 0 {
		t.Fatalf("already-sent user was queried/sent again: sent=%v calls=%v", sender.sent, counter.calls)
	}
}

func TestRunOnceTreatsDedupReadErrorAsAlreadySent(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 5},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	dedup.readErr = true
	deps := testDeps([]int64{1}, counter, sender, dedup, now)

	if err := runOnce(context.Background(), deps, now); err != nil {
		t.Fatalf("runOnce: %v", err)
	}
	if len(sender.sent) != 0 {
		t.Fatalf("send happened despite dedup read error")
	}
}

func TestRunOnceZeroDueStaysSilent(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 0, "vocab": 0},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	deps := testDeps([]int64{1}, counter, sender, dedup, now)

	if err := runOnce(context.Background(), deps, now); err != nil {
		t.Fatalf("runOnce: %v", err)
	}
	if len(sender.sent) != 0 {
		t.Fatalf("sent = %v, want silence for zero due counts", sender.sent)
	}
	if dedup.marked[1] {
		t.Fatal("marked sent for a user who received nothing")
	}
}

func TestRunOnceIsolatesPerUserFailures(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 1},
		2: {"vocab": 2},
		3: {"verb": 4},
	}, err: nil}
	sender := &senderStub{err: errors.New("telegram down")}
	dedup := newDedupFake()
	deps := testDeps([]int64{1, 2, 3}, counter, sender, dedup, now)

	if err := runOnce(context.Background(), deps, now); err != nil {
		t.Fatalf("runOnce: %v", err)
	}
	if _, ok := sender.sent[1]; !ok {
		t.Fatal("user 1 reminder missing though user 2 failed")
	}
	if _, ok := sender.sent[3]; !ok {
		t.Fatal("user 3 reminder missing though user 2 failed")
	}
	if _, ok := sender.sent[2]; ok {
		t.Fatal("user 2 should not have been recorded as sent")
	}
	if dedup.marked[2] {
		t.Fatal("user 2 marked despite failed send; retry must stay possible")
	}
}

type flakySenderStub struct {
	failed map[int64]bool
	sent   map[int64]string
}

func (s *flakySenderStub) SendReminder(_ context.Context, userID int64, text, _ string) error {
	if !s.failed[userID] {
		if s.failed == nil {
			s.failed = map[int64]bool{}
		}
		s.failed[userID] = true
		return errors.New("telegram down")
	}
	if s.sent == nil {
		s.sent = map[int64]string{}
	}
	s.sent[userID] = text
	return nil
}

func TestRunOnceFailedSendRetriesNextTick(t *testing.T) {
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 5},
	}}
	sender := &flakySenderStub{}
	dedup := newDedupFake()
	settings := newSettingsFake()
	settings.byUser[1] = enabledSettings(330, "Asia/Taipei")
	deps := Deps{
		Users:    &listerStub{users: []int64{1}},
		Dues:     counter,
		Writer:   writerStub{},
		Telegram: sender,
		Dedup:    dedup,
		Settings: settings,
		Now:      fixedClock(time.Time{}),
	}
	fireAt := time.Date(2026, 8, 26, 21, 30, 0, 0, time.UTC)

	deps.Now = fixedClock(fireAt)
	if err := runOnce(context.Background(), deps, fireAt); err != nil {
		t.Fatalf("first runOnce: %v", err)
	}
	if len(sender.sent) != 0 || dedup.marked[1] {
		t.Fatalf("failed tick sent=%v marked=%v, want no send and no mark", sender.sent, dedup.marked)
	}

	retryAt := fireAt.Add(time.Minute)
	deps.Now = fixedClock(retryAt)
	if err := runOnce(context.Background(), deps, retryAt); err != nil {
		t.Fatalf("retry runOnce: %v", err)
	}
	if len(sender.sent) != 1 || sender.sent[1] == "" {
		t.Fatalf("sent = %v, want exactly one send on the retry tick", sender.sent)
	}
	if !dedup.marked[1] || !dedup.days[1].Equal(userLocalDay(retryAt, "Asia/Taipei")) {
		t.Fatalf("dedup = %v / %v, want user 1 marked once on their local day", dedup.marked, dedup.days[1])
	}
}

func TestRunOnceCounterErrorIsolated(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 1},
	}, err: errors.New("db down")}
	sender := &senderStub{}
	dedup := newDedupFake()
	deps := testDeps([]int64{1}, counter, sender, dedup, now)

	if err := runOnce(context.Background(), deps, now); err != nil {
		t.Fatalf("runOnce must isolate per-user query errors: %v", err)
	}
	if len(sender.sent) != 0 || dedup.marked[1] {
		t.Fatal("no message or mark may happen on query failure")
	}
}

func TestRunOnceListErrorAbortsCycle(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	sender := &senderStub{}
	deps := Deps{
		Users:    &listerStub{err: errors.New("db down")},
		Dues:     &counterStub{},
		Writer:   writerStub{},
		Telegram: sender,
		Dedup:    newDedupFake(),
		Settings: newSettingsFake(),
		Now:      fixedClock(now),
	}
	if err := runOnce(context.Background(), deps, now); err == nil {
		t.Fatal("want cycle-level error when known users cannot be listed")
	}
	if len(sender.sent) != 0 {
		t.Fatal("nothing should be sent when the user list fails")
	}
}

func TestRunOnceNilSettingsIsAnError(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	deps := testDeps([]int64{1}, &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 1},
	}}, &senderStub{}, newDedupFake(), now)
	deps.Settings = nil

	if err := runOnce(context.Background(), deps, now); err == nil {
		t.Fatal("nil Settings is a programming error and must be reported, not treated as all-disabled silently")
	}
}

func TestRunOnceMarkErrorDoesNotBlockOthers(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 1},
		2: {"vocab": 2},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	dedup.markErrs[1] = errors.New("write failed")
	deps := testDeps([]int64{1, 2}, counter, sender, dedup, now)

	if err := runOnce(context.Background(), deps, now); err != nil {
		t.Fatalf("runOnce: %v", err)
	}
	if _, ok := sender.sent[2]; !ok {
		t.Fatal("user 2 skipped because user 1's mark write failed")
	}
}

func TestRunOnceCanceledContextStopsBetweenUsers(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 1},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	deps := testDeps([]int64{1}, counter, sender, dedup, now)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runOnce(ctx, deps, now); err != nil {
		t.Fatalf("runOnce with canceled context must not error: %v", err)
	}
	if len(counter.calls) != 0 || len(sender.sent) != 0 {
		t.Fatal("canceled context must stop before touching any user")
	}
}

func userLocalDay(now time.Time, timezone string) time.Time {
	_, day, err := userLocalFrame(now, timezone)
	if err != nil {
		panic(err)
	}
	return day
}

func TestScanOnceDefaultOffSendsNothing(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 5},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	deps := testDeps([]int64{1}, counter, sender, dedup, now)
	deps.Settings = newSettingsFake()

	if err := runOnce(context.Background(), deps, now); err != nil {
		t.Fatalf("runOnce: %v", err)
	}
	if len(sender.sent) != 0 || len(counter.calls) != 0 || dedup.marked[1] {
		t.Fatalf("disabled user was touched: sent=%v calls=%v marked=%v", sender.sent, counter.calls, dedup.marked)
	}
}

func TestScanOnceFiresAtLocalTimeNotBefore(t *testing.T) {
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 5},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	settings := newSettingsFake()
	settings.byUser[1] = enabledSettings(330, "Asia/Taipei")
	deps := Deps{
		Users:    &listerStub{users: []int64{1}},
		Dues:     counter,
		Writer:   writerStub{},
		Telegram: sender,
		Dedup:    dedup,
		Settings: settings,
		Now:      fixedClock(time.Time{}),
	}

	deps.Now = fixedClock(time.Date(2026, 8, 26, 20, 0, 0, 0, time.UTC))
	if err := runOnce(context.Background(), deps, deps.Now()); err != nil {
		t.Fatalf("runOnce before local time: %v", err)
	}
	if len(sender.sent) != 0 {
		t.Fatalf("sent before the user's local reminder time: %v", sender.sent)
	}

	fireAt := time.Date(2026, 8, 26, 21, 30, 0, 0, time.UTC)
	deps.Now = fixedClock(fireAt)
	if err := runOnce(context.Background(), deps, fireAt); err != nil {
		t.Fatalf("runOnce at local time: %v", err)
	}
	if len(sender.sent) != 1 || sender.sent[1] == "" {
		t.Fatalf("sent = %v, want exactly one send at the local fire time", sender.sent)
	}
	wantDay := time.Date(2026, 8, 27, 0, 0, 0, 0, time.UTC)
	if got := dedup.days[1]; !got.Equal(wantDay) {
		t.Fatalf("dedup day = %v, want the user's local calendar day %v", got, wantDay)
	}
}

func TestScanOnceSendsOncePerLocalDay(t *testing.T) {
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 5},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	settings := newSettingsFake()
	settings.byUser[1] = enabledSettings(330, "Asia/Taipei")
	deps := Deps{
		Users:    &listerStub{users: []int64{1}},
		Dues:     counter,
		Writer:   writerStub{},
		Telegram: sender,
		Dedup:    dedup,
		Settings: settings,
		Now:      stepClock(time.Date(2026, 8, 26, 21, 29, 30, 0, time.UTC), time.Minute),
	}

	for i := range 3 {
		if err := runOnce(context.Background(), deps, deps.Now()); err != nil {
			t.Fatalf("scan %d: %v", i+1, err)
		}
	}
	if len(sender.sent) != 1 || sender.sent[1] == "" {
		t.Fatalf("sent = %v, want exactly one send across the three scans", sender.sent)
	}
	if len(counter.calls) != 1 {
		t.Fatalf("due counts queried %d times, want 1 (dedup skips later scans before the query)", len(counter.calls))
	}
}

func TestScanOnceNegativeOffsetUsesLocalDay(t *testing.T) {
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 5},
	}}
	sender := &senderStub{}
	dedup := newDedupFake()
	settings := newSettingsFake()
	settings.byUser[1] = enabledSettings(300, "America/Bogota")
	deps := Deps{
		Users:    &listerStub{users: []int64{1}},
		Dues:     counter,
		Writer:   writerStub{},
		Telegram: sender,
		Dedup:    dedup,
		Settings: settings,
		Now:      fixedClock(time.Time{}),
	}

	deps.Now = fixedClock(time.Date(2026, 8, 27, 10, 0, 0, 0, time.UTC))
	if err := runOnce(context.Background(), deps, deps.Now()); err != nil {
		t.Fatalf("first scan: %v", err)
	}
	if len(sender.sent) != 1 {
		t.Fatalf("sent = %v, want one send", sender.sent)
	}

	deps.Now = fixedClock(time.Date(2026, 8, 28, 2, 0, 0, 0, time.UTC))
	if err := runOnce(context.Background(), deps, deps.Now()); err != nil {
		t.Fatalf("scan on next UTC day: %v", err)
	}
	if len(sender.sent) != 1 {
		t.Fatalf("sent = %v, want no duplicate while the local day has not changed", sender.sent)
	}

	deps.Now = fixedClock(time.Date(2026, 8, 28, 10, 0, 0, 0, time.UTC))
	if err := runOnce(context.Background(), deps, deps.Now()); err != nil {
		t.Fatalf("scan on next local day: %v", err)
	}
	if len(sender.order) != 2 {
		t.Fatalf("sends = %d, want a second send on the user's next local day", len(sender.order))
	}
	wantDay := time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC)
	if got := dedup.days[1]; !got.Equal(wantDay) {
		t.Fatalf("dedup day = %v, want the new local day %v", got, wantDay)
	}
}

func TestRunRemindersContextCancelExitsPromptly(t *testing.T) {
	deps := testDeps([]int64{1}, &counterStub{counts: map[int64]map[study.ItemKind]int{
		1: {"kana": 1},
	}}, &senderStub{}, newDedupFake(), time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, deps)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancellation")
	}
}

func TestUserLocalFrameFollowsDaylightSaving(t *testing.T) {
	tests := []struct {
		name     string
		now      time.Time
		wantHour int
		wantDay  string
	}{
		{"winter is UTC-5", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), 7, "2026-01-15"},
		{"summer is UTC-4", time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC), 8, "2026-07-15"},
		{"local day lags UTC after midnight UTC", time.Date(2026, 7, 15, 2, 0, 0, 0, time.UTC), 22, "2026-07-14"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			local, day, err := userLocalFrame(tt.now, "America/New_York")
			if err != nil {
				t.Fatal(err)
			}
			if local.Hour() != tt.wantHour || day.Format("2006-01-02") != tt.wantDay {
				t.Errorf("local hour=%d day=%s, want hour=%d day=%s", local.Hour(), day.Format("2006-01-02"), tt.wantHour, tt.wantDay)
			}
		})
	}
}

func TestRunCycleCountsUnusableTimezoneAsErrored(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	settings := newSettingsFake()
	settings.byUser[1] = enabledSettings(0, "Mars/Olympus")
	settings.byUser[2] = enabledSettings(0, "UTC")
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{1: {"kana": 1}, 2: {"kana": 1}}}
	sender := &senderStub{}
	deps := Deps{
		Users:    &listerStub{users: []int64{1, 2}},
		Dues:     counter,
		Writer:   writerStub{},
		Telegram: sender,
		Dedup:    newDedupFake(),
		Settings: settings,
		Now:      fixedClock(now),
	}

	res, completed, err := runCycle(context.Background(), deps, now)
	if err != nil || !completed {
		t.Fatalf("runCycle: completed=%v err=%v", completed, err)
	}
	if res.SkippedErrored != 1 || res.Sent != 1 {
		t.Errorf("result = %+v, want one errored and one sent", res)
	}
}

func TestRunOnceWritesInTheLearnersTimeZone(t *testing.T) {
	now := time.Date(2026, 8, 30, 23, 0, 0, 0, time.UTC)
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{1: {"kana": 2}}}
	sender := &senderStub{}
	deps := testDeps([]int64{1}, counter, sender, newDedupFake(), now)
	deps.Settings = &settingsFake{byUser: map[int64]learner.ReminderSettings{1: enabledSettings(8*60, "Asia/Tokyo")}}
	if err := runOnce(t.Context(), deps, now); err != nil {
		t.Fatal(err)
	}
	if got, want := sender.sent[1], "2 due at 2026-08-31 08:00:00"; got != want {
		t.Errorf("reminder = %q, want %q", got, want)
	}
}
