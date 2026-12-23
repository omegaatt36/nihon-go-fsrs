package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

type planConfig struct {
	dataDir          string
	coursesDir       string
	courseFile       string
	books            string
	lessons          string
	levels           string
	scope            string
	kinds            string
	overrides        string
	existingManifest string
	cacheDir         string
	out              string
	dryRun           bool
}

func runPlanCLI(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	var cfg planConfig
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&cfg.dataDir, "data-dir", "", "optional data pack directory")
	fs.StringVar(&cfg.coursesDir, "courses-dir", "", "optional directory of textbook course JSON files")
	fs.StringVar(&cfg.courseFile, "course-file", "", "comma-separated course JSON file paths")
	fs.StringVar(&cfg.books, "books", "", "comma-separated book title or filename stem filters")
	fs.StringVar(&cfg.lessons, "lessons", "", "comma-separated lesson numbers or a-b ranges")
	fs.StringVar(&cfg.levels, "levels", "all", "comma-separated JLPT levels (n5,n4,n3,n2,n1) or all")
	fs.StringVar(&cfg.scope, "scope", "", "alias for --levels (n5 or all)")
	fs.StringVar(&cfg.kinds, "kinds", "all", "comma-separated kinds: kana,word,example,reading,counter,grammar,course_word,course_example,all")
	fs.StringVar(&cfg.overrides, "overrides", "", "optional JSON array of per-item overrides")
	fs.StringVar(&cfg.existingManifest, "existing-manifest", "", "optional existing audio-manifest.json for hit estimation")
	fs.StringVar(&cfg.cacheDir, "cache-dir", "", "optional cache directory for dry-run cache hit estimation")
	fs.StringVar(&cfg.out, "out", "audio-plan.jsonl", "output JSONL plan path")
	fs.BoolVar(&cfg.dryRun, "dry-run", false, "print counts without writing --out")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	levelsExplicit := false
	scopeExplicit := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "levels":
			levelsExplicit = true
		case "scope":
			scopeExplicit = true
		}
	})

	if scopeExplicit {
		scopeVal := strings.ToLower(strings.TrimSpace(cfg.scope))
		if scopeVal != "n5" && scopeVal != "all" {
			return fmt.Errorf("invalid --scope %q (want n5 or all)", cfg.scope)
		}
		if levelsExplicit {
			lf1, err := parseLevels(cfg.levels)
			if err != nil {
				return err
			}
			lf2, _ := parseLevels(scopeVal)
			if !lf1.equal(lf2) {
				return fmt.Errorf("--levels (%s) and --scope (%s) conflict", cfg.levels, cfg.scope)
			}
		}
		cfg.levels = scopeVal
	}

	records, summary, err := buildPlan(ctx, cfg)
	if err != nil {
		return err
	}

	if cfg.dryRun {
		printPlanSummary(stdout, summary, true)
		return nil
	}

	var buf bytes.Buffer
	for _, rec := range records {
		line, err := marshalJSONCompact(rec)
		if err != nil {
			return fmt.Errorf("marshal plan record %s: %w", rec.ItemID, err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	if err := atomicWriteFile(cfg.out, buf.Bytes(), 0o644); err != nil {
		return err
	}
	printPlanSummary(stdout, summary, false)
	fmt.Fprintf(stdout, "wrote %d plan records to %s\n", len(records), cfg.out)
	return nil
}

type levelFilter struct {
	all    bool
	levels map[domain.JLPTLevel]bool
}

func parseLevels(raw string) (levelFilter, error) {
	tokens := splitCSV(raw)
	if len(tokens) == 0 {
		return levelFilter{all: true}, nil
	}
	lf := levelFilter{levels: make(map[domain.JLPTLevel]bool, 5)}
	for _, tok := range tokens {
		switch strings.ToLower(tok) {
		case "all":
			lf.all = true
		case "n5":
			lf.levels[domain.LevelN5] = true
		case "n4":
			lf.levels[domain.LevelN4] = true
		case "n3":
			lf.levels[domain.LevelN3] = true
		case "n2":
			lf.levels[domain.LevelN2] = true
		case "n1":
			lf.levels[domain.LevelN1] = true
		default:
			return levelFilter{}, fmt.Errorf("unknown level %q (want n5, n4, n3, n2, n1, or all)", tok)
		}
	}
	if lf.all {
		lf.levels = nil
	}
	return lf, nil
}

func (f levelFilter) matches(lvl domain.JLPTLevel) bool {
	if f.all {
		return true
	}
	return f.levels[lvl]
}

func (f levelFilter) includesN5() bool {
	return f.all || f.levels[domain.LevelN5]
}

func (f levelFilter) equal(other levelFilter) bool {
	if f.all != other.all {
		return false
	}
	if f.all {
		return true
	}
	if len(f.levels) != len(other.levels) {
		return false
	}
	for k, v := range f.levels {
		if other.levels[k] != v {
			return false
		}
	}
	return true
}

type kindFilter map[string]bool

var allPlanKinds = []string{
	"kana",
	"word",
	"example",
	"reading",
	"counter",
	"grammar",
	"course_word",
	"course_example",
}

func parseKinds(raw string) (kindFilter, error) {
	tokens := splitCSV(raw)
	if len(tokens) == 0 {
		tokens = []string{"all"}
	}
	out := make(kindFilter, len(allPlanKinds))
	for _, tok := range tokens {
		k := strings.ToLower(tok)
		if k == "all" {
			for _, ak := range allPlanKinds {
				out[ak] = true
			}
			continue
		}
		if !slices.Contains(allPlanKinds, k) {
			return nil, fmt.Errorf("unknown kind %q", tok)
		}
		out[k] = true
	}
	return out, nil
}

func parseLessons(raw string) (map[int]bool, error) {
	tokens := splitCSV(raw)
	if len(tokens) == 0 {
		return nil, nil
	}
	out := make(map[int]bool)
	for _, tok := range tokens {
		if aStr, bStr, ok := strings.Cut(tok, "-"); ok {
			a, errA := strconv.Atoi(strings.TrimSpace(aStr))
			b, errB := strconv.Atoi(strings.TrimSpace(bStr))
			if errA != nil || errB != nil || a < 1 || b < a || b > 9999 {
				return nil, fmt.Errorf("invalid lesson range %q", tok)
			}
			for n := a; n <= b; n++ {
				out[n] = true
			}
			continue
		}
		n, err := strconv.Atoi(tok)
		if err != nil || n < 1 || n > 9999 {
			return nil, fmt.Errorf("invalid lesson number %q", tok)
		}
		out[n] = true
	}
	return out, nil
}

func buildPlan(ctx context.Context, cfg planConfig) ([]PlanRecord, PlanSummary, error) {
	levels, err := parseLevels(cfg.levels)
	if err != nil {
		return nil, PlanSummary{}, err
	}
	kinds, err := parseKinds(cfg.kinds)
	if err != nil {
		return nil, PlanSummary{}, err
	}
	lessonFilter, err := parseLessons(cfg.lessons)
	if err != nil {
		return nil, PlanSummary{}, err
	}
	bookFilters := splitCSV(cfg.books)

	loaded, err := datapack.Load(cfg.dataDir)
	if err != nil {
		return nil, PlanSummary{}, err
	}
	extWordKeys, err := loadExternalWordKeys(cfg.dataDir)
	if err != nil {
		return nil, PlanSummary{}, err
	}

	courses, dedupLessons, err := loadFilteredCourses(cfg.coursesDir, cfg.courseFile, bookFilters, lessonFilter)
	if err != nil {
		return nil, PlanSummary{}, err
	}

	var overrides []OverrideRule
	if strings.TrimSpace(cfg.overrides) != "" {
		overrides, err = loadOverrides(cfg.overrides)
		if err != nil {
			return nil, PlanSummary{}, err
		}
	}

	var existingManifest *domain.AudioManifest
	if strings.TrimSpace(cfg.existingManifest) != "" {
		raw, err := os.ReadFile(cfg.existingManifest)
		if err != nil {
			return nil, PlanSummary{}, fmt.Errorf("read --existing-manifest %s: %w", cfg.existingManifest, err)
		}
		existingManifest, err = domain.ParseAudioManifest(raw)
		if err != nil {
			return nil, PlanSummary{}, fmt.Errorf("parse --existing-manifest %s: %w", cfg.existingManifest, err)
		}
	}

	var cache *BuildCache
	if strings.TrimSpace(cfg.cacheDir) != "" {
		cache, err = loadOptionalBuildCache(filepath.Join(cfg.cacheDir, "build-cache.json"))
		if err != nil {
			return nil, PlanSummary{}, err
		}
	}

	items := make(map[string]PlanRecord)
	summary := PlanSummary{
		ByKind:       make(map[string]int),
		Deduplicated: dedupLessons,
	}

	addItem := func(rec PlanRecord) bool {
		if _, exists := items[rec.ItemID]; exists {
			summary.Deduplicated++
			return false
		}
		items[rec.ItemID] = rec
		return true
	}

	if kinds["kana"] {
		for _, k := range domain.All {
			id := domain.AudioKanaID(k.Hiragana)
			addItem(PlanRecord{
				SchemaVersion: schemaVersion,
				ItemID:        id,
				Kind:          "kana",
				TargetFile:    domain.AudioKanaFile(k.Hiragana),
				TTSText:       k.Katakana,
				DisplayText:   k.Hiragana,
				Reading:       k.Hiragana,
				TextSHA256:    domain.SHA256Hex(k.Hiragana),
				LicenseSource: "mit_builtin",
			})
		}
	}

	if kinds["word"] {
		for _, w := range loaded.Catalog.Words {
			if !levels.matches(w.Level) {
				continue
			}
			addItem(buildCatalogWordRecord(w, extWordKeys[w.ItemKey()]))
		}
	}

	if kinds["example"] {
		for _, w := range loaded.Catalog.Words {
			if !levels.matches(w.Level) || strings.TrimSpace(w.ExampleJP) == "" {
				continue
			}
			if rec, ok := buildExampleRecord(w.ExampleJP, "tatoeba_cc_by"); ok {
				addItem(rec)
			}
		}
		for _, p := range loaded.Catalog.Particles {
			if !levels.matches(p.Level) {
				continue
			}
			if rec, ok := buildExampleRecord(p.Full(), "tatoeba_cc_by"); ok {
				addItem(rec)
			}
		}
		for _, c := range loaded.Catalog.Cloze {
			if !levels.matches(c.Level) {
				continue
			}
			if rec, ok := buildExampleRecord(c.Full(), "tatoeba_cc_by"); ok {
				addItem(rec)
			}
		}
	}

	if kinds["reading"] && levels.includesN5() {
		feed, err := reading.New().Load(ctx, "n5")
		if err != nil {
			return nil, PlanSummary{}, fmt.Errorf("load built-in n5 reading: %w", err)
		}
		for _, a := range feed.Articles {
			for idx, segs := range a.Sentences {
				plain := strings.TrimSpace(domain.PlainSegments(segs))
				if plain == "" {
					continue
				}
				rd := strings.TrimSpace(segmentsToReading(segs, plain))
				addItem(PlanRecord{
					SchemaVersion: schemaVersion,
					ItemID:        domain.AudioReadingID("n5", a.ID, a.Revision, idx),
					Kind:          "reading",
					TargetFile:    domain.AudioReadingFile("n5", a.ID, a.Revision, idx),
					TTSText:       plain,
					DisplayText:   plain,
					Reading:       rd,
					TextSHA256:    domain.SHA256Hex(plain),
					LicenseSource: "mit_builtin",
				})
			}
		}
	}

	if kinds["counter"] && levels.includesN5() {
		for _, c := range domain.CounterItems {
			written := strings.TrimSpace(c.Written)
			if written == "" || len(c.Readings) == 0 {
				continue
			}
			id := domain.AudioCounterID(written)
			addItem(PlanRecord{
				SchemaVersion: schemaVersion,
				ItemID:        id,
				Kind:          "counter",
				TargetFile:    domain.AudioCounterFile(written),
				TTSText:       c.Readings[0],
				DisplayText:   written,
				Reading:       c.Readings[0],
				TextSHA256:    domain.SHA256Hex(written),
				LicenseSource: "mit_builtin",
			})
		}
	}

	if kinds["grammar"] && loaded.Catalog.OpenGrammar != nil {
		for _, pt := range loaded.Catalog.OpenGrammar.Points() {
			lvl := pt.Def.Level
			if lvl == "" {
				lvl = domain.LevelN5
			}
			if !levels.matches(lvl) {
				continue
			}
			for idx, ex := range pt.Examples {
				plain := strings.TrimSpace(domain.PlainRuby(ex.JA))
				if plain == "" {
					continue
				}
				id := domain.AudioGrammarID(pt.Def.Key, idx)
				addItem(PlanRecord{
					SchemaVersion: schemaVersion,
					ItemID:        id,
					Kind:          "grammar",
					TargetFile:    domain.AudioGrammarFile(id),
					TTSText:       plain,
					DisplayText:   plain,
					Reading:       rubyToReading(ex.JA, plain),
					TextSHA256:    domain.SHA256Hex(plain),
					LicenseSource: grammarLicenseSource(ex.Source),
				})
			}
		}
	}

	if kinds["course_word"] {
		vocabIdx := loaded.Catalog.VocabIndex()
		for _, book := range courses {
			for _, lesson := range book.Lessons {
				for _, w := range lesson.Words {
					courseReading := cmp.Or(w.Reading, w.Target)
					if matched, ok := vocabIdx.MatchCourseWord(w.Target, w.Reading, w.POS, w.Meaning); ok && domain.SameSpokenKana(courseReading, matched.Kana) {
						summary.ReusedFromCatalog++
						rec := buildCatalogWordRecord(matched, extWordKeys[matched.ItemKey()])
						if addItem(rec) {
							summary.CourseWords++
						}
						continue
					}
					rec := buildCourseWordRecord(w)
					if addItem(rec) {
						summary.CourseWords++
					}
				}
			}
		}
	}

	if kinds["course_example"] {
		for _, book := range courses {
			for _, lesson := range book.Lessons {
				for _, ex := range lesson.Examples {
					if rec, ok := buildExampleRecord(ex.Target, "user_course"); ok {
						if addItem(rec) {
							summary.CourseExamples++
						}
					}
				}
			}
		}
	}

	if len(overrides) > 0 {
		demos, applied, err := applyOverrides(items, overrides)
		if err != nil {
			return nil, PlanSummary{}, err
		}
		summary.OverridesApplied = applied
		for _, demo := range demos {
			if addItem(demo) {
				summary.PitchDemosAdded++
			}
		}
	}

	records := make([]PlanRecord, 0, len(items))
	for _, rec := range items {
		records = append(records, rec)
	}
	slices.SortFunc(records, func(a, b PlanRecord) int {
		return cmp.Compare(a.ItemID, b.ItemID)
	})

	summary.Total = len(records)
	for _, rec := range records {
		summary.ByKind[rec.Kind]++
		if existingManifest != nil {
			if mItem, ok := existingManifest.Items[rec.ItemID]; ok && (mItem.TextSHA256 == "" || mItem.TextSHA256 == rec.TextSHA256) {
				summary.ExistingManifestHit++
			}
		}
		if cache != nil {
			if cEntry, ok := cache.Items[rec.ItemID]; ok && cEntry.PlanKey == computePlanKey(rec) && cEntry.File == rec.TargetFile {
				summary.CacheHits++
			}
		}
	}

	switch {
	case cache != nil:
		summary.ToRender = summary.Total - summary.CacheHits
	case existingManifest != nil:
		summary.ToRender = summary.Total - summary.ExistingManifestHit
	default:
		summary.ToRender = summary.Total
	}

	return records, summary, nil
}

func loadExternalWordKeys(dataDir string) (map[string]bool, error) {
	keys := make(map[string]bool)
	if strings.TrimSpace(dataDir) == "" {
		return keys, nil
	}
	path := filepath.Join(dataDir, "words.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return keys, nil
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var words []domain.Word
	if err := json.Unmarshal(raw, &words); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	for _, w := range words {
		keys[w.ItemKey()] = true
	}
	return keys, nil
}

func buildCatalogWordRecord(w domain.Word, external bool) PlanRecord {
	kanji, kana := canonicalWordPair(w.Kanji, w.Kana)
	id := domain.AudioWordID(w.Kanji, w.Kana, w.Pitch)
	tts := wordTTSText(w.Kana)
	if tts == "" {
		tts = wordTTSText(w.Kanji)
	}
	if tts == "" {
		tts = kanji
	}
	var pitch []int
	var pitchVariant *string
	if len(w.Pitch) > 0 {
		pitch = slices.Clone(w.Pitch)
		pv := strconv.Itoa(w.Pitch[0])
		pitchVariant = &pv
	}
	lic := "mit_builtin"
	if external {
		lic = "jmdict_cc_by_sa"
	}
	return PlanRecord{
		SchemaVersion: schemaVersion,
		ItemID:        id,
		Kind:          "word",
		TargetFile:    domain.AudioWordFile(id),
		TTSText:       tts,
		DisplayText:   kanji,
		Reading:       kana,
		Pitch:         pitch,
		PitchVariant:  pitchVariant,
		TextSHA256:    domain.SHA256Hex(kanji),
		LicenseSource: lic,
	}
}

func buildCourseWordRecord(w course.FileWord) PlanRecord {
	kanji, kana := canonicalWordPair(w.Target, w.Reading)
	id := domain.AudioWordID(w.Target, w.Reading, nil)
	tts := wordTTSText(w.Reading)
	if tts == "" {
		tts = wordTTSText(w.Target)
	}
	if tts == "" {
		tts = kanji
	}
	return PlanRecord{
		SchemaVersion: schemaVersion,
		ItemID:        id,
		Kind:          "word",
		TargetFile:    domain.AudioWordFile(id),
		TTSText:       tts,
		DisplayText:   kanji,
		Reading:       kana,
		TextSHA256:    domain.SHA256Hex(kanji),
		LicenseSource: "user_course",
	}
}

func buildExampleRecord(jp, licenseSource string) (PlanRecord, bool) {
	plain := strings.TrimSpace(domain.PlainRuby(jp))
	if plain == "" {
		return PlanRecord{}, false
	}
	return PlanRecord{
		SchemaVersion: schemaVersion,
		ItemID:        domain.AudioExampleID(plain),
		Kind:          "example",
		TargetFile:    domain.AudioExampleFile(plain),
		TTSText:       plain,
		DisplayText:   plain,
		Reading:       rubyToReading(jp, plain),
		TextSHA256:    domain.SHA256Hex(plain),
		LicenseSource: licenseSource,
	}, true
}

func canonicalWordPair(kanji, kana string) (string, string) {
	kanji = strings.TrimSpace(kanji)
	kana = strings.TrimSpace(kana)
	if kanji == "" {
		kanji = kana
	}
	if kana == "" {
		kana = kanji
	}
	return kanji, kana
}

func wordTTSText(raw string) string {
	s := domain.SanitizeAudioKana(raw)
	switch s {
	case "は":
		return "ハ"
	case "へ":
		return "ヘ"
	default:
		return s
	}
}

func rubyToReading(jp, plainFallback string) string {
	if !strings.ContainsRune(jp, '[') {
		return plainFallback
	}
	segs := domain.ParseRuby(jp)
	return segmentsToReading(segs, plainFallback)
}

func segmentsToReading(segs []domain.RubySegment, fallback string) string {
	var b strings.Builder
	for _, seg := range segs {
		if seg.Reading != "" {
			b.WriteString(seg.Reading)
		} else {
			b.WriteString(seg.Text)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return fallback
	}
	return out
}

func grammarLicenseSource(src string) string {
	s := strings.ToLower(strings.TrimSpace(src))
	if s == "" || strings.Contains(s, "tatoeba") {
		return "tatoeba_cc_by"
	}
	return strings.ReplaceAll(s, " ", "_")
}

type loadedCourseSource struct {
	path   string
	parsed course.Import
}

type dedupBook struct {
	Book    string
	Lessons []course.FileLesson
}

func loadFilteredCourses(coursesDir, courseFile string, bookFilters []string, lessonFilter map[int]bool) ([]dedupBook, int, error) {
	var sources []loadedCourseSource

	if strings.TrimSpace(coursesDir) != "" {
		info, err := os.Stat(coursesDir)
		if err != nil {
			return nil, 0, fmt.Errorf("stat --courses-dir %s: %w", coursesDir, err)
		}
		if !info.IsDir() {
			return nil, 0, fmt.Errorf("--courses-dir %s is not a directory", coursesDir)
		}
		var dirFiles []string
		err = filepath.WalkDir(coursesDir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".json") {
				return nil
			}
			dirFiles = append(dirFiles, p)
			return nil
		})
		if err != nil {
			return nil, 0, fmt.Errorf("walk --courses-dir %s: %w", coursesDir, err)
		}
		slices.Sort(dirFiles)
		for _, p := range dirFiles {
			parsed, err := parseCourseFile(p)
			if err != nil {
				return nil, 0, err
			}
			sources = append(sources, loadedCourseSource{path: p, parsed: parsed})
		}
	}

	for _, p := range splitCSV(courseFile) {
		parsed, err := parseCourseFile(p)
		if err != nil {
			return nil, 0, err
		}
		sources = append(sources, loadedCourseSource{path: p, parsed: parsed})
	}

	// Whole-book files first, then partial lesson files so lesson overrides replace cleanly.
	slices.SortStableFunc(sources, func(a, b loadedCourseSource) int {
		if a.parsed.Partial != b.parsed.Partial {
			if !a.parsed.Partial {
				return -1
			}
			return 1
		}
		return 0
	})

	type lessonKey struct {
		book   string
		lesson int
	}
	byBook := make(map[string]map[int]course.FileLesson)
	seenLessons := make(map[lessonKey]bool)
	dedupCount := 0

	for _, src := range sources {
		if !matchesBookFilters(src.parsed.Book, src.path, bookFilters) {
			continue
		}
		lessonsMap := byBook[src.parsed.Book]
		if lessonsMap == nil {
			lessonsMap = make(map[int]course.FileLesson)
			byBook[src.parsed.Book] = lessonsMap
		}
		for _, l := range src.parsed.Lessons {
			key := lessonKey{book: src.parsed.Book, lesson: l.Lesson}
			if seenLessons[key] {
				dedupCount++
			}
			seenLessons[key] = true
			lessonsMap[l.Lesson] = l
		}
	}

	var books []dedupBook
	bookNames := make([]string, 0, len(byBook))
	for name := range byBook {
		bookNames = append(bookNames, name)
	}
	slices.Sort(bookNames)

	for _, name := range bookNames {
		lmap := byBook[name]
		var lessons []course.FileLesson
		for _, l := range lmap {
			if len(lessonFilter) > 0 && !lessonFilter[l.Lesson] {
				continue
			}
			lessons = append(lessons, l)
		}
		if len(lessons) == 0 {
			continue
		}
		slices.SortFunc(lessons, func(a, b course.FileLesson) int {
			return cmp.Compare(a.Lesson, b.Lesson)
		})
		books = append(books, dedupBook{Book: name, Lessons: lessons})
	}

	return books, dedupCount, nil
}

func parseCourseFile(path string) (course.Import, error) {
	f, err := os.Open(path)
	if err != nil {
		return course.Import{}, fmt.Errorf("open course file %s: %w", path, err)
	}
	defer f.Close()
	parsed, err := course.Parse(f, domain.JapaneseLessonRules)
	if err != nil {
		return course.Import{}, fmt.Errorf("parse course file %s: %w", path, err)
	}
	return parsed, nil
}

func matchesBookFilters(bookTitle, path string, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	normBook := normalizeBookTitle(bookTitle)
	for _, f := range filters {
		if strings.EqualFold(f, bookTitle) || strings.EqualFold(f, stem) || normalizeBookTitle(f) == normBook {
			return true
		}
	}
	return false
}

func normalizeBookTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '　' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToLower(strings.TrimSpace(s)))
}

