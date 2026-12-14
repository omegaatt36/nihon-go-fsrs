package telegrambot

import (
	"fmt"
	"log/slog"

	"gopkg.in/telebot.v4"
)

const (
	loginCodeText = "瀏覽器登入碼（5 分鐘內有效，僅能使用一次）：\n\n%s\n\n請勿與他人分享此代碼。"
	// loginUsedText replaces the code, so the chat history never keeps a usable-looking secret.
	loginUsedText = "✅ 已在瀏覽器登入，此登入碼已失效。"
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
// has used it.
func sendLoginCode(m loginMessenger, to telebot.Recipient, watch loginCodeWatcher, code string) error {
	msg, err := m.Send(to, fmt.Sprintf(loginCodeText, code))
	if err != nil {
		return err
	}
	watch.OnConsume(code, func() {
		if _, err := m.Edit(msg, loginUsedText); err != nil {
			// Never log the message text: before the edit it still holds the code.
			slog.Warn("failed to mask used login code", "error", err)
		}
	})
	return nil
}
