package editor

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestTTSClientSynthesize(t *testing.T) {
	wantWAV := []byte("RIFFfakewav")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/audio_query":
			if r.Method != http.MethodPost || r.URL.Query().Get("speaker") != "0" || r.URL.Query().Get("text") != "えき" {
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

	client := &TTSClient{Endpoint: srv.URL, Speaker: 0}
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

func TestStopEndsTheLatestPreview(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("needs sleep")
	}
	original := audioPlayers
	t.Cleanup(func() { audioPlayers = original })
	started := make(chan struct{}, 2)
	audioPlayers = []playerCandidate{{bin: sleep, args: func(string) []string {
		started <- struct{}{}
		return []string{"30"}
	}}}

	var p AudioPlayer
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- p.PlayWAV(context.Background(), nil) }()
	<-started
	go func() { second <- p.PlayWAV(context.Background(), nil) }()
	<-started
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	p.Stop()
	select {
	case err := <-second:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Stop left the second preview playing")
	}
}