func loadOverrides(path string) ([]OverrideRule, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read --overrides %s: %w", path, err)
	}
	var rules []OverrideRule
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rules); err != nil {
		return nil, fmt.Errorf("parse --overrides %s: %w", path, err)
	}
	for i, r := range rules {
		if strings.TrimSpace(r.ItemID) == "" && strings.TrimSpace(r.MatchKanji) == "" && strings.TrimSpace(r.MatchKana) == "" {
			return nil, fmt.Errorf("override entry %d in %s must specify item_id or match_kanji/match_kana", i, path)
		}
		if !validReviewStatus(r.ReviewStatus) {
			return nil, fmt.Errorf("override entry %d has invalid review_status %q", i, r.ReviewStatus)
		}
		if r.PitchDemo != nil {
			if strings.TrimSpace(r.PitchDemo.Text) == "" {
				return nil, fmt.Errorf("override entry %d pitch_demo.text must not be empty", i)
			}
			if !validReviewStatus(r.PitchDemo.ReviewStatus) {
				return nil, fmt.Errorf("override entry %d has invalid pitch_demo.review_status %q", i, r.PitchDemo.ReviewStatus)
			}
		}
	}
	return rules, nil
}

func applyOverrides(items map[string]PlanRecord, rules []OverrideRule) ([]PlanRecord, int, error) {
	baseKeys := make([]string, 0, len(items))
	for id := range items {
		baseKeys = append(baseKeys, id)
	}
	slices.Sort(baseKeys)

	var demos []PlanRecord
	applied := 0

	for _, rule := range rules {
		matchedIDs := findMatchingPlanIDs(items, baseKeys, rule)
		if len(matchedIDs) == 0 {
			continue
		}
		for _, id := range matchedIDs {
			rec := items[id]
			applied++
			if strings.TrimSpace(rule.TTSText) != "" {
				rec.TTSText = strings.TrimSpace(rule.TTSText)
			}
			if strings.TrimSpace(rule.KanaInput) != "" {
				rec.KanaInput = strings.TrimSpace(rule.KanaInput)
			}
			if rule.Accent != nil {
				a := *rule.Accent
				rec.Accent = &a
			}
			if len(rule.Pitch) > 0 {
				rec.Pitch = slices.Clone(rule.Pitch)
				if rec.PitchVariant == nil {
					pv := strconv.Itoa(rule.Pitch[0])
					rec.PitchVariant = &pv
				}
			}
			if strings.TrimSpace(rule.PitchVariant) != "" {
				pv := strings.TrimSpace(rule.PitchVariant)
				rec.PitchVariant = &pv
			}
			if len(rule.Adjustments) > 0 {
				rec.Adjustments = slices.Clone(rule.Adjustments)
			}
			if strings.TrimSpace(rule.ReviewStatus) != "" {
				rec.ReviewStatus = strings.TrimSpace(rule.ReviewStatus)
			}
			items[id] = rec

			if rule.PitchDemo != nil {
				if rec.Kind != "word" {
					return nil, 0, fmt.Errorf("pitch_demo override matched non-word item %q", id)
				}
				demo := buildPitchDemoRecord(rec, rule.PitchDemo)
				demos = append(demos, demo)
			}
		}
	}
	return demos, applied, nil
}

