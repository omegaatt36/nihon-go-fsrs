package telegrambot

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/telebot.v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
)

type sentMessage struct {
	to, text string
}

type fakeMessenger struct {
	mu      sync.Mutex
	sent    []sentMessage
	edits   chan string
	sendErr error
}

func newFakeMessenger() *fakeMessenger { return &fakeMessenger{edits: make(chan string, 4)} }

func (f *fakeMessenger) Send(to telebot.Recipient, what any, _ ...any) (*telebot.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return nil, f.sendErr
	}
	f.sent = append(f.sent, sentMessage{to.Recipient(), what.(string)})
	return &telebot.Message{ID: 77, Chat: &telebot.Chat{ID: 42}}, nil
}

func (f *fakeMessenger) Edit(msg telebot.Editable, what any, _ ...any) (*telebot.Message, error) {
	id, _ := msg.MessageSig()
	f.edits <- id + "|" + what.(string)
	return nil, nil
}

func TestSendLoginCodeMasksTheMessageOnceUsed(t *testing.T) {
	store := otp.New()
	code, err := store.Issue(t.Context(), 42)
	if err != nil {
		t.Fatal(err)
	}
	m := newFakeMessenger()
	if err := sendLoginCode(m, &telebot.Chat{ID: 42}, store, code, botTexts[language.LocaleEN]); err != nil {
		t.Fatalf("sendLoginCode: %v", err)
	}
	if len(m.sent) != 1 || !strings.Contains(m.sent[0].text, code) {
		t.Fatalf("sent = %+v, want one message carrying the code", m.sent)
	}

	select {
	case got := <-m.edits:
		t.Fatalf("message edited before the code was used: %q", got)
	case <-time.After(20 * time.Millisecond):
	}

	if _, ok, _ := store.Consume(t.Context(), code); !ok {
		t.Fatal("code rejected")
	}
	select {
	case got := <-m.edits:
		if !strings.HasPrefix(got, "77|") {
			t.Errorf("edited message = %q, want the one that was sent (id 77)", got)
		}
		if strings.Contains(got, code) {
			t.Errorf("edited text still contains the code: %q", got)
		}
		if !strings.HasSuffix(got, botTexts[language.LocaleEN].LoginUsed) {
			t.Errorf("edited text = %q, want %q", got, botTexts[language.LocaleEN].LoginUsed)
		}
	case <-time.After(time.Second):
		t.Fatal("message was not edited after the code was used")
	}
}

func TestSendLoginCodeSendFailureWatchesNothing(t *testing.T) {
	store := otp.New()
	code, _ := store.Issue(t.Context(), 42)
	m := newFakeMessenger()
	m.sendErr = errors.New("telegram down")
	if err := sendLoginCode(m, &telebot.Chat{ID: 42}, store, code, botTexts[language.LocaleEN]); err == nil {
		t.Fatal("send error swallowed")
	}
	if _, ok, _ := store.Consume(t.Context(), code); !ok {
		t.Fatal("code rejected")
	}
	select {
	case got := <-m.edits:
		t.Fatalf("edit attempted for a message that was never sent: %q", got)
	case <-time.After(50 * time.Millisecond):
	}
}
