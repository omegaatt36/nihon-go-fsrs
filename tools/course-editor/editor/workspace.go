// Package editor holds the pure-Go workspace state, file I/O and live
// validation for the course editor, independent of the UI toolkit.
package editor

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

// Workspace tracks one editable textbook course file and its optional paired
// grammar rule file.
type Workspace struct {
	CoursePath   string
	ImportOnly   bool
	GrammarPath  string
	Book         course.File
	Grammar      course.GrammarBookFile
	DirtyCourse  bool
	DirtyGrammar bool
}

// LoadCourseFile preserves whether the source needs conversion to a whole book.
func LoadCourseFile(path string) (course.Import, error) {
	f, err := os.Open(path)
	if err != nil {
		return course.Import{}, err
	}
	defer f.Close()
	return course.Parse(f, jpcourse.LessonRules)
}

func (w *Workspace) SetCourse(path string, in course.Import) {
	w.CoursePath = path
	w.ImportOnly = in.Partial || !strings.EqualFold(filepath.Ext(path), ".json")
	w.Book = course.File{Book: in.Book, Series: in.Series, Volume: in.Volume, Lessons: in.Lessons}
	w.DirtyCourse = false
}

// Snapshot detaches every mutable slice before the UI releases its lock.
func (w *Workspace) Snapshot() Workspace {
	out := *w
	out.Book.Lessons = slices.Clone(w.Book.Lessons)
	for i := range out.Book.Lessons {
		l := &out.Book.Lessons[i]
		l.Words = slices.Clone(l.Words)
		l.Examples = slices.Clone(l.Examples)
		l.Dialogue = slices.Clone(l.Dialogue)
		l.VerbForms = slices.Clone(l.VerbForms)
		l.AdjectiveForms = slices.Clone(l.AdjectiveForms)
	}
	out.Grammar.Points = slices.Clone(w.Grammar.Points)
	for i := range out.Grammar.Points {
		p := &out.Grammar.Points[i]
		p.Options = slices.Clone(p.Options)
		p.Blanks = slices.Clone(p.Blanks)
		p.Alike = slices.Clone(p.Alike)
		for j := range p.Alike {
			p.Alike[j] = slices.Clone(p.Alike[j])
		}
	}
	return out
}

// File operations are serialized, but edits may continue during a save.
func (w *Workspace) CourseSaved(path string, book course.File) {
	w.CoursePath = path
	w.ImportOnly = false
	w.DirtyCourse = !reflect.DeepEqual(w.Book, book)
}

func (w *Workspace) GrammarSaved(path string, grammar course.GrammarBookFile) {
	w.GrammarPath = path
	w.DirtyGrammar = !reflect.DeepEqual(w.Grammar, grammar)
}

func sameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	i, err := os.Stat(a)
	if err != nil {
		return false
	}
	j, err := os.Stat(b)
	return err == nil && os.SameFile(i, j)
}

// WriteCourse writes a snapshot while protecting its import source and paired file.
func (ws *Workspace) WriteCourse(path string) error {
	if ws.ImportOnly && sameFile(path, ws.CoursePath) {
		return fmt.Errorf("choose a new JSON file to preserve the import source")
	}
	if sameFile(path, ws.GrammarPath) {
		return fmt.Errorf("course and grammar need different files")
	}
	return SaveCourseFile(path, ws.Book)
}

// WriteGrammar protects both the original import and its new destination.
func (ws *Workspace) WriteGrammar(path, savedCoursePath string) error {
	if sameFile(path, ws.CoursePath) || sameFile(path, savedCoursePath) {
		return fmt.Errorf("course and grammar need different files")
	}
	return SaveGrammarFile(path, ws.Grammar)
}

// MarshalJSONPretty encodes v with 2-space indentation without HTML escaping so
// Japanese text, quotes and regex operators stay readable in diffs.
func MarshalJSONPretty(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SaveCourseFile validates book with course.Parse and jpcourse.LessonRules,
// then writes formatted JSON atomically via a temporary file in the same dir.
func SaveCourseFile(path string, book course.File) error {
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return fmt.Errorf("choose a .json destination")
	}
	data, err := MarshalJSONPretty(book)
	if err != nil {
		return err
	}
	if _, err := course.Parse(bytes.NewReader(data), jpcourse.LessonRules); err != nil {
		return fmt.Errorf("course validation failed before save: %w", err)
	}
	return writeFileAtomic(path, data)
}

// LoadGrammarFile strictly parses a grammar book JSON file.
func LoadGrammarFile(path string) (course.GrammarBookFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return course.GrammarBookFile{}, err
	}
	defer f.Close()
	// The data pack loader uses encoding/json directly and rejects a BOM.
	r := bufio.NewReader(f)
	if prefix, _ := r.Peek(3); string(prefix) == "\ufeff" {
		return course.GrammarBookFile{}, fmt.Errorf("grammar JSON must be UTF-8 without a BOM")
	}
	return course.ParseGrammarFile(r)
}

