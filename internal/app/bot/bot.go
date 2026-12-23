package telegrambot

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"gopkg.in/telebot.v4"
)

// Config configures the launch bot.
type Config struct {
	// BotToken is the Telegram bot token from BotFather.
	BotToken string
	// WebAppURL is the public HTTPS URL the inline button opens (the Mini App
	// served by cmd/web, exposed over TLS).
	WebAppURL string
	// Verbose toggles telebot's per-request logging.
	Verbose bool
	// RemindersEnabled gates whether the reminder subsystem runs at all;
	// per-user opt-in settings govern who actually receives messages.
	RemindersEnabled bool
	// Reminders holds the reminder loop's collaborators; when nil, no
	// reminder goroutine runs even if RemindersEnabled is set.
	Reminders *ReminderDeps
	OTP       otpIssuer
	Allowlist otpAllowlist
	// DefaultLocale answers users whose Telegram app language is neither English
	// nor Chinese, and reminders for learners who left the Mini App language on
	// automatic. Empty means English.
	DefaultLocale string
}

type otpIssuer interface {
	Issue(ctx context.Context, userID int64) (string, error)
	loginCodeWatcher
}

type otpAllowlist interface {
	IsAuthorized(int64) bool
}

// BotServer implements coordinator.Server around a telebot bot.
type BotServer struct {
	cfg         Config
	bot         *telebot.Bot
	otpCooldown otpCooldown
}

const (
	otpIssueInterval = 10 * time.Second
	maxOTPCooldowns  = 10000
)

type otpCooldown struct {
	mu         sync.Mutex
	last       map[int64]time.Time
	nextExpiry time.Time
}

func (c *otpCooldown) allow(userID int64, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if last, ok := c.last[userID]; ok && now.Sub(last) < otpIssueInterval {
		return false
	}
	if c.last == nil {
		c.last = make(map[int64]time.Time)
	}
	if len(c.last) >= maxOTPCooldowns {
		if now.Before(c.nextExpiry) {
			return false
		}
		c.nextExpiry = time.Time{}
		for id, last := range c.last {
			if now.Sub(last) >= otpIssueInterval {
				delete(c.last, id)
			} else if expiry := last.Add(otpIssueInterval); c.nextExpiry.IsZero() || expiry.Before(c.nextExpiry) {
				c.nextExpiry = expiry
			}
		}
		if len(c.last) >= maxOTPCooldowns {
			return false
		}
	}
	c.last[userID] = now
	if expiry := now.Add(otpIssueInterval); c.nextExpiry.IsZero() || expiry.Before(c.nextExpiry) {
		c.nextExpiry = expiry
	}
	return true
}

func NewServer(cfg Config) *BotServer {
	return &BotServer{cfg: cfg}
}

// Telebot does not accept a context for its synchronous setup calls.
type startupTransport struct {
	ctx context.Context
}

func (t startupTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return http.DefaultTransport.RoundTrip(r.WithContext(t.ctx))
}

func (s *BotServer) Start(ctx context.Context) error {
	verbose := s.cfg.Verbose
	if verbose && s.cfg.OTP != nil {
		slog.Warn("telebot verbose logging disabled to protect login codes")
		verbose = false
	}
	setup, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	client := &http.Client{Transport: startupTransport{ctx: setup}}
	settings := telebot.Settings{
		Client:  client,
		Token:   s.cfg.BotToken,
		Verbose: verbose,
		Poller:  &telebot.LongPoller{Timeout: 10 * time.Second},
	}

	// A stale webhook makes getUpdates return 409, so remove it before polling.
	bot, err := telebot.NewBot(settings)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err
	}

	if err := bot.RemoveWebhook(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.Warn("failed to remove stale webhook, long polling may fail", "error", err)
	} else {
		slog.Info("ensured no webhook is set (long polling mode)")
	}

	slog.Info("Telegram bot created", "id", bot.Me.ID, "username", bot.Me.Username)
	s.syncCommands(setup, bot)
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Restore Telebot's normal request timeout before polling starts.
	client.Transport = nil
	client.Timeout = time.Minute
	s.bot = bot

	bot.Handle("/start", func(c telebot.Context) error {
		if c.Chat().Type != telebot.ChatPrivate {
			return nil
		}
		text := senderText(c, s.cfg.DefaultLocale)
		return c.Send(text.Welcome, openButton(text, s.cfg.WebAppURL))
	})

	bot.Handle("/otp", func(c telebot.Context) error {
		if c.Chat().Type != telebot.ChatPrivate || c.Sender() == nil || s.cfg.OTP == nil || s.cfg.Allowlist == nil {
			return nil
		}
		text := senderText(c, s.cfg.DefaultLocale)
		userID := c.Sender().ID
		if !s.cfg.Allowlist.IsAuthorized(userID) {
			return c.Send(text.NotAllowed)
		}
		if !s.otpCooldown.allow(userID, time.Now()) {
			return c.Send(text.OTPCooldown)
		}
		code, err := s.cfg.OTP.Issue(ctx, userID)
		if err != nil {
			slog.Error("failed to issue login code", "error", err)
			return c.Send(text.OTPFailed)
		}
		return sendLoginCode(c.Bot(), c.Chat(), s.cfg.OTP, code, text)
	})

	bot.Handle(telebot.OnText, func(c telebot.Context) error {
		if c.Chat().Type != telebot.ChatPrivate {
			return nil
		}
		text := senderText(c, s.cfg.DefaultLocale)
		return c.Send(text.TapButton, openButton(text, s.cfg.WebAppURL))
	})

	if s.cfg.RemindersEnabled && s.cfg.Reminders != nil {
		// Wire the sender through the pointer, not a struct copy: the admin
		// trigger path shares this same *ReminderDeps, and a copy would leave
		// its Sender nil — a guaranteed panic on the first manual trigger.
		if s.cfg.Reminders.Sender == nil {
			s.cfg.Reminders.Sender = NewTelebotSender(bot, s.cfg.WebAppURL)
		}
		go RunReminders(ctx, *s.cfg.Reminders)
	}

	go bot.Start()

	<-ctx.Done()
	return nil
}

// syncCommands overwrites the command menu on every start, so a deploy that
// changes commands or their wording never leaves Telegram showing a stale list.
func (s *BotServer) syncCommands(ctx context.Context, bot *telebot.Bot) {
	for lang, commands := range commandSets(s.cfg.OTP != nil) {
		if ctx.Err() != nil {
			return
		}
		opts := []any{commands}
		if lang != "" {
			opts = append(opts, lang)
		}
		if err := bot.SetCommands(opts...); err != nil {
			slog.Warn("failed to update bot commands", "language", lang, "error", err)
		}
	}
}

func openButton(text botText, webAppURL string) *telebot.ReplyMarkup {
	return &telebot.ReplyMarkup{
		InlineKeyboard: [][]telebot.InlineButton{{
			{Text: text.OpenButton, WebApp: &telebot.WebApp{URL: webAppURL}},
		}},
	}
}

func (s *BotServer) Stop(context.Context) error {
	if s.bot != nil {
		s.bot.Stop()
		slog.Info("Telegram bot stopped")
	}
	return nil
}

func (s *BotServer) Name() string { return "Telegram Bot" }

func (s *BotServer) Description() string {
	return "Provides the /start launch button that opens the nihon-go-fsrs Mini App"
}
