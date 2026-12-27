package telegrambot

import (
	"fmt"
	"log/slog"

	"gopkg.in/telebot.v4"
)

type loginMessenger interface {
	Send(to telebot.Recipient, what any, opts ...any) (*telebot.Message, error)
	Edit(msg telebot.Editable, what any, opts ...any) (*telebot.Message, error)
}

type loginCodeWatcher interface {
	OnConsume(code string, fn func())
}

func sendLoginCode(m loginMessenger, to telebot.Recipient, watch loginCodeWatcher, code string, text botText) error {
	msg, err := m.Send(to, fmt.Sprintf(text.LoginCode, code))
	if err != nil {
		return err
	}
	watch.OnConsume(code, func() {
		if _, err := m.Edit(msg, text.LoginUsed); err != nil {
			// why: until the edit lands the message text still holds the login code; never log it
			slog.Warn("failed to mask used login code", "error", err)
		}
	})
	return nil
}
