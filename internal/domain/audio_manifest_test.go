package domain_test

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestDeterministicAudioKeysAndPaths(t *testing.T) {
	tests := []struct {
		name     string
		gotID    string
		wantID   string
		gotFile  string
		wantFile string
	}{
		{
			name:     "kana ha",
			gotID:    domain.AudioKanaID("は"),
			wantID:   "kana:は",
			gotFile:  domain.AudioKanaFile("は"),
			wantFile: "kana/29b65c329ad721e9.mp3",
		},
		{
			name:     "word with pitch 1",
			gotID:    domain.AudioWordID("箸", "はし", []int{1}),
			wantID:   "word:箸\tはし@p1",
			gotFile:  domain.AudioWordFile(domain.AudioWordID("箸", "はし", []int{1})),
			wantFile: "words/ebd75f300da6161e.mp3",
		},
		{
			name:     "word with pitch 2",
			gotID:    domain.AudioWordID("橋", "はし", []int{2}),
			wantID:   "word:橋\tはし@p2",
			gotFile:  domain.AudioWordFile(domain.AudioWordID("橋", "はし", []int{2})),
			wantFile: "words/beb1dee8fc231a5a.mp3",
		},
		{
			name:     "example plain text",
			gotID:    domain.AudioExampleID("図書館へ行きます。"),
			wantID:   "example:af0761bf61494788",
			gotFile:  domain.AudioExampleFile("図書館へ行きます。"),
			wantFile: "examples/e56cd4d9a204c50a.mp3",
		},
		{
			name:     "reading sentence",
			gotID:    domain.AudioReadingID("n5", "l01", "r1", 0),
			wantID:   "reading:n5:l01:r1:0",
			gotFile:  domain.AudioReadingFile("n5", "l01", "r1", 0),
			wantFile: "reading/n5_l01_r1_000.mp3",
		},
		{
			name:     "counter item",
			gotID:    domain.AudioCounterID("一本"),
			wantID:   "counter:一本",
			gotFile:  domain.AudioCounterFile("一本"),
			wantFile: "counters/2aaec689396ca436.mp3",
		},
		{
			name:     "grammar example",
			gotID:    domain.AudioGrammarID("open-n5-desu", 0),
			wantID:   "grammar:open-n5-desu:ex0",
			gotFile:  domain.AudioGrammarFile(domain.AudioGrammarID("open-n5-desu", 0)),
			wantFile: "grammar/cbae166bdd5dd6b0.mp3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.gotID != tt.wantID {
				t.Errorf("id = %q, want %q", tt.gotID, tt.wantID)
			}
			if tt.gotFile != tt.wantFile {
				t.Errorf("file = %q, want %q", tt.gotFile, tt.wantFile)
			}
		})
	}
}

