package datapack

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestAuditAudio(t *testing.T) {
	t.Run("nil catalog and empty refs", func(t *testing.T) {
		got := AuditAudio(nil, "")
		if got.Referenced != 0 || got.DirMissing {
			t.Fatalf("AuditAudio(nil) = %+v", got)
		}
		cat := domain.DefaultCatalog()
		got = AuditAudio(cat, "")
		if got.Referenced != 0 || got.DirMissing {
			t.Fatalf("AuditAudio(DefaultCatalog) = %+v", got)
		}
	})

	t.Run("missing or empty audio dir", func(t *testing.T) {
		cat := domain.NewCatalog(
			[]domain.Word{{Kanji: "水", Kana: "みず", Audio: "mizu.mp3", Level: domain.LevelN5}},
			nil, nil,
			map[string]string{"あ": "a.mp3"},
			nil,
		)
		for _, dir := range []string{"", filepath.Join(t.TempDir(), "absent")} {
			got := AuditAudio(cat, dir)
			if !got.DirMissing || got.Referenced != 2 || got.WordRefs != 1 || got.KanaRefs != 1 || len(got.Missing) != 0 {
				t.Fatalf("AuditAudio(dir=%q) = %+v", dir, got)
			}
		}
	})

	t.Run("complete coverage flat and kana", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "word.mp3"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, "kana"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "kana", "a.mp3"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		cat := domain.NewCatalog(
			[]domain.Word{
				{Kanji: "水", Kana: "みず", Audio: "word.mp3", Level: domain.LevelN5},
				{Kanji: "火", Kana: "ひ", Audio: "word.mp3", Level: domain.LevelN5},
			},
			nil, nil,
			map[string]string{"あ": "a.mp3"},
			nil,
		)
		got := AuditAudio(cat, dir)
		if got.DirMissing || got.Referenced != 2 || got.Found != 2 || len(got.Missing) != 0 || len(got.Invalid) != 0 {
			t.Fatalf("complete coverage = %+v", got)
		}
	})

	t.Run("partial missing clips and invalid traversal paths", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "ok.mp3"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		cat := domain.NewCatalog(
			[]domain.Word{
				{Kanji: "一", Kana: "いち", Audio: "ok.mp3", Level: domain.LevelN5},
				{Kanji: "二", Kana: "に", Audio: "missing.mp3", Level: domain.LevelN5},
				{Kanji: "三", Kana: "さん", Audio: "/abs.mp3", Level: domain.LevelN5},
				{Kanji: "四", Kana: "よん", Audio: `win\path.mp3`, Level: domain.LevelN5},
			},
			nil, nil,
			map[string]string{
				"あ": "gone.mp3",
				"い": "../evil.mp3",
			},
			nil,
		)
		got := AuditAudio(cat, dir)
		if got.DirMissing || got.Referenced != 6 || got.Found != 1 {
			t.Fatalf("unexpected counts = %+v", got)
		}
		if !slices.Equal(got.Missing, []string{"kana/gone.mp3", "missing.mp3"}) {
			t.Errorf("Missing = %v", got.Missing)
		}
		if !slices.Equal(got.Invalid, []string{"../evil.mp3", "/abs.mp3", `win\path.mp3`}) {
			t.Errorf("Invalid = %v", got.Invalid)
		}
	})

	t.Run("strips query revision and checks manifest files", func(t *testing.T) {
		dir := t.TempDir()
		for _, rel := range []string{"words/ok.mp3", "kana/a.mp3", "examples/ex.mp3"} {
			full := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		cat := domain.NewCatalog(
			[]domain.Word{{Kanji: "花", Kana: "はな", Audio: "words/ok.mp3?v=1234abcd", ExampleAudio: "examples/ex.mp3?v=5678ef01", Level: domain.LevelN5}},
			nil, nil,
			map[string]string{"あ": "kana/a.mp3?v=9999aaaa"},
			nil,
		).WithAudioManifest(&domain.AudioManifest{
			Items: map[string]domain.AudioManifestItem{
				"word:花\tはな":      {File: "words/ok.mp3"},
				"example:missing": {File: "examples/missing.mp3"},
			},
		})
		got := AuditAudio(cat, dir)
		if got.Found != 3 || !slices.Equal(got.Missing, []string{"examples/missing.mp3"}) {
			t.Fatalf("AuditAudio with ?v= and manifest = %+v", got)
		}
	})
}

func TestLogAudioAudit(t *testing.T) {
	capture := func(audit AudioAudit) string {
		var buf bytes.Buffer
		prev := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
		defer slog.SetDefault(prev)
		LogAudioAudit(audit)
		return buf.String()
	}

	if out := capture(AudioAudit{}); out != "" {
		t.Errorf("expected no log for zero references, got %q", out)
	}
	if out := capture(AudioAudit{Referenced: 3, WordRefs: 2, KanaRefs: 1, DirMissing: true}); !strings.Contains(out, "level=WARN") || !strings.Contains(out, "audio directory is unavailable") {
		t.Errorf("unexpected dir-missing log: %q", out)
	}
	if out := capture(AudioAudit{Referenced: 4, Found: 1, Missing: []string{"m1", "m2", "m3", "m4", "m5", "m6"}, Invalid: []string{"bad"}}); !strings.Contains(out, "level=WARN") || !strings.Contains(out, "missing=6") || !strings.Contains(out, "invalid=1") {
		t.Errorf("unexpected partial log: %q", out)
	}
	if out := capture(AudioAudit{Referenced: 2, Found: 2, AudioDir: "/tmp/audio"}); !strings.Contains(out, "level=INFO") || !strings.Contains(out, "verified audio clips") {
		t.Errorf("unexpected verified log: %q", out)
	}
}
