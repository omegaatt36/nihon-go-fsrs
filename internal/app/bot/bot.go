package telegrambot

import (
	"context"
	"log/slog"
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
}

type otpIssuer interface {
	Issue(int64) (string, error)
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

func (s *BotServer) Start(ctx context.Context) error {
	verbose := s.cfg.Verbose
	if verbose && s.cfg.OTP != nil {
		slog.Warn("telebot verbose logging disabled to protect login codes")
		verbose = false
	}
	settings := telebot.Settings{
		Token:   s.cfg.BotToken,
		Verbose: verbose,
		Poller:  &telebot.LongPoller{Timeout: 10 * time.Second},
	}

	// A stale webhook makes getUpdates return 409, so remove it before polling.
	bot, err := telebot.NewBot(settings)
	if err != nil {
		return err
	}
	s.bot = bot

	if err := bot.RemoveWebhook(); err != nil {
		slog.Warn("failed to remove stale webhook, long polling may fail", "error", err)
	} else {
		slog.Info("ensured no webhook is set (long polling mode)")
	}

	slog.Info("Telegram bot created", "id", bot.Me.ID, "username", bot.Me.Username)

	openButton := func() *telebot.ReplyMarkup {
		return &telebot.ReplyMarkup{
			InlineKeyboard: [][]telebot.InlineButton{{
				{Text: "開始練習 🎌", WebApp: &telebot.WebApp{URL: s.cfg.WebAppURL}},
			}},
		}
	}

	bot.Handle("/start", func(c telebot.Context) error {
		if c.Chat().Type != telebot.ChatPrivate {
			return nil
		}
		return c.Send("你好！這裡可以練習日語五十音、單字與文法，按下方按鈕開始吧。", openButton())
	})

	bot.Handle("/otp", func(c telebot.Context) error {
		if c.Chat().Type != telebot.ChatPrivate || c.Sender() == nil || s.cfg.OTP == nil || s.cfg.Allowlist == nil {
			return nil
		}
		userID := c.Sender().ID
		if !s.cfg.Allowlist.IsAuthorized(userID) {
			return c.Send("你沒有登入權限。")
		}
		if !s.otpCooldown.allow(userID, time.Now()) {
			return c.Send("請稍候幾秒再索取新的登入碼。")
		}
		code, err := s.cfg.OTP.Issue(userID)
		if err != nil {
			slog.Error("failed to issue login code", "error", err)
			return c.Send("無法產生登入碼，請再試一次。")
		}
		return sendLoginCode(c.Bot(), c.Chat(), s.cfg.OTP, code)
	})

	bot.Handle(telebot.OnText, func(c telebot.Context) error {
		if c.Chat().Type != telebot.ChatPrivate {
			return nil
		}
		return c.Send("按下方按鈕開始練習。", openButton())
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

func (s *BotServer) Stop(context.Context) error {
	if s.bot != nil {
		s.bot.Stop()
		slog.Info("Telegram bot stopped")
	}
	return nil
}

func (s *BotServer) Name() string { return "Telegram Bot" }

func (s *BotServer) Description() string {
	return "Provides the /start launch button that opens the gojuon Mini App"
}