// SaveGrammarFile writes formatted grammar JSON atomically after checking that
// the serialized document round-trips through ParseGrammarFile.
func SaveGrammarFile(path string, g course.GrammarBookFile) error {
	data, err := MarshalJSONPretty(g)
	if err != nil {
		return err
	}
	if _, err := course.ParseGrammarFile(bytes.NewReader(data)); err != nil {
		return fmt.Errorf("grammar validation failed before save: %w", err)
	}
	return writeFileAtomic(path, data)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".course-editor-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	} else if !os.IsNotExist(err) {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// NewTemplateWorkspace returns an original synthetic starter course and
// matching grammar rule kept only in memory.
func NewTemplateWorkspace() *Workspace {
	return &Workspace{
		Book: course.File{
			Book:   "Original Sample Notes 1",
			Series: "Original Sample Notes",
			Volume: 1,
			Lessons: []course.FileLesson{
				{
					Lesson:    1,
					Title:     "駅で切符を買う",
					VerbForms: []string{"masu"},
					Words: []course.FileWord{
						{Target: "駅", Reading: "えき", Meaning: "車站", POS: "名詞"},
						{Target: "切符", Reading: "きっぷ", Meaning: "車票", POS: "名詞"},
						{Target: "電車", Reading: "でんしゃ", Meaning: "電車", POS: "名詞"},
						{Target: "買う", Reading: "かう", Meaning: "買", POS: "動詞I"},
					},
					Examples: []course.FileExample{
						{Target: "私は駅で切符を買います。", Meaning: "我在車站買車票。"},
						{Target: "友だちは駅で電車を見ます。", Meaning: "朋友在車站看電車。"},
						{Target: "私は本屋で本を買います。", Meaning: "我在書店買書。"},
						{Target: "電車は九時に駅へ来ます。", Meaning: "電車九點會到車站。"},
					},
					Dialogue: []course.FileLine{
						{Speaker: "佐藤", Target: "すみません、駅はどこですか。", Meaning: "不好意思，車站在哪裡？"},
						{Speaker: "リン", Target: "この道をまっすぐ行くと右にあります。", Meaning: "沿著這條路直走就在右邊。"},
						{Speaker: "佐藤", Target: "ありがとうございます。切符を買ってきます。", Meaning: "謝謝你，我去買張車票。"},
					},
				},
			},
		},
		Grammar: course.GrammarBookFile{
			Book: "Original Sample Notes 1",
			Points: []course.GrammarPointDef{
				{
					Key:     "sample-notes-l01-de",
					Lesson:  1,
					Title:   "場所助詞「で」",
					Pattern: "場所 + で + V",
					Note:    "表示動作發生的地點。",
					Blanks:  []string{`(?:駅|本屋)(で)`},
					Options: []string{"で", "に", "を", "へ"},
				},
			},
		},
	}
}

// AddLesson appends a new lesson numbered one above the current maximum.
func (w *Workspace) AddLesson() int {
	nextNum := 1
	for _, l := range w.Book.Lessons {
		if l.Lesson >= nextNum {
			nextNum = l.Lesson + 1
		}
	}
	w.Book.Lessons = append(w.Book.Lessons, course.FileLesson{
		Lesson: nextNum,
		Title:  fmt.Sprintf("第 %d 課", nextNum),
	})
	w.DirtyCourse = true
	return len(w.Book.Lessons) - 1
}

// DeleteLesson removes the lesson at idx if valid.
func (w *Workspace) DeleteLesson(idx int) bool {
	if idx < 0 || idx >= len(w.Book.Lessons) {
		return false
	}
	w.Book.Lessons = slices.Delete(w.Book.Lessons, idx, idx+1)
	w.DirtyCourse = true
	return true
}

// AddWord appends a blank word entry to the lesson at lessonIdx.
func (w *Workspace) AddWord(lessonIdx int) int {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) {
		return -1
	}
	l := &w.Book.Lessons[lessonIdx]
	pos := "名詞"
	if n := len(l.Words); n > 0 {
		if prev := strings.TrimSpace(l.Words[n-1].POS); prev != "" {
			pos = prev
		}
	}
	l.Words = append(l.Words, course.FileWord{POS: pos})
	w.DirtyCourse = true
	return len(l.Words) - 1
}

// DeleteWord removes a word entry from the lesson at lessonIdx.
func (w *Workspace) DeleteWord(lessonIdx, wordIdx int) bool {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) {
		return false
	}
	l := &w.Book.Lessons[lessonIdx]
	if wordIdx < 0 || wordIdx >= len(l.Words) {
		return false
	}
	l.Words = slices.Delete(l.Words, wordIdx, wordIdx+1)
	w.DirtyCourse = true
	return true
}

// AddExample appends a blank example sentence to the lesson at lessonIdx.
func (w *Workspace) AddExample(lessonIdx int) int {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) {
		return -1
	}
	l := &w.Book.Lessons[lessonIdx]
	l.Examples = append(l.Examples, course.FileExample{})
	w.DirtyCourse = true
	return len(l.Examples) - 1
}