func TestAudioManifestLookupsAndCatalogCourseEntryAudio(t *testing.T) {
	hashHello := domain.SHA256Hex("初めまして。")
	hashLib := domain.SHA256Hex("図書館へ行きます。")
	hashBook := domain.SHA256Hex("これは本です。")

	raw := []byte(`{
  "schema_version": "1.0.0",
  "pack_id": "test-pack",
  "pack_version": "0.1.0",
  "created_at": "2026-12-16T00:00:00Z",
  "nihon_go_fsrs_compat": ">=0.2.0",
  "profile": {"format":"mp3","codec":"libmp3lame","sample_rate_hz":24000,"channels":1,"bitrate_kbps":48,"target_lufs":-16,"true_peak_max_dbtp":-1,"lead_silence_ms":50,"trail_silence_ms":100},
  "attributions": [{"id":"synth","component":"voice_model","name":"Synth","license":"MIT","license_url":"https://example.com/lic","source_url":"https://example.com/src","credit_text":"Synth","redistributable":true,"commercial_ok":true,"ai_disclosure_required":true,"ml_training_prohibited":false}],
  "items": {
    "kana:は": {"kind":"kana","text":"は","reading":"は","file":"kana/29b65c329ad721e9.mp3","rev":"1111aaaa","sha256":"` + domain.SHA256Hex("k") + `","bytes":512,"duration_ms":500,"lufs":-16,"true_peak_dbtp":-1.5,"text_sha256":"` + domain.SHA256Hex("は") + `","attribution_ids":["synth"],"voice_id":"v1","review_status":"auto_qc"},
    "word:花\tはな@p2": {"kind":"word","text":"花","reading":"はな","pitch":[2],"file":"words/aaaabbbbccccdddd.mp3","rev":"2222bbbb","sha256":"` + domain.SHA256Hex("w1") + `","bytes":512,"duration_ms":600,"lufs":-16,"true_peak_dbtp":-1.5,"text_sha256":"` + domain.SHA256Hex("花") + `","attribution_ids":["synth"],"voice_id":"v1","review_status":"human_verified"},
    "word:花\tはな@p2:demo": {"kind":"word","text":"花が","reading":"はなが","pitch":[2],"pitch_variant":"2:ga","file":"words/eeeeffff00001111.mp3","rev":"3333cccc","sha256":"` + domain.SHA256Hex("w1d") + `","bytes":512,"duration_ms":700,"lufs":-16,"true_peak_dbtp":-1.5,"text_sha256":"` + domain.SHA256Hex("花が") + `","attribution_ids":["synth"],"voice_id":"v1","review_status":"human_verified"},
    "word:教えます\tおしえます": {"kind":"word","text":"教えます","reading":"おしえます","file":"words/1234567890abcdef.mp3","rev":"4444dddd","sha256":"` + domain.SHA256Hex("w2") + `","bytes":512,"duration_ms":800,"lufs":-16,"true_peak_dbtp":-1.5,"text_sha256":"` + domain.SHA256Hex("教えます") + `","attribution_ids":["synth"],"voice_id":"v1","review_status":"auto_qc"},
    "word:独自語\tどくじご": {"kind":"word","text":"独自語","reading":"どくじご","file":"words/fedcba0987654321.mp3","rev":"5555eeee","sha256":"` + domain.SHA256Hex("w3") + `","bytes":512,"duration_ms":750,"lufs":-16,"true_peak_dbtp":-1.5,"text_sha256":"` + domain.SHA256Hex("独自語") + `","attribution_ids":["synth"],"voice_id":"v1","review_status":"auto_qc"},
    "example:af0761bf61494788": {"kind":"example","text":"図書館へ行きます。","reading":"としょかんへいきます。","file":"examples/e56cd4d9a204c50a.mp3","rev":"6666ffff","sha256":"` + domain.SHA256Hex("e1") + `","bytes":512,"duration_ms":1200,"lufs":-16,"true_peak_dbtp":-1.5,"text_sha256":"` + hashLib + `","attribution_ids":["synth"],"voice_id":"v1","review_status":"auto_qc"},
    "reading:n5:n5-01:rev1:0": {"kind":"reading","text":"初めまして。","reading":"はじめまして。","file":"reading/n5_n5-01_rev1_000.mp3","rev":"77770000","sha256":"` + domain.SHA256Hex("r1") + `","bytes":512,"duration_ms":900,"lufs":-16,"true_peak_dbtp":-1.5,"text_sha256":"` + hashHello + `","attribution_ids":["synth"],"voice_id":"v1","review_status":"auto_qc"},
    "counter:一本": {"kind":"counter","text":"一本","reading":"いっぽん","file":"counters/2aaec689396ca436.mp3","rev":"88881111","sha256":"` + domain.SHA256Hex("c1") + `","bytes":512,"duration_ms":650,"lufs":-16,"true_peak_dbtp":-1.5,"text_sha256":"` + domain.SHA256Hex("一本") + `","attribution_ids":["synth"],"voice_id":"v1","review_status":"auto_qc"},
    "grammar:open-n5-desu:ex0": {"kind":"grammar","text":"これは本です。","reading":"これはほんです。","file":"grammar/cbae166bdd5dd6b0.mp3","rev":"99992222","sha256":"` + domain.SHA256Hex("g1") + `","bytes":512,"duration_ms":1100,"lufs":-16,"true_peak_dbtp":-1.5,"text_sha256":"` + hashBook + `","attribution_ids":["synth"],"voice_id":"v1","review_status":"auto_qc"}
  },
  "checksums": {"algorithm":"sha256","file":"SHA256SUMS","total_clips":9,"total_bytes":4608}
}`)

	m, err := domain.ParseAudioManifest(raw)
	if err != nil {
		t.Fatalf("ParseAudioManifest: %v", err)
	}

	if got, ok := m.LookupKana("は"); !ok || got != "kana/29b65c329ad721e9.mp3?v=1111aaaa" {
		t.Errorf("LookupKana = (%q, %v)", got, ok)
	}
	if got, ok := m.LookupWord("花", "はな", nil); !ok || got != "words/aaaabbbbccccdddd.mp3?v=2222bbbb" {
		t.Errorf("LookupWord(pitchless) = (%q, %v)", got, ok)
	}
	if ref, text, ok := m.LookupWordDemo("花", "はな", nil); !ok || ref != "words/eeeeffff00001111.mp3?v=3333cccc" || text != "花が" {
		t.Errorf("LookupWordDemo = (%q, %q, %v)", ref, text, ok)
	}
	if got, ok := m.LookupExample("図書館[としょかん]へ 行[い]きます。"); !ok || got != "examples/e56cd4d9a204c50a.mp3?v=6666ffff" {
		t.Errorf("LookupExample(ruby) = (%q, %v)", got, ok)
	}
	if got, ok := m.LookupReading("n5", "n5-01", "rev1", 0, "初めまして。"); !ok || got != "reading/n5_n5-01_rev1_000.mp3?v=77770000" {
		t.Errorf("LookupReading(match) = (%q, %v)", got, ok)
	}
	if got, ok := m.LookupReading("n5", "n5-01", "rev1", 0, "文章が変わりました。"); ok || got != "" {
		t.Errorf("LookupReading(stale) = (%q, %v), want false", got, ok)
	}
	if got, ok := m.LookupCounter("一本"); !ok || got != "counters/2aaec689396ca436.mp3?v=88881111" {
		t.Errorf("LookupCounter = (%q, %v)", got, ok)
	}
	if got, ok := m.LookupGrammar("open-n5-desu", "これは本です。"); !ok || got != "grammar/cbae166bdd5dd6b0.mp3?v=99992222" {
		t.Errorf("LookupGrammar(direct) = (%q, %v)", got, ok)
	}
	if got, ok := m.LookupGrammar("course-grammar-01", "図書館へ行きます。"); !ok || got != "examples/e56cd4d9a204c50a.mp3?v=6666ffff" {
		t.Errorf("LookupGrammar(example fallback) = (%q, %v)", got, ok)
	}

	cat := domain.NewCatalog([]domain.Word{
		{Kanji: "教える", Kana: "おしえる", Audio: "dict-oshieru.mp3", Level: domain.LevelN5},
		{Kanji: "綺麗", Kana: "きれい", Audio: "dict-kirei.mp3", Level: domain.LevelN5},
		{Kanji: "花", Kana: "はな", Audio: "words/aaaabbbbccccdddd.mp3?v=2222bbbb", PitchDemoAudio: "words/eeeeffff00001111.mp3?v=3333cccc", PitchDemoText: "花が", Pitch: []int{2}, Level: domain.LevelN5},
	}, nil, nil, nil, nil).WithAudioManifest(m)

	t.Run("masu form does not borrow dictionary audio", func(t *testing.T) {
		a, _, _ := cat.CourseEntryAudio(course.Entry{Word: "教えます", Reading: "おしえます", ItemKey: "教える\tおしえる"})
		if a != "words/1234567890abcdef.mp3?v=4444dddd" {
			t.Errorf("got %q, want masu-form clip", a)
		}
		b, _, _ := cat.CourseEntryAudio(course.Entry{Word: "書きます", Reading: "かきます", ItemKey: "教える\tおしえる"})
		if b != "" {
			t.Errorf("different reading borrowed catalog clip %q, want empty", b)
		}
	})

	t.Run("matched same spoken reading inherits catalog and pitch demo", func(t *testing.T) {
		a, demoA, demoT := cat.CourseEntryAudio(course.Entry{Word: "花", Reading: "はな", ItemKey: "花\tはな"})
		if a != "words/aaaabbbbccccdddd.mp3?v=2222bbbb" || demoA != "words/eeeeffff00001111.mp3?v=3333cccc" || demoT != "花が" {
			t.Errorf("got (%q, %q, %q)", a, demoA, demoT)
		}
		k, _, _ := cat.CourseEntryAudio(course.Entry{Word: "きれい（な）", Reading: "きれい（な）", ItemKey: "綺麗\tきれい"})
		if k != "dict-kirei.mp3" {
			t.Errorf("annotated matched word got %q, want dict-kirei.mp3", k)
		}
	})

	t.Run("unmatched course-unique entry gets manifest clip", func(t *testing.T) {
		u, _, _ := cat.CourseEntryAudio(course.Entry{Word: "独自語", Reading: "どくじご"})
		if u != "words/fedcba0987654321.mp3?v=5555eeee" {
			t.Errorf("unmatched entry got %q", u)
		}
	})
}