func findMatchingPlanIDs(items map[string]PlanRecord, sortedIDs []string, rule OverrideRule) []string {
	if targetID := strings.TrimSpace(rule.ItemID); targetID != "" {
		if _, ok := items[targetID]; ok {
			return []string{targetID}
		}
		return nil
	}
	wantKanji := strings.TrimSpace(rule.MatchKanji)
	wantKana := strings.TrimSpace(rule.MatchKana)
	var hits []string
	for _, id := range sortedIDs {
		rec := items[id]
		if rec.Kind != "word" {
			continue
		}
		if wantKanji != "" && rec.DisplayText != wantKanji {
			continue
		}
		if wantKana != "" && rec.Reading != wantKana {
			continue
		}
		hits = append(hits, id)
	}
	return hits
}

func buildPitchDemoRecord(parent PlanRecord, demo *PitchDemoOverride) PlanRecord {
	demoID := domain.AudioWordDemoID(parent.DisplayText, parent.Reading, parent.Pitch)
	text := strings.TrimSpace(demo.Text)
	rd := strings.TrimSpace(demo.Reading)
	if rd == "" {
		rd = text
	}
	tts := strings.TrimSpace(demo.TTSText)
	if tts == "" {
		tts = text
	}
	var pv *string
	if s := strings.TrimSpace(demo.PitchVariant); s != "" {
		pv = &s
	}
	var acc *int
	if demo.Accent != nil {
		v := *demo.Accent
		acc = &v
	}
	return PlanRecord{
		SchemaVersion: schemaVersion,
		ItemID:        demoID,
		Kind:          "word",
		TargetFile:    domain.AudioWordFile(demoID),
		TTSText:       tts,
		DisplayText:   text,
		Reading:       rd,
		Pitch:         slices.Clone(parent.Pitch),
		PitchVariant:  pv,
		TextSHA256:    domain.SHA256Hex(text),
		LicenseSource: parent.LicenseSource,
		KanaInput:     strings.TrimSpace(demo.KanaInput),
		Accent:        acc,
		Adjustments:   slices.Clone(demo.Adjustments),
		ReviewStatus:  strings.TrimSpace(demo.ReviewStatus),
	}
}

