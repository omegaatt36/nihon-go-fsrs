package telegrambot

import (
	"fmt"
	"log/slog"

	"gopkg.in/telebot.v4"
)

// loginMessenger is the slice of the Telegram API sendLoginCode needs.
type loginMessenger interface {
	Send(to telebot.Recipient, what any, opts ...any) (*telebot.Message, error)
	Edit(msg telebot.Editable, what any, opts ...any) (*telebot.Message, error)
}

// loginCodeWatcher reports when an issued code has been used; *otp.Store implements it.
type loginCodeWatcher interface {
	OnConsume(code string, fn func())
}

// sendLoginCode delivers code and rewrites that same message once the browser
// has used it, so the chat history never keeps a usable-looking secret.
func sendLoginCode(m loginMessenger, to telebot.Recipient, watch loginCodeWatcher, code string, text botText) error {
	msg, err := m.Send(to, fmt.Sprintf(text.LoginCode, code))
	if err != nil {
		return err
	}
	watch.OnConsume(code, func() {
		if _, err := m.Edit(msg, text.LoginUsed); err != nil {
			// Never log the message text: before the edit it still holds the code.
			slog.Warn("failed to mask used login code", "error", err)
		}
	})
	return nil
}
