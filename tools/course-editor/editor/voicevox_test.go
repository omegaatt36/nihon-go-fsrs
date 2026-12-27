package editor

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTTSClientSynthesize(t *testing.T) {
	wantWAV := []byte("RIFFfakewav")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/audio_query":
			if r.Method != http.MethodPost || r.URL.Query().Get("speaker") != "10005" || r.URL.Query().Get("text") != "えき" {
				http.Error(w, "bad query", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"accent_phrases":[]}`))
		case "/synthesis":
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "bad synthesis", http.StatusBadRequest)
				return
			}
			body, _ := io.ReadAll(r.Body)
			if string(body) != `{"accent_phrases":[]}` {
				http.Error(w, "unexpected body", http.StatusBadRequest)
				return
			}
			_, _ = w.Write(wantWAV)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &TTSClient{Endpoint: srv.URL, Speaker: DefaultVoicevoxSpeaker}
	got, err := client.Synthesize(context.Background(), " えき ")
	if err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if !bytes.Equal(got, wantWAV) {
		t.Fatalf("got %q, want %q", got, wantWAV)
	}
	if _, err := client.Synthesize(context.Background(), "   "); err == nil {
		t.Error("expected error for empty text")
	}

	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "engine busy", http.StatusServiceUnavailable)
	}))
	defer errSrv.Close()
	if _, err := (&TTSClient{Endpoint: errSrv.URL}).Synthesize(context.Background(), "えき"); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("expected HTTP 503 error, got %v", err)
	}
}
