package reminder

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// channelSpy answers every reminder with err and counts them.
type channelSpy struct {
	err   error
	calls int
}

func (c *channelSpy) SendReminder(context.Context, int64, string, string) error {
	c.calls++
	return c.err
}

func TestReminderGoesOutOnEveryChannelTheLearnerHas(t *testing.T) {
	now := time.Date(2026, 8, 27, 12, 0, 0, 0, time.UTC)
	down, blocked := errors.New("service down"), fmt.Errorf("%w: blocked", ErrUnreachable)
	tests := []struct {
		name string
		// telegram and browser are each channel's answer.
		telegram, browser error
		telegramOff       bool
		want              CycleResult
		// wantMarked says the day is done, so later scans stay quiet.
		wantMarked bool
	}{
		{name: "both", want: CycleResult{Sent: 1}, wantMarked: true},
		{name: "no browser set up", browser: ErrNoDevice, want: CycleResult{Sent: 1}, wantMarked: true},
		{name: "Telegram turned off", telegramOff: true, want: CycleResult{Sent: 1}, wantMarked: true},
		{name: "one of them down", telegram: down, want: CycleResult{Sent: 1}, wantMarked: true},
		{name: "never used the bot, browser on", telegram: blocked, want: CycleResult{Sent: 1}, wantMarked: true},
		{name: "never used the bot, no browser", telegram: blocked, browser: ErrNoDevice, want: CycleResult{Failed: 1}, wantMarked: true},
		{name: "never used the bot, browser down", telegram: blocked, browser: down, want: CycleResult{Failed: 1}},
		{name: "down with no browser", telegram: down, browser: ErrNoDevice, want: CycleResult{Failed: 1}},
		{name: "nothing turned on", telegramOff: true, browser: ErrNoDevice, want: CycleResult{SkippedOptedOut: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counter := &counterStub{counts: map[int64]map[study.ItemKind]int{1: {domain.ItemKana: 3}}}
			dedup := newDedupFake()
			deps := testDeps([]int64{1}, counter, &senderStub{}, dedup, now)
			settings := newSettingsFake()
			chosen := enabledSettings(0, "UTC")
			chosen.Telegram = !tt.telegramOff
			if err := settings.Save(t.Context(), 1, chosen); err != nil {
				t.Fatal(err)
			}
			telegram, browser := &channelSpy{err: tt.telegram}, &channelSpy{err: tt.browser}
			deps.Settings, deps.Telegram, deps.Browser = settings, telegram, browser

			got, _, err := deps.RunOnce(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			tt.want.At, tt.want.Scanned = got.At, 1
			if got != tt.want {
				t.Errorf("cycle = %+v, want %+v", got, tt.want)
			}
			if tt.telegramOff && telegram.calls != 0 {
				t.Error("Telegram was used although the learner turned it off")
			}
			_, marked := dedup.days[1]
			if marked != tt.wantMarked {
				t.Errorf("day marked = %v, want %v", marked, tt.wantMarked)
			}
		})
	}
}
