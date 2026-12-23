package telegrambot

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStartupCancellationInterruptsTelegramRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()
	client := &http.Client{Transport: startupTransport{ctx: ctx}}
	resp, err := client.Get(server.URL)
	if resp != nil {
		resp.Body.Close()
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("startup request: %v", err)
	}
}

func TestSendReminderBeforeTelegramConnects(t *testing.T) {
	if err := NewServer(Config{}).SendReminder(t.Context(), 1, "hi", "Open"); err == nil {
		t.Error("a reminder was reported sent before the bot connected")
	}
}
