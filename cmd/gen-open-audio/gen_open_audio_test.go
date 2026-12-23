package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
)

func requireFFmpeg(t *testing.T) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			if os.Getenv("CI") != "" {
				t.Fatalf("%s not installed in CI: %v", bin, err)
			}
			t.Skipf("%s not installed: %v", bin, err)
		}
	}
}

type mockNemo struct {
	server *httptest.Server

	mu             sync.Mutex
	version        string
	speakers       []nemoSpeaker
	failItemOnce   map[string]int
	failItemAlways map[string]int
	audioQueries   []string
	accentPhrases  []string
	moraDataCalls  []int
	synthCalls     []map[string]any
	synthCount     int
	wavCache       map[int][]byte
	wavDir         string
}

func newMockNemo(t *testing.T) *mockNemo {
	t.Helper()
	m := &mockNemo{
		version: "0.26.0",
		speakers: []nemoSpeaker{
			{
				Name: "女声1",
				Styles: []struct {
					ID   int    `json:"id"`
					Name string `json:"name"`
				}{
					{ID: 10005, Name: "ノーマル"},
				},
			},
		},
		failItemOnce:   make(map[string]int),
		failItemAlways: make(map[string]int),
		wavCache:       make(map[int][]byte),
		wavDir:         t.TempDir(),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /version", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		ver := m.version
		m.mu.Unlock()
		_ = json.NewEncoder(w).Encode(ver)
	})

	mux.HandleFunc("GET /speakers", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		sp := m.speakers
		m.mu.Unlock()
		_ = json.NewEncoder(w).Encode(sp)
	})

	mux.HandleFunc("POST /audio_query", func(w http.ResponseWriter, r *http.Request) {
		text := r.URL.Query().Get("text")
		m.mu.Lock()
		m.audioQueries = append(m.audioQueries, text)
		if rem := m.failItemOnce[text]; rem > 0 {
			m.failItemOnce[text] = rem - 1
			m.mu.Unlock()
			http.Error(w, "transient error", http.StatusInternalServerError)
			return
		}
		if code := m.failItemAlways[text]; code != 0 {
			m.mu.Unlock()
			http.Error(w, "forced failure", code)
			return
		}
		m.mu.Unlock()

		moras := buildMockMoras(text)
		resp := map[string]any{
			"accent_phrases": []map[string]any{
				{
					"moras":            moras,
					"accent":           1,
					"pause_mora":       nil,
					"is_interrogative": false,
				},
			},
			"speedScale":         1.0,
			"pitchScale":         0.0,
			"intonationScale":    1.0,
			"volumeScale":        1.0,
			"prePhonemeLength":   0.1,
			"postPhonemeLength":  0.1,
			"outputSamplingRate": 24000,
			"outputStereo":       false,
			"kana":               "テスト",
		}
		_ = json.NewEncoder(w).Encode(resp)
	})

	mux.HandleFunc("POST /accent_phrases", func(w http.ResponseWriter, r *http.Request) {
		text := r.URL.Query().Get("text")
		isKana := r.URL.Query().Get("is_kana")
		if isKana != "true" {
			http.Error(w, "expected is_kana=true", http.StatusBadRequest)
			return
		}
		m.mu.Lock()
		m.accentPhrases = append(m.accentPhrases, text)
		m.mu.Unlock()

		clean := strings.ReplaceAll(strings.ReplaceAll(text, "'", ""), "/", "")
		moras := buildMockMoras(clean)
		acc := 1
		if before, _, ok := strings.Cut(text, "'"); ok {
			prefixMoras := len(buildMockMoras(strings.ReplaceAll(before, "/", "")))
			if prefixMoras >= 1 {
				acc = prefixMoras
			}
		}
		phrases := []map[string]any{
			{
				"moras":            moras,
				"accent":           acc,
				"pause_mora":       nil,
				"is_interrogative": false,
			},
		}
		_ = json.NewEncoder(w).Encode(phrases)
	})

	mux.HandleFunc("POST /mora_data", func(w http.ResponseWriter, r *http.Request) {
		var phrases []map[string]any
		if err := json.NewDecoder(r.Body).Decode(&phrases); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for _, p := range phrases {
			acc, ok := jsonInt(p["accent"])
			if !ok || acc < 1 {
				http.Error(w, fmt.Sprintf("accent must be >= 1, got %v", p["accent"]), http.StatusUnprocessableEntity)
				return
			}
			m.mu.Lock()
			m.moraDataCalls = append(m.moraDataCalls, acc)
			m.mu.Unlock()
			moras, _ := extractMoras(p)
			for i, mora := range moras {
				if i+1 == acc {
					mora["pitch"] = 6.2
				} else {
					mora["pitch"] = 5.1
				}
			}
		}
		_ = json.NewEncoder(w).Encode(phrases)
	})

	mux.HandleFunc("POST /synthesis", func(w http.ResponseWriter, r *http.Request) {
		var q map[string]any
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if _, hasKana := q["kana"]; hasKana {
			http.Error(w, "kana field must be deleted before /synthesis", http.StatusBadRequest)
			return
		}
		if sr, ok := jsonInt(q["outputSamplingRate"]); !ok || sr != 24000 {
			http.Error(w, fmt.Sprintf("outputSamplingRate = %v, want 24000", q["outputSamplingRate"]), http.StatusBadRequest)
			return
		}
		if stereo, ok := q["outputStereo"].(bool); !ok || stereo {
			http.Error(w, fmt.Sprintf("outputStereo = %v, want false", q["outputStereo"]), http.StatusBadRequest)
			return
		}
		phrases, err := extractAccentPhrases(q)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for _, p := range phrases {
			if acc, ok := jsonInt(p["accent"]); !ok || acc < 1 {
				http.Error(w, fmt.Sprintf("accent must be >= 1, got %v", p["accent"]), http.StatusUnprocessableEntity)
				return
			}
		}

		canonical, _ := json.Marshal(q)
		sum := sha256.Sum256(canonical)
		freq := 360 + int(binary.BigEndian.Uint16(sum[:2]))%400

		wav, err := m.getOrMakeSineWAV(freq)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		m.mu.Lock()
		m.synthCount++
		m.synthCalls = append(m.synthCalls, q)
		m.mu.Unlock()

		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(wav)
	})

	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockNemo) getOrMakeSineWAV(freq int) ([]byte, error) {
	m.mu.Lock()
	if cached, ok := m.wavCache[freq]; ok {
		m.mu.Unlock()
		return cached, nil
	}
	m.mu.Unlock()

	outPath := filepath.Join(m.wavDir, fmt.Sprintf("sine-%d.wav", freq))
	cmd := exec.Command("ffmpeg",
		"-y", "-v", "error",
		"-f", "lavfi",
		"-i", fmt.Sprintf("sine=frequency=%d:duration=0.35:sample_rate=24000", freq),
		"-af", "volume=-14dB",
		outPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg sine: %w: %s", err, string(out))
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.wavCache[freq] = raw
	m.mu.Unlock()
	return raw, nil
}

func (m *mockNemo) resetCounts() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audioQueries = nil
	m.accentPhrases = nil
	m.moraDataCalls = nil
	m.synthCalls = nil
	m.synthCount = 0
}