// DeleteExample removes an example sentence from the lesson at lessonIdx.
func (w *Workspace) DeleteExample(lessonIdx, exIdx int) bool {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) {
		return false
	}
	l := &w.Book.Lessons[lessonIdx]
	if exIdx < 0 || exIdx >= len(l.Examples) {
		return false
	}
	l.Examples = slices.Delete(l.Examples, exIdx, exIdx+1)
	w.DirtyCourse = true
	return true
}

// AddDialogueLine appends a blank dialogue line to the lesson at lessonIdx.
func (w *Workspace) AddDialogueLine(lessonIdx int) int {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) {
		return -1
	}
	l := &w.Book.Lessons[lessonIdx]
	speaker := ""
	if n := len(l.Dialogue); n >= 2 {
		last := strings.TrimSpace(l.Dialogue[n-1].Speaker)
		prev := strings.TrimSpace(l.Dialogue[n-2].Speaker)
		if prev != "" && last != "" && prev != last {
			speaker = prev
		}
	}
	l.Dialogue = append(l.Dialogue, course.FileLine{Speaker: speaker})
	w.DirtyCourse = true
	return len(l.Dialogue) - 1
}

// DeleteDialogueLine removes a dialogue line from the lesson at lessonIdx.
func (w *Workspace) DeleteDialogueLine(lessonIdx, lineIdx int) bool {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) {
		return false
	}
	l := &w.Book.Lessons[lessonIdx]
	if lineIdx < 0 || lineIdx >= len(l.Dialogue) {
		return false
	}
	l.Dialogue = slices.Delete(l.Dialogue, lineIdx, lineIdx+1)
	w.DirtyCourse = true
	return true
}

// MoveDialogueLine shifts lineIdx by delta (-1 or +1) within the lesson.
func (w *Workspace) MoveDialogueLine(lessonIdx, lineIdx, delta int) (int, bool) {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) {
		return lineIdx, false
	}
	lines := w.Book.Lessons[lessonIdx].Dialogue
	target := lineIdx + delta
	if lineIdx < 0 || lineIdx >= len(lines) || target < 0 || target >= len(lines) {
		return lineIdx, false
	}
	lines[lineIdx], lines[target] = lines[target], lines[lineIdx]
	w.DirtyCourse = true
	return target, true
}

// AddGrammarPoint appends a starter grammar rule for lessonNum.
func (w *Workspace) AddGrammarPoint(lessonNum int) int {
	if strings.TrimSpace(w.Grammar.Book) == "" {
		w.Grammar.Book = w.Book.Book
	}
	var key string
	for idx := len(w.Grammar.Points) + 1; ; idx++ {
		key = fmt.Sprintf("%s-l%02d-point-%d", course.NormalizeBookTitle(w.Grammar.Book), lessonNum, idx)
		if !slices.ContainsFunc(w.Grammar.Points, func(p course.GrammarPointDef) bool { return p.Key == key }) {
			break
		}
	}
	w.Grammar.Points = append(w.Grammar.Points, course.GrammarPointDef{
		Key:     key,
		Lesson:  lessonNum,
		Title:   "新文法",
		Options: []string{"", "", "", ""},
	})
	w.DirtyGrammar = true
	return len(w.Grammar.Points) - 1
}

// DeleteGrammarPoint removes the grammar point at pointIdx.
func (w *Workspace) DeleteGrammarPoint(pointIdx int) bool {
	if pointIdx < 0 || pointIdx >= len(w.Grammar.Points) {
		return false
	}
	w.Grammar.Points = slices.Delete(w.Grammar.Points, pointIdx, pointIdx+1)
	w.DirtyGrammar = true
	return true
}

// ToggleVerbForm adds or removes form from the lesson's verb_forms, keeping
// teaching order.
func (w *Workspace) ToggleVerbForm(lessonIdx int, form string) bool {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) || !jpcourse.ValidVerbForm(form) {
		return false
	}
	l := &w.Book.Lessons[lessonIdx]
	l.VerbForms = toggleForm(l.VerbForms, form, jpcourse.VerbForms)
	w.DirtyCourse = true
	return true
}

// ToggleAdjForm adds or removes form from the lesson's adjective_forms, keeping
// teaching order.
func (w *Workspace) ToggleAdjForm(lessonIdx int, form string) bool {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) || !jpcourse.ValidAdjForm(form) {
		return false
	}
	l := &w.Book.Lessons[lessonIdx]
	l.AdjectiveForms = toggleForm(l.AdjectiveForms, form, jpcourse.AdjForms)
	w.DirtyCourse = true
	return true
}

func toggleForm(current []string, form string, order []string) []string {
	has := slices.Contains(current, form)
	var out []string
	for _, candidate := range order {
		if candidate == form {
			if !has {
				out = append(out, candidate)
			}
			continue
		}
		if slices.Contains(current, candidate) {
			out = append(out, candidate)
		}
	}
	return out
}