func loadOptionalBuildCache(path string) (*BuildCache, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &BuildCache{SchemaVersion: schemaVersion, Items: make(map[string]BuildCacheEntry)}, nil
		}
		return nil, fmt.Errorf("read build cache %s: %w", path, err)
	}
	var c BuildCache
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("parse build cache %s: %w", path, err)
	}
	if c.Items == nil {
		c.Items = make(map[string]BuildCacheEntry)
	}
	return &c, nil
}

func computePlanKey(rec PlanRecord) string {
	payload := struct {
		ItemID      string           `json:"item_id"`
		TTSText     string           `json:"tts_text"`
		KanaInput   string           `json:"kana_input"`
		Pitch       []int            `json:"pitch"`
		Accent      *int             `json:"accent"`
		Adjustments []MoraAdjustment `json:"adjustments"`
	}{
		ItemID:      rec.ItemID,
		TTSText:     rec.TTSText,
		KanaInput:   rec.KanaInput,
		Pitch:       rec.Pitch,
		Accent:      rec.Accent,
		Adjustments: rec.Adjustments,
	}
	b, _ := json.Marshal(payload)
	return domain.SHA256Hex(string(b))
}

func readPlanJSONL(path string) ([]PlanRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open plan %s: %w", path, err)
	}
	defer f.Close()

	var records []PlanRecord
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec PlanRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return nil, fmt.Errorf("parse plan %s line %d: %w", path, lineNo, err)
		}
		if rec.ItemID == "" || rec.TargetFile == "" || rec.TTSText == "" {
			return nil, fmt.Errorf("plan %s line %d missing required fields", path, lineNo)
		}
		records = append(records, rec)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read plan %s: %w", path, err)
	}
	return records, nil
}

func printPlanSummary(w io.Writer, s PlanSummary, dryRun bool) {
	prefix := "Plan summary"
	if dryRun {
		prefix = "Plan dry-run"
	}
	fmt.Fprintf(w, "%s: total=%d to_render=%d cache_hits=%d existing_manifest_hits=%d reused_from_catalog=%d deduplicated=%d overrides_applied=%d pitch_demos=%d\n",
		prefix, s.Total, s.ToRender, s.CacheHits, s.ExistingManifestHit, s.ReusedFromCatalog, s.Deduplicated, s.OverridesApplied, s.PitchDemosAdded)
	fmt.Fprintf(w, "  by_kind: kana=%d word=%d example=%d reading=%d counter=%d grammar=%d (course_words=%d course_examples=%d)\n",
		s.ByKind["kana"], s.ByKind["word"], s.ByKind["example"], s.ByKind["reading"], s.ByKind["counter"], s.ByKind["grammar"], s.CourseWords, s.CourseExamples)
}