func buildMockMoras(text string) []map[string]any {
	var moras []map[string]any
	for _, m := range domain.Morae(text) {
		moras = append(moras, map[string]any{
			"text":             m,
			"consonant":        "k",
			"consonant_length": 0.05,
			"vowel":            "a",
			"vowel_length":     0.08,
			"pitch":            5.2,
		})
	}
	if len(moras) == 0 {
		moras = append(moras, map[string]any{
			"text":             "ア",
			"consonant":        nil,
			"consonant_length": 0.0,
			"vowel":            "a",
			"vowel_length":     0.1,
			"pitch":            5.2,
		})
	}
	return moras
}

func writeJSONFixture(t *testing.T, path string, v any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := marshalJSONIndent(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func buildSyntheticWorkspace(t *testing.T) (dataDir, coursesDir string) {
	t.Helper()
	root := t.TempDir()
	dataDir = filepath.Join(root, "data")
	coursesDir = filepath.Join(root, "courses")

	words := []domain.Word{
		{
			Kanji: "花", Kana: "はな", Simple: "[名]花", Level: domain.LevelN5,
			Pitch: []int{2}, ExampleJP: "花[はな]が 咲[さ]きます。",
		},
		{
			Kanji: "鼻", Kana: "はな", Simple: "[名]鼻子", Level: domain.LevelN5,
			Pitch: []int{0}, ExampleJP: "鼻[はな]が 高[たか]いです。",
		},
		{
			Kanji: "教える", Kana: "おしえる", Simple: "[他動2]教", Level: domain.LevelN5,
			Pitch: []int{0}, ExampleJP: "先生[せんせい]が 教[おし]えます。",
		},
		{
			Kanji: "高い", Kana: "たかい", Simple: "[イ形]高的", Level: domain.LevelN4,
			Pitch: []int{2},
		},
	}
	particles := []domain.ParticleSentence{
		{Key: "花\tはな", Level: domain.LevelN5, Prefix: "花", Answer: "が", Suffix: "咲きます。", Translation: "花開了。"},
		{Key: "高い\tたかい", Level: domain.LevelN4, Prefix: "山", Answer: "が", Suffix: "高い。", Translation: "山很高。"},
	}
	cloze := []domain.ClozeSentence{
		{Key: "花\tはな", Level: domain.LevelN5, Prefix: "", Answer: "花", Suffix: "が咲きます。", KanjiBlank: true, Translation: "花開了。"},
	}
	grammarExamples := []domain.GrammarExampleSet{
		{
			Key: "open-n5-desu",
			Examples: []domain.GrammarExample{
				{JA: "これは本です。", EN: "This is a book.", Source: "Tatoeba", License: "CC BY 2.0 FR", ID: 1, Author: "a"},
			},
		},
	}
	writeJSONFixture(t, filepath.Join(dataDir, "words.json"), words)
	writeJSONFixture(t, filepath.Join(dataDir, "particles.json"), particles)
	writeJSONFixture(t, filepath.Join(dataDir, "cloze.json"), cloze)
	writeJSONFixture(t, filepath.Join(dataDir, "grammar-examples.json"), grammarExamples)

	// Course directory has BOTH a whole-book file and a single-lesson file for Lesson 1
	// to verify (book, lesson) deduplication never double-counts.
	bookAll := course.File{
		Book: "Open Sample 1",
		Lessons: []course.FileLesson{
			{
				Lesson: 1,
				Title:  "L1",
				Words: []course.FileWord{
					{Target: "花", Reading: "はな", Meaning: "花", POS: "名詞"},
					{Target: "教えます", Reading: "おしえます", Meaning: "教", POS: "動詞II"},
					{Target: "独自語", Reading: "どくじご", Meaning: "獨創詞", POS: "名詞"},
				},
				Examples: []course.FileExample{
					{Target: "花が咲きます。", Meaning: "花開了。"},
					{Target: "独自語の例文です。", Meaning: "獨創詞的例句。"},
				},
			},
			{
				Lesson: 7,
				Title:  "L7",
				Words: []course.FileWord{
					{Target: "七課語", Reading: "ななかご", Meaning: "第七課詞", POS: "名詞"},
				},
			},
		},
	}
	lesson1 := course.FileLesson{
		Book:   "Open Sample 1",
		Lesson: 1,
		Title:  "L1",
		Words: []course.FileWord{
			{Target: "花", Reading: "はな", Meaning: "花", POS: "名詞"},
			{Target: "教えます", Reading: "おしえます", Meaning: "教", POS: "動詞II"},
			{Target: "独自語", Reading: "どくじご", Meaning: "獨創詞", POS: "名詞"},
		},
		Examples: []course.FileExample{
			{Target: "花が咲きます。", Meaning: "花開了。"},
			{Target: "独自語の例文です。", Meaning: "獨創詞的例句。"},
		},
	}
	writeJSONFixture(t, filepath.Join(coursesDir, "book1-all.json"), bookAll)
	writeJSONFixture(t, filepath.Join(coursesDir, "lesson01.json"), lesson1)
	return dataDir, coursesDir
}

func TestPlanDeterminismFilteringDeduplicationAndOverrides(t *testing.T) {
	ctx := context.Background()
	dataDir, coursesDir := buildSyntheticWorkspace(t)
	tmp := t.TempDir()

	t.Run("determinism and full scope", func(t *testing.T) {
		planA := filepath.Join(tmp, "plan-a.jsonl")
		planB := filepath.Join(tmp, "plan-b.jsonl")

		var outA, errA, outB, errB bytes.Buffer
		if err := runCLI(ctx, []string{"plan", "--data-dir", dataDir, "--courses-dir", coursesDir, "--scope", "n5", "--out", planA}, &outA, &errA); err != nil {
			t.Fatalf("plan A: %v\nstderr: %s", err, errA.String())
		}
		if err := runCLI(ctx, []string{"plan", "--data-dir", dataDir, "--courses-dir", coursesDir, "--levels", "n5", "--out", planB}, &outB, &errB); err != nil {
			t.Fatalf("plan B: %v\nstderr: %s", err, errB.String())
		}

		rawA, err := os.ReadFile(planA)
		if err != nil {
			t.Fatal(err)
		}
		rawB, err := os.ReadFile(planB)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(rawA, rawB) {
			t.Fatalf("plan outputs differ across runs/aliases")
		}

		recs, err := readPlanJSONL(planA)
		if err != nil {
			t.Fatal(err)
		}
		byID := make(map[string]PlanRecord, len(recs))
		for _, r := range recs {
			if _, dup := byID[r.ItemID]; dup {
				t.Fatalf("duplicate item_id %q in plan", r.ItemID)
			}
			byID[r.ItemID] = r
		}

		if r, ok := byID[domain.AudioKanaID("は")]; !ok || r.TTSText != "ハ" || r.DisplayText != "は" {
			t.Errorf("kana:は = (%+v, %v), want tts_text=ハ", r, ok)
		}
		if r, ok := byID[domain.AudioWordID("歯", "は", nil)]; !ok || r.TTSText != "ハ" {
			t.Errorf("word:歯 = (%+v, %v), want tts_text=ハ", r, ok)
		}
		// N4 word from words.json must be excluded by --scope=n5.
		if _, ok := byID[domain.AudioWordID("高い", "たかい", []int{2})]; ok {
			t.Error("expected N4 word 高い to be excluded under --scope=n5")
		}
		// Reading N5 has 116 sentences; StarterGrammar has open-n5-desu:ex0; CounterItems included.
		readingCount, kanaCount, counterCount, grammarCount := 0, 0, 0, 0
		for _, r := range recs {
			switch r.Kind {
			case "reading":
				readingCount++
			case "kana":
				kanaCount++
			case "counter":
				counterCount++
			case "grammar":
				grammarCount++
			}
		}
		if kanaCount != 127 || readingCount != 116 || counterCount != len(domain.CounterItems) || grammarCount != 1 {
			t.Errorf("counts = kana:%d reading:%d counter:%d grammar:%d", kanaCount, readingCount, counterCount, grammarCount)
		}
		// Example "花が咲きます。" appears in words.json, particles.json, cloze.json, and course L1; must be deduplicated into one record.
		exID := domain.AudioExampleID("花が咲きます。")
		if _, ok := byID[exID]; !ok {
			t.Errorf("missing deduplicated example %s", exID)
		}
		// Course unique word & masu form & course unique example must be present.
		if _, ok := byID[domain.AudioWordID("教えます", "おしえます", nil)]; !ok {
			t.Error("missing masu-form course_word 教えます")
		}
		if _, ok := byID[domain.AudioWordID("独自語", "どくじご", nil)]; !ok {
			t.Error("missing unmatched course_word 独自語")
		}
		if _, ok := byID[domain.AudioExampleID("独自語の例文です。")]; !ok {
			t.Error("missing course_example 独自語の例文です。")
		}
	})

	t.Run("dry-run does not write file and prints summary", func(t *testing.T) {
		dryOut := filepath.Join(tmp, "should-not-exist.jsonl")
		var stdout, stderr bytes.Buffer
		if err := runCLI(ctx, []string{
			"plan", "--data-dir", dataDir, "--courses-dir", coursesDir,
			"--kinds", "course_word,course_example", "--lessons", "1", "--dry-run", "--out", dryOut,
		}, &stdout, &stderr); err != nil {
			t.Fatalf("dry-run: %v\nstderr: %s", err, stderr.String())
		}
		if _, err := os.Stat(dryOut); !os.IsNotExist(err) {
			t.Fatalf("expected --dry-run not to create %s", dryOut)
		}
		out := stdout.String()
		for _, want := range []string{"Plan dry-run:", "reused_from_catalog=1", "deduplicated=1", "to_render="} {
			if !strings.Contains(out, want) {
				t.Errorf("dry-run stdout %q missing %q", out, want)
			}
		}
	})

	t.Run("course catalog sharing vs masu vs unmatched and filtered overrides", func(t *testing.T) {
		overridesPath := filepath.Join(tmp, "overrides.json")
		rules := []OverrideRule{
			{
				MatchKanji: "花",
				MatchKana:  "はな",
				KanaInput:  "ハナ'",
				PitchDemo: &PitchDemoOverride{
					Text:         "花が",
					Reading:      "はなが",
					KanaInput:    "ハナ'ガ",
					PitchVariant: "2:ga",
					ReviewStatus: "human_verified",
				},
			},
			{
				ItemID:       "counter:1匹",
				KanaInput:    "イッピキ'",
				ReviewStatus: "human_verified",
			},
			{
				ItemID:    domain.AudioWordID("七課語", "ななかご", nil),
				KanaInput: "ナナカゴ'",
			},
		}
		writeJSONFixture(t, overridesPath, rules)

		// Lesson 1 course-only plan: must include 花 (reused from catalog @p2) + 花:demo,
		// 教えます (masu form), 独自語 (course-unique), and must NOT pull in counter:1匹 or Lesson 7 七課語!
		l1Plan := filepath.Join(tmp, "l1-course-only.jsonl")
		var stdout, stderr bytes.Buffer
		if err := runCLI(ctx, []string{
			"plan", "--data-dir", dataDir, "--courses-dir", coursesDir,
			"--books", "Open Sample 1", "--lessons", "1",
			"--kinds", "course_word", "--overrides", overridesPath, "--out", l1Plan,
		}, &stdout, &stderr); err != nil {
			t.Fatalf("plan L1: %v\nstderr: %s", err, stderr.String())
		}

		recs, err := readPlanJSONL(l1Plan)
		if err != nil {
			t.Fatal(err)
		}
		gotIDs := make([]string, 0, len(recs))
		byID := make(map[string]PlanRecord, len(recs))
		for _, r := range recs {
			gotIDs = append(gotIDs, r.ItemID)
			byID[r.ItemID] = r
		}
		wantIDs := []string{
			domain.AudioWordID("独自語", "どくじご", nil),
			domain.AudioWordID("教えます", "おしえます", nil),
			domain.AudioWordID("花", "はな", []int{2}),
			domain.AudioWordDemoID("花", "はな", []int{2}),
		}
		slices.Sort(wantIDs)
		slices.Sort(gotIDs)
		if !slices.Equal(gotIDs, wantIDs) {
			t.Fatalf("L1 course_word IDs = %v, want %v", gotIDs, wantIDs)
		}

		standalone := byID[domain.AudioWordID("花", "はな", []int{2})]
		if standalone.DisplayText != "花" || standalone.KanaInput != "ハナ'" || len(standalone.Pitch) != 1 || standalone.Pitch[0] != 2 {
			t.Errorf("standalone 花 mutated unexpectedly: %+v", standalone)
		}
		demo := byID[domain.AudioWordDemoID("花", "はな", []int{2})]
		if demo.DisplayText != "花が" || demo.Reading != "はなが" || demo.KanaInput != "ハナ'ガ" || demo.PitchVariant == nil || *demo.PitchVariant != "2:ga" || demo.ReviewStatus != "human_verified" {
			t.Errorf("demo 花が = %+v", demo)
		}

		// When counters ARE planned, counter:1匹 override applies cleanly.
		counterPlan := filepath.Join(tmp, "counter.jsonl")
		if err := runCLI(ctx, []string{
			"plan", "--kinds", "counter", "--overrides", overridesPath, "--out", counterPlan,
		}, &stdout, &stderr); err != nil {
			t.Fatalf("plan counter: %v", err)
		}
		counterRecs, err := readPlanJSONL(counterPlan)
		if err != nil {
			t.Fatal(err)
		}
		found1Piki := false
		for _, r := range counterRecs {
			if r.ItemID == "counter:1匹" {
				found1Piki = true
				if r.KanaInput != "イッピキ'" || r.ReviewStatus != "human_verified" {
					t.Errorf("counter:1匹 = %+v, want kana_input=イッピキ' review_status=human_verified", r)
				}
			}
			if r.ItemID == domain.AudioWordDemoID("花", "はな", []int{2}) {
				t.Errorf("counter-only plan unexpectedly injected word pitch_demo %s", r.ItemID)
			}
		}
		if !found1Piki {
			t.Error("expected counter:1匹 in counter plan")
		}
	})
}

func TestRenderCacheMergeRetryVerifyAndShortClipQC(t *testing.T) {
	requireFFmpeg(t)
	ctx := context.Background()
	nemo := newMockNemo(t)
	dataDir, coursesDir := buildSyntheticWorkspace(t)
	tmp := t.TempDir()

	audioDir := filepath.Join(tmp, "audio")
	cacheDir := filepath.Join(tmp, "cache")
	overridesPath := filepath.Join(tmp, "overrides.json")
	planPath := filepath.Join(tmp, "plan.jsonl")

	t.Run("rejects cache-dir inside audio-dir", func(t *testing.T) {
		badCache := filepath.Join(audioDir, "build-cache")
		var stdout, stderr bytes.Buffer
		err := runCLI(ctx, []string{
			"render", "--plan", planPath, "--audio-dir", audioDir, "--cache-dir", badCache, "--endpoint", nemo.server.URL,
		}, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "must not be inside or equal") {
			t.Fatalf("expected cache-dir inside audio-dir error, got %v", err)
		}
		errEq := runCLI(ctx, []string{
			"render", "--plan", planPath, "--audio-dir", audioDir, "--cache-dir", audioDir, "--endpoint", nemo.server.URL,
		}, &stdout, &stderr)
		if errEq == nil || !strings.Contains(errEq.Error(), "must not be inside or equal") {
			t.Fatalf("expected cache-dir equal to audio-dir error, got %v", errEq)
		}
	})

	t.Run("rejects missing speaker id", func(t *testing.T) {
		writeJSONFixture(t, overridesPath, []OverrideRule{})
		var stdout, stderr bytes.Buffer
		if err := runCLI(ctx, []string{"plan", "--data-dir", dataDir, "--kinds", "word", "--levels", "n5", "--out", planPath}, &stdout, &stderr); err != nil {
			t.Fatal(err)
		}
		err := runCLI(ctx, []string{
			"render", "--plan", planPath, "--audio-dir", audioDir, "--cache-dir", cacheDir,
			"--endpoint", nemo.server.URL, "--speaker", "99999",
		}, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "99999") {
			t.Fatalf("expected missing speaker error, got %v", err)
		}
	})

	// Build overrides with pitch_demo, kana_input, and adjustments; keep 鼻 (pitch:[0]) without kana_input
	// to test accent=0 -> len(moras) mapping!
	adjVowel := 0.075
	rulesV1 := []OverrideRule{
		{
			MatchKanji: "花",
			MatchKana:  "はな",
			KanaInput:  "ハナ'",
			Adjustments: []MoraAdjustment{
				{Index: 0, Text: "ハ", VowelLength: &adjVowel},
			},
			ReviewStatus: "human_verified",
			PitchDemo: &PitchDemoOverride{
				Text:         "花が",
				Reading:      "はなが",
				KanaInput:    "ハナ'ガ",
				PitchVariant: "2:ga",
				ReviewStatus: "human_verified",
			},
		},
	}
	writeJSONFixture(t, overridesPath, rulesV1)

	var stdout, stderr bytes.Buffer
	if err := runCLI(ctx, []string{
		"plan", "--data-dir", dataDir, "--courses-dir", coursesDir,
		"--lessons", "1", "--kinds", "course_word", "--overrides", overridesPath, "--out", planPath,
	}, &stdout, &stderr); err != nil {
		t.Fatalf("plan v1: %v\n%s", err, stderr.String())
	}

	// Render v1
	nemo.resetCounts()
	reportPath := filepath.Join(cacheDir, "render-report.json")
	if err := runCLI(ctx, []string{
		"render", "--plan", planPath, "--audio-dir", audioDir, "--cache-dir", cacheDir,
		"--endpoint", nemo.server.URL, "--speaker", "10005", "--checkpoint-every", "2", "--report", reportPath,
	}, &stdout, &stderr); err != nil {
		t.Fatalf("render v1: %v\nstderr: %s", err, stderr.String())
	}

	// Check 4 items synthesized: 独自語, 教えます, 花, 花が(:demo).
	nemo.mu.Lock()
	if nemo.synthCount != 4 {
		t.Errorf("v1 synthCount = %d, want 4", nemo.synthCount)
	}
	if !slices.Contains(nemo.accentPhrases, "ハナ'") || !slices.Contains(nemo.accentPhrases, "ハナ'ガ") {
		t.Errorf("accent_phrases calls = %v, want ハナ' and ハナ'ガ", nemo.accentPhrases)
	}
	nemo.mu.Unlock()

	// Verify standalone 花 AND 花:demo both exist, and check 0.35s short clip QC bounds.
	loaded, err := datapack.LoadWithAudio(dataDir, audioDir)
	if err != nil {
		t.Fatalf("LoadWithAudio v1: %v", err)
	}
	hana, ok := loaded.Catalog.FindWord("花\tはな")
	if !ok || hana.Audio == "" || hana.PitchDemoAudio == "" || hana.PitchDemoText != "花が" {
		t.Fatalf("花 after LoadWithAudio = %+v (ok=%v)", hana, ok)
	}
	hanaRev1 := hana.Audio

	// Verify offline with QC enabled!
	stdout.Reset()
	stderr.Reset()
	if err := runCLI(ctx, []string{
		"verify", "--audio-dir", audioDir, "--check-qc=true",
		"--data-dir", dataDir, "--courses-dir", coursesDir,
		"--report", filepath.Join(cacheDir, "verify-report.json"),
	}, &stdout, &stderr); err != nil {
		t.Fatalf("verify v1: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Verify PASS:") || !strings.Contains(stdout.String(), "coverage:") {
		t.Errorf("verify output missing expected summary: %s", stdout.String())
	}

	// Check manifest QC metrics, course non-redistributable tagging, and Attribution markdown.
	attrRaw, err := os.ReadFile(filepath.Join(audioDir, "ATTRIBUTION.audio.md"))
	if err != nil {
		t.Fatalf("read ATTRIBUTION.audio.md: %v", err)
	}
	attrText := string(attrRaw)
	if !strings.Contains(attrText, "# Audio Pack Attribution") || !strings.Contains(attrText, "Private / Do not redistribute") {
		t.Errorf("ATTRIBUTION.audio.md missing expected non-redistributable header:\n%s", attrText)
	}
	if strings.Contains(attrText, "Colab") {
		t.Errorf("ATTRIBUTION.audio.md should not mention Colab:\n%s", attrText)
	}
	var sawUserCourseAttr bool
	for _, a := range loaded.Catalog.AudioManifest.Attributions {
		if a.ID == "user_course" {
			sawUserCourseAttr = true
			if a.Redistributable || a.CommercialOK {
				t.Errorf("user_course attribution should not be redistributable/commercial: %+v", a)
			}
		}
	}
	if !sawUserCourseAttr {
		t.Errorf("expected user_course attribution in manifest attributions: %+v", loaded.Catalog.AudioManifest.Attributions)
	}
	if dokujiItem, ok := loaded.Catalog.AudioManifest.Items[domain.AudioWordID("独自語", "どくじご", nil)]; !ok || !slices.Contains(dokujiItem.AttributionIDs, "user_course") {
		t.Errorf("独自語 manifest item attribution_ids = %+v, want user_course included", dokujiItem)
	}
	for id, it := range loaded.Catalog.AudioManifest.Items {
		if it.LUFS < -18.0 || it.LUFS > -14.0 || it.LUFS <= -69.9 {
			t.Errorf("%s LUFS = %.2f, want in [-18, -14]", id, it.LUFS)
		}
		if it.TruePeakDBTP > -1.0 {
			t.Errorf("%s true_peak_dbtp = %.2f, want <= -1.0", id, it.TruePeakDBTP)
		}
		if it.Rev != it.SHA256[:8] {
			t.Errorf("%s rev = %q, want %q", id, it.Rev, it.SHA256[:8])
		}
	}

	// Rerun with identical inputs: MUST be 0-item re-synthesis!
	nemo.resetCounts()
	stdout.Reset()
	if err := runCLI(ctx, []string{
		"render", "--plan", planPath, "--audio-dir", audioDir, "--cache-dir", cacheDir,
		"--endpoint", nemo.server.URL, "--speaker", "10005",
	}, &stdout, &stderr); err != nil {
		t.Fatalf("render rerun: %v", err)
	}
	nemo.mu.Lock()
	if nemo.synthCount != 0 {
		t.Errorf("rerun synthCount = %d, want 0 (incremental cache hit)", nemo.synthCount)
	}
	nemo.mu.Unlock()

	// Dry-run plan with --cache-dir and --existing-manifest shows 100% cache hits and 0 to_render.
	stdout.Reset()
	if err := runCLI(ctx, []string{
		"plan", "--data-dir", dataDir, "--courses-dir", coursesDir,
		"--lessons", "1", "--kinds", "course_word", "--overrides", overridesPath,
		"--existing-manifest", filepath.Join(audioDir, "audio-manifest.json"),
		"--cache-dir", cacheDir, "--dry-run",
	}, &stdout, &stderr); err != nil {
		t.Fatalf("plan dry-run cache: %v", err)
	}
	if !strings.Contains(stdout.String(), "to_render=0 cache_hits=4 existing_manifest_hits=4") {
		t.Errorf("dry-run cache estimate = %q", stdout.String())
	}

	// Update override for 花 only -> ONLY 花 re-synthesizes and its ?v=<rev> changes while others stay cached!
	adjVowelV2 := 0.120
	rulesV2 := []OverrideRule{
		{
			MatchKanji: "花",
			MatchKana:  "はな",
			KanaInput:  "ハナ'",
			Adjustments: []MoraAdjustment{
				{Index: 0, Text: "ハ", VowelLength: &adjVowelV2},
			},
			ReviewStatus: "human_verified",
			PitchDemo: &PitchDemoOverride{
				Text:         "花が",
				Reading:      "はなが",
				KanaInput:    "ハナ'ガ",
				PitchVariant: "2:ga",
				ReviewStatus: "human_verified",
			},
		},
	}
	writeJSONFixture(t, overridesPath, rulesV2)
	if err := runCLI(ctx, []string{
		"plan", "--data-dir", dataDir, "--courses-dir", coursesDir,
		"--lessons", "1", "--kinds", "course_word", "--overrides", overridesPath, "--out", planPath,
	}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	nemo.resetCounts()
	if err := runCLI(ctx, []string{
		"render", "--plan", planPath, "--audio-dir", audioDir, "--cache-dir", cacheDir,
		"--endpoint", nemo.server.URL, "--speaker", "10005",
	}, &stdout, &stderr); err != nil {
		t.Fatalf("render v2: %v", err)
	}
	nemo.mu.Lock()
	if nemo.synthCount != 1 {
		t.Errorf("override update synthCount = %d, want 1 (only 花)", nemo.synthCount)
	}
	nemo.mu.Unlock()
	loadedV2, err := datapack.LoadWithAudio(dataDir, audioDir)
	if err != nil {
		t.Fatal(err)
	}
	hanaV2, _ := loadedV2.Catalog.FindWord("花\tはな")
	if hanaV2.Audio == hanaRev1 {
		t.Errorf("expected ?v=<rev> to update on override change, stayed %q", hanaV2.Audio)
	}
	path1, _, _ := strings.Cut(hanaRev1, "?")
	path2, _, _ := strings.Cut(hanaV2.Audio, "?")
	if path1 != path2 {
		t.Errorf("target_file changed across override update: %q != %q", path1, path2)
	}

	// Merge-manifest test + accent=0 -> len(moras) mapping!
	// Render a separate plan with ONLY 鼻 (pitch=[0], tts_text="はな", no kana_input) and --merge-manifest=true.
	nosePlan := filepath.Join(tmp, "nose-plan.jsonl")
	noseRec := buildCatalogWordRecord(domain.Word{Kanji: "鼻", Kana: "はな", Pitch: []int{0}, Level: domain.LevelN5}, true)
	noseLine, _ := marshalJSONCompact(noseRec)
	if err := os.WriteFile(nosePlan, append(noseLine, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	// Simulate one permanent failure + then --retry-failed!
	nemo.resetCounts()
	nemo.mu.Lock()
	nemo.failItemAlways["はな"] = http.StatusInternalServerError
	nemo.mu.Unlock()

	errFail := runCLI(ctx, []string{
		"render", "--plan", nosePlan, "--audio-dir", audioDir, "--cache-dir", cacheDir,
		"--endpoint", nemo.server.URL, "--speaker", "10005", "--retries", "1",
	}, &stdout, &stderr)
	if errFail == nil {
		t.Fatal("expected error when 鼻 fails synthesis")
	}
	failedDoc, foundFailed, err := loadFailedItems(filepath.Join(cacheDir, "failed-items.json"))
	if err != nil || !foundFailed || len(failedDoc.Items) != 1 || failedDoc.Items[0].ItemID != noseRec.ItemID {
		t.Fatalf("failed-items.json = (%+v, found=%v, err=%v)", failedDoc, foundFailed, err)
	}
	// Existing manifest items from earlier run must still be intact!
	if loadedAfterFail, err := datapack.LoadWithAudio(dataDir, audioDir); err != nil || len(loadedAfterFail.Catalog.AudioManifest.Items) != 4 {
		t.Fatalf("manifest after partial failure: len=%v err=%v", len(loadedAfterFail.Catalog.AudioManifest.Items), err)
	}

	// Now fix server failure and run --retry-failed!
	nemo.mu.Lock()
	delete(nemo.failItemAlways, "はな")
	nemo.mu.Unlock()
	nemo.resetCounts()
	if err := runCLI(ctx, []string{
		"render", "--plan", nosePlan, "--audio-dir", audioDir, "--cache-dir", cacheDir,
		"--endpoint", nemo.server.URL, "--speaker", "10005", "--retry-failed",
	}, &stdout, &stderr); err != nil {
		t.Fatalf("render --retry-failed: %v\nstderr: %s", err, stderr.String())
	}

	// Assert accent=0 was mapped to len(moras)=2 (NEVER accent=0 sent to /mora_data)!
	nemo.mu.Lock()
	if nemo.synthCount != 1 {
		t.Errorf("--retry-failed synthCount = %d, want 1", nemo.synthCount)
	}
	if !slices.Equal(nemo.moraDataCalls, []int{2}) {
		t.Errorf("mora_data accent calls = %v, want [2] (mapped from pitch=[0])", nemo.moraDataCalls)
	}
	nemo.mu.Unlock()
	if _, err := os.Stat(filepath.Join(cacheDir, "failed-items.json")); !os.IsNotExist(err) {
		t.Fatalf("expected failed-items.json removed after clean --retry-failed")
	}

	// Merged manifest now has 5 items (4 original + 1 鼻).
	mergedLoaded, err := datapack.LoadWithAudio(dataDir, audioDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(mergedLoaded.Catalog.AudioManifest.Items) != 5 {
		t.Fatalf("merged manifest items = %d, want 5", len(mergedLoaded.Catalog.AudioManifest.Items))
	}
	if err := runCLI(ctx, []string{"verify", "--audio-dir", audioDir, "--check-qc=true"}, &stdout, &stderr); err != nil {
		t.Fatalf("verify merged: %v", err)
	}

	// Test verify catching tampered and missing clips!
	t.Run("verify catches tampered and missing clips", func(t *testing.T) {
		tamperedDir := t.TempDir()
		copyDirTree(t, audioDir, tamperedDir)

		targetRel := noseRec.TargetFile
		targetFull := filepath.Join(tamperedDir, filepath.FromSlash(targetRel))
		if err := os.WriteFile(targetFull, []byte(strings.Repeat("x", 256)), 0o644); err != nil {
			t.Fatal(err)
		}
		repTamper, err := executeVerify(ctx, verifyConfig{audioDir: tamperedDir, checkQC: false, workers: 2})
		if err != nil {
			t.Fatal(err)
		}
		if repTamper.Valid || len(repTamper.Errors) == 0 {
			t.Fatalf("expected verify to fail on tampered clip, got %+v", repTamper)
		}

		if err := os.Remove(targetFull); err != nil {
			t.Fatal(err)
		}
		repMissing, err := executeVerify(ctx, verifyConfig{audioDir: tamperedDir, checkQC: false, workers: 2})
		if err != nil {
			t.Fatal(err)
		}
		if repMissing.Valid || len(repMissing.Errors) == 0 {
			t.Fatalf("expected verify to fail on missing clip, got %+v", repMissing)
		}
	})

	t.Run("prune removes stale items and orphaned mp3s", func(t *testing.T) {
		pruneDir := t.TempDir()
		pruneCache := filepath.Join(t.TempDir(), "cache")
		copyDirTree(t, audioDir, pruneDir)
		copyDirTree(t, cacheDir, pruneCache)

		// Prune using nosePlan (1 item): the 4 earlier items + files must be pruned.
		if err := runCLI(ctx, []string{
			"render", "--plan", nosePlan, "--audio-dir", pruneDir, "--cache-dir", pruneCache,
			"--endpoint", nemo.server.URL, "--speaker", "10005", "--prune",
		}, &stdout, &stderr); err != nil {
			t.Fatalf("render --prune: %v\n%s", err, stderr.String())
		}
		prunedLoaded, err := datapack.LoadWithAudio(dataDir, pruneDir)
		if err != nil {
			t.Fatal(err)
		}
		if len(prunedLoaded.Catalog.AudioManifest.Items) != 1 {
			t.Fatalf("after --prune items = %d, want 1", len(prunedLoaded.Catalog.AudioManifest.Items))
		}
		if _, err := os.Stat(filepath.Join(pruneDir, filepath.FromSlash(hana.Audio[:strings.Index(hana.Audio, "?")]))); !os.IsNotExist(err) {
			t.Fatalf("expected orphaned clip %s to be deleted by --prune", hana.Audio)
		}
	})
}

func TestShortClipQCEdgeCases(t *testing.T) {
	requireFFmpeg(t)
	ctx := context.Background()
	cases := []struct {
		name     string
		filter   string
		duration string
		wantFail bool
	}{
		{name: "0.35s quiet sine passes", filter: "volume=-14dB", duration: "0.35", wantFail: false},
		{name: "0.35s loud clipping-risk sine passes via limiter", filter: "volume=+18dB", duration: "0.35", wantFail: false},
		{name: "pure silence rejected", filter: "volume=0", duration: "0.35", wantFail: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			td := t.TempDir()
			rawWAV := filepath.Join(td, "in.wav")
			outMP3 := filepath.Join(td, "out.mp3")
			if err := runCmd(ctx, "ffmpeg",
				"-y", "-v", "error",
				"-f", "lavfi",
				"-i", fmt.Sprintf("sine=frequency=440:duration=%s:sample_rate=24000", tc.duration),
				"-af", tc.filter,
				rawWAV,
			); err != nil {
				t.Fatalf("generate test wav: %v", err)
			}

			metrics, err := normalizeAndQC(ctx, rawWAV, outMP3)
			if tc.wantFail {
				if err == nil {
					t.Fatalf("expected failure for %s, got %+v", tc.name, metrics)
				}
				if _, statErr := os.Stat(outMP3); !os.IsNotExist(statErr) {
					t.Fatalf("expected failed QC not to leave output %s", outMP3)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeAndQC failed: %v", err)
			}
			if metrics.LUFS < -18.0 || metrics.LUFS > -14.0 || metrics.LUFS <= -69.9 {
				t.Errorf("LUFS = %.2f, want in [-18, -14]", metrics.LUFS)
			}
			if metrics.TruePeakDBTP > -1.0 {
				t.Errorf("TruePeakDBTP = %.2f, want <= -1.0", metrics.TruePeakDBTP)
			}
			if metrics.DurationMS < 50 {
				t.Errorf("DurationMS = %d, want >= 50", metrics.DurationMS)
			}
			if metrics.Rev != metrics.SHA256[:8] {
				t.Errorf("Rev = %q, want %q", metrics.Rev, metrics.SHA256[:8])
			}
		})
	}
}

func TestParseLessonsAndLevelsValidation(t *testing.T) {
	tests := []struct {
		name    string
		lessons string
		want    []int
		wantErr bool
	}{
		{name: "single and range", lessons: "1,3-5", want: []int{1, 3, 4, 5}},
		{name: "reversed range", lessons: "5-3", wantErr: true},
		{name: "zero lesson", lessons: "0", wantErr: true},
		{name: "non-numeric", lessons: "abc", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseLessons(tc.lessons)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tc.lessons)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseLessons(%q): %v", tc.lessons, err)
			}
			for _, n := range tc.want {
				if !got[n] {
					t.Errorf("missing lesson %d in %v", n, got)
				}
			}
			if len(got) != len(tc.want) {
				t.Errorf("len = %d, want %d", len(got), len(tc.want))
			}
		})
	}

	t.Run("plan rejects conflicting --levels and --scope", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		err := runCLI(context.Background(), []string{"plan", "--levels", "n4", "--scope", "n5", "--dry-run"}, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "conflict") {
			t.Fatalf("expected conflict error, got %v", err)
		}
	})

	t.Run("book stem filtering", func(t *testing.T) {
		_, coursesDir := buildSyntheticWorkspace(t)
		books, _, err := loadFilteredCourses(coursesDir, "", []string{"lesson01"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(books) != 1 || len(books[0].Lessons) != 1 || books[0].Lessons[0].Lesson != 1 {
			t.Fatalf("filtered by stem lesson01 = %+v, want only lesson 1", books)
		}
	})
}

func TestRenderFlagsAndVerifyIntegrityEdgeCases(t *testing.T) {
	requireFFmpeg(t)
	ctx := context.Background()
	nemo := newMockNemo(t)
	tmp := t.TempDir()
	audioDir := filepath.Join(tmp, "audio")
	cacheDir := filepath.Join(tmp, "cache")
	planPath := filepath.Join(tmp, "plan.jsonl")

	zeroAcc := 0
	pitchVal := 5.5
	cLen := 0.045
	recs := []PlanRecord{
		{
			SchemaVersion: schemaVersion,
			ItemID:        domain.AudioWordID("風", "かぜ", nil),
			Kind:          "word",
			TargetFile:    domain.AudioWordFile(domain.AudioWordID("風", "かぜ", nil)),
			TTSText:       "かぜ",
			DisplayText:   "風",
			Reading:       "かぜ",
			TextSHA256:    domain.SHA256Hex("風"),
			LicenseSource: "mit_builtin",
			Accent:        &zeroAcc,
			Adjustments: []MoraAdjustment{
				{Index: 0, Text: "か", ConsonantLength: &cLen, Pitch: &pitchVal},
			},
		},
		{
			SchemaVersion: schemaVersion,
			ItemID:        domain.AudioKanaID("あ"),
			Kind:          "kana",
			TargetFile:    domain.AudioKanaFile("あ"),
			TTSText:       "ア",
			DisplayText:   "あ",
			Reading:       "あ",
			TextSHA256:    domain.SHA256Hex("あ"),
			LicenseSource: "mit_builtin",
		},
	}
	var planBuf bytes.Buffer
	for _, r := range recs {
		line, _ := marshalJSONCompact(r)
		planBuf.Write(line)
		planBuf.WriteByte('\n')
	}
	if err := os.WriteFile(planPath, planBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// Render dry-run with offline endpoint estimates to_render=2 without writing audio-dir.
	var stdout, stderr bytes.Buffer
	if err := runCLI(ctx, []string{
		"render", "--plan", planPath, "--audio-dir", audioDir, "--cache-dir", cacheDir,
		"--endpoint", "http://127.0.0.1:1", "--dry-run",
	}, &stdout, &stderr); err != nil {
		t.Fatalf("render dry-run offline: %v\n%s", err, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(audioDir, "audio-manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("render --dry-run must not write audio-manifest.json")
	}

	// Transient 500 on first request recovers automatically within --retries=2.
	nemo.mu.Lock()
	nemo.failItemOnce["かぜ"] = 1
	nemo.mu.Unlock()
	nemo.resetCounts()
	if err := runCLI(ctx, []string{
		"render", "--plan", planPath, "--audio-dir", audioDir, "--cache-dir", cacheDir,
		"--endpoint", nemo.server.URL, "--speaker", "10005", "--retries", "2",
	}, &stdout, &stderr); err != nil {
		t.Fatalf("render with transient retry: %v\n%s", err, stderr.String())
	}
	nemo.mu.Lock()
	if !slices.Equal(nemo.moraDataCalls, []int{2}) {
		t.Errorf("explicit accent=0 mora_data calls = %v, want [2]", nemo.moraDataCalls)
	}
	if nemo.synthCount != 2 {
		t.Errorf("synthCount = %d, want 2", nemo.synthCount)
	}
	nemo.mu.Unlock()

	// --force-ids re-renders ONLY the named ID.
	nemo.resetCounts()
	if err := runCLI(ctx, []string{
		"render", "--plan", planPath, "--audio-dir", audioDir, "--cache-dir", cacheDir,
		"--endpoint", nemo.server.URL, "--speaker", "10005", "--force-ids", domain.AudioKanaID("あ"),
	}, &stdout, &stderr); err != nil {
		t.Fatalf("render --force-ids: %v", err)
	}
	nemo.mu.Lock()
	if nemo.synthCount != 1 {
		t.Errorf("--force-ids synthCount = %d, want 1", nemo.synthCount)
	}
	nemo.mu.Unlock()

	t.Run("verify catches SHA256SUMS and rev tampering", func(t *testing.T) {
		badSumsDir := t.TempDir()
		copyDirTree(t, audioDir, badSumsDir)
		sumsPath := filepath.Join(badSumsDir, "SHA256SUMS")
		rawSums, err := os.ReadFile(sumsPath)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(string(rawSums)), "\n")
		lines[0] = strings.Repeat("0", 64) + lines[0][64:]
		if err := os.WriteFile(sumsPath, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		repSums, err := executeVerify(ctx, verifyConfig{audioDir: badSumsDir, checkQC: false, workers: 2})
		if err != nil {
			t.Fatal(err)
		}
		if repSums.Valid {
			t.Fatal("expected verify to fail when SHA256SUMS is tampered")
		}

		badRevDir := t.TempDir()
		copyDirTree(t, audioDir, badRevDir)
		mPath := filepath.Join(badRevDir, "audio-manifest.json")
		rawM, err := os.ReadFile(mPath)
		if err != nil {
			t.Fatal(err)
		}
		m, err := domain.ParseAudioManifest(rawM)
		if err != nil {
			t.Fatal(err)
		}
		it := m.Items[domain.AudioKanaID("あ")]
		it.Rev = "deadbeef"
		m.Items[domain.AudioKanaID("あ")] = it
		mBytes, _ := marshalJSONIndent(m)
		if err := os.WriteFile(mPath, mBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		repRev, err := executeVerify(ctx, verifyConfig{audioDir: badRevDir, checkQC: false, workers: 2})
		if err != nil {
			t.Fatal(err)
		}
		if repRev.Valid {
			t.Fatal("expected verify to fail when rev != sha256[:8]")
		}

		emptySumsDir := t.TempDir()
		copyDirTree(t, audioDir, emptySumsDir)
		if err := os.WriteFile(filepath.Join(emptySumsDir, "SHA256SUMS"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		repEmptySums, err := executeVerify(ctx, verifyConfig{audioDir: emptySumsDir, checkQC: false, workers: 2})
		if err != nil {
			t.Fatal(err)
		}
		if repEmptySums.Valid {
			t.Fatal("expected verify to fail when SHA256SUMS is empty")
		}
	})

	t.Run("render rejects unsafe target_file paths", func(t *testing.T) {
		for _, unsafeTarget := range []string{"../escape.mp3", "/tmp/escape.mp3"} {
			badRoot := t.TempDir()
			badAudio := filepath.Join(badRoot, "audio")
			badCache := filepath.Join(badRoot, "cache")
			badPlan := filepath.Join(badRoot, "bad-plan.jsonl")
			badRec := PlanRecord{
				SchemaVersion: schemaVersion,
				ItemID:        domain.AudioKanaID("あ"),
				Kind:          "kana",
				TargetFile:    unsafeTarget,
				TTSText:       "ア",
				DisplayText:   "あ",
				Reading:       "あ",
				TextSHA256:    domain.SHA256Hex("あ"),
				LicenseSource: "mit_builtin",
			}
			line, _ := marshalJSONCompact(badRec)
			if err := os.WriteFile(badPlan, append(line, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
			var bOut, bErr bytes.Buffer
			err := runCLI(ctx, []string{
				"render", "--plan", badPlan, "--audio-dir", badAudio, "--cache-dir", badCache,
				"--endpoint", nemo.server.URL, "--dry-run",
			}, &bOut, &bErr)
			if err == nil || !strings.Contains(err.Error(), "unsafe target_file") {
				t.Fatalf("unsafe %q expected unsafe target_file error, got %v", unsafeTarget, err)
			}
		}
	})
}

func copyDirTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
