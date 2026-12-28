package editor

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

var ErrChangedOnDisk = errors.New("changed on disk since it was opened")

const maxLessonNumber = 9999

type digest [sha256.Size]byte

type Workspace struct {
	CoursePath    string
	ImportOnly    bool
	GrammarPath   string
	Book          course.File
	Grammar       course.GrammarBookFile
	DirtyCourse   bool
	DirtyGrammar  bool
	importedFrom  string
	courseOnDisk  digest
	grammarOnDisk digest
}

func LoadCourseFile(path string) (course.Import, error) {
	in, _, err := readCourseFile(path)
	return in, err
}

func readCourseFile(path string) (course.Import, digest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return course.Import{}, digest{}, err
	}
	in, err := course.Parse(bytes.NewReader(data), jpcourse.LessonRules)
	return in, sha256.Sum256(data), err
}

func (w *Workspace) OpenCourse(path string) error {
	in, sum, err := readCourseFile(path)
	if err != nil {
		return err
	}
	w.CoursePath = path
	w.ImportOnly = in.Partial || !strings.EqualFold(filepath.Ext(path), ".json")
	w.Book = course.File{Book: in.Book, Series: in.Series, Volume: in.Volume, Lessons: in.Lessons}
	w.DirtyCourse = false
	w.courseOnDisk = sum
	return nil
}

func (w *Workspace) OpenGrammar(path string) error {
	g, sum, err := readGrammarFile(path)
	if err != nil {
		return err
	}
	w.GrammarPath = path
	w.Grammar = g
	w.DirtyGrammar = false
	w.grammarOnDisk = sum
	return nil
}

func (w *Workspace) GrammarBelongsTo(book string) bool {
	return (w.GrammarPath != "" || w.DirtyGrammar) &&
		course.NormalizeBookTitle(w.Grammar.Book) == course.NormalizeBookTitle(book)
}

func (w *Workspace) KeepGrammar(from *Workspace) {
	w.GrammarPath, w.Grammar, w.DirtyGrammar = from.GrammarPath, from.Grammar, from.DirtyGrammar
	w.grammarOnDisk = from.grammarOnDisk
}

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

func (w *Workspace) CourseSaved(saved *Workspace) {
	w.CoursePath, w.importedFrom = saved.CoursePath, saved.importedFrom
	w.ImportOnly = false
	w.DirtyCourse = !reflect.DeepEqual(w.Book, saved.Book)
	w.courseOnDisk = saved.courseOnDisk
}

func (w *Workspace) GrammarSaved(saved *Workspace) {
	w.GrammarPath = saved.GrammarPath
	w.DirtyGrammar = !reflect.DeepEqual(w.Grammar, saved.Grammar)
	w.grammarOnDisk = saved.grammarOnDisk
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

func changedOnDisk(path, opened string, sum digest) error {
	if sum == (digest{}) || !sameFile(path, opened) {
		return nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if sha256.Sum256(data) != sum {
		return fmt.Errorf("%s %w", filepath.Base(path), ErrChangedOnDisk)
	}
	return nil
}

func (ws *Workspace) WriteCourse(path string, overwrite bool) error {
	if ws.ImportOnly && sameFile(path, ws.CoursePath) {
		return fmt.Errorf("choose a new JSON file to preserve the import source")
	}
	if sameFile(path, ws.GrammarPath) {
		return fmt.Errorf("course and grammar need different files")
	}
	if !overwrite {
		if err := changedOnDisk(path, ws.CoursePath, ws.courseOnDisk); err != nil {
			return err
		}
	}
	data, err := encodeCourse(path, ws.Book)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, data); err != nil {
		return err
	}
	if ws.ImportOnly {
		ws.importedFrom = ws.CoursePath
	}
	ws.CoursePath, ws.ImportOnly, ws.courseOnDisk = path, false, sha256.Sum256(data)
	return nil
}

func (ws *Workspace) WriteGrammar(path string, overwrite bool) error {
	if sameFile(path, ws.CoursePath) || sameFile(path, ws.importedFrom) {
		return fmt.Errorf("course and grammar need different files")
	}
	if !overwrite {
		if err := changedOnDisk(path, ws.GrammarPath, ws.grammarOnDisk); err != nil {
			return err
		}
	}
	data, err := encodeGrammar(ws.Grammar)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, data); err != nil {
		return err
	}
	ws.GrammarPath, ws.grammarOnDisk = path, sha256.Sum256(data)
	return nil
}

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

func SaveCourseFile(path string, book course.File) error {
	data, err := encodeCourse(path, book)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

func encodeCourse(path string, book course.File) ([]byte, error) {
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return nil, fmt.Errorf("choose a .json destination")
	}
	book.Lessons = slices.Clone(book.Lessons)
	for i := range book.Lessons {
		l := &book.Lessons[i]
		if l.Words == nil {
			l.Words = []course.FileWord{}
		}
		if l.Examples == nil {
			l.Examples = []course.FileExample{}
		}
	}
	data, err := MarshalJSONPretty(book)
	if err != nil {
		return nil, err
	}
	if _, err := course.Parse(bytes.NewReader(data), jpcourse.LessonRules); err != nil {
		return nil, fmt.Errorf("course validation failed before save: %w", err)
	}
	return data, nil
}

func LoadGrammarFile(path string) (course.GrammarBookFile, error) {
	g, _, err := readGrammarFile(path)
	return g, err
}

func readGrammarFile(path string) (course.GrammarBookFile, digest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return course.GrammarBookFile{}, digest{}, err
	}
	if bytes.HasPrefix(data, []byte("\ufeff")) {
		return course.GrammarBookFile{}, digest{}, fmt.Errorf("grammar JSON must be UTF-8 without a BOM")
	}
	g, err := course.ParseGrammarFile(bytes.NewReader(data))
	return g, sha256.Sum256(data), err
}

func SaveGrammarFile(path string, g course.GrammarBookFile) error {
	data, err := encodeGrammar(g)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

func encodeGrammar(g course.GrammarBookFile) ([]byte, error) {
	data, err := MarshalJSONPretty(g)
	if err != nil {
		return nil, err
	}
	parsed, err := course.ParseGrammarFile(bytes.NewReader(data))
	if err == nil {
		_, err = course.NewGrammarCatalog(parsed)
	}
	if err != nil {
		return nil, fmt.Errorf("grammar validation failed before save: %w", err)
	}
	return data, nil
}

func writeFileAtomic(path string, data []byte) error {
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
	}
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

func (w *Workspace) RenumberLesson(idx, number int) error {
	if idx < 0 || idx >= len(w.Book.Lessons) || w.Book.Lessons[idx].Lesson == number {
		return nil
	}
	if number < 1 || number > maxLessonNumber {
		return fmt.Errorf("lesson numbers run from 1 to %d", maxLessonNumber)
	}
	if slices.ContainsFunc(w.Book.Lessons, func(l course.FileLesson) bool { return l.Lesson == number }) {
		return fmt.Errorf("lesson %d already exists", number)
	}
	old := w.Book.Lessons[idx].Lesson
	w.Book.Lessons[idx].Lesson = number
	w.DirtyCourse = true
	for i := range w.Grammar.Points {
		if w.Grammar.Points[i].Lesson == old {
			w.MoveGrammarPoint(i, number)
		}
	}
	return nil
}

func (w *Workspace) DeleteLesson(idx int) bool {
	if idx < 0 || idx >= len(w.Book.Lessons) {
		return false
	}
	number := w.Book.Lessons[idx].Lesson
	w.Book.Lessons = slices.Delete(w.Book.Lessons, idx, idx+1)
	w.DirtyCourse = true
	if count := w.GrammarPointsIn(number); count > 0 {
		w.Grammar.Points = slices.DeleteFunc(w.Grammar.Points, func(p course.GrammarPointDef) bool { return p.Lesson == number })
		w.DirtyGrammar = true
	}
	return true
}

func (w *Workspace) GrammarPointsIn(lesson int) int {
	count := 0
	for _, p := range w.Grammar.Points {
		if p.Lesson == lesson {
			count++
		}
	}
	return count
}

func (w *Workspace) MoveGrammarPoint(pointIdx, lesson int) bool {
	if pointIdx < 0 || pointIdx >= len(w.Grammar.Points) || w.Grammar.Points[pointIdx].Lesson == lesson {
		return false
	}
	w.Grammar.Points[pointIdx].Lesson = lesson
	w.DirtyGrammar = true
	return true
}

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

func (w *Workspace) AddExample(lessonIdx int) int {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) {
		return -1
	}
	l := &w.Book.Lessons[lessonIdx]
	l.Examples = append(l.Examples, course.FileExample{})
	w.DirtyCourse = true
	return len(l.Examples) - 1
}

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

func (w *Workspace) DeleteGrammarPoint(pointIdx int) bool {
	if pointIdx < 0 || pointIdx >= len(w.Grammar.Points) {
		return false
	}
	w.Grammar.Points = slices.Delete(w.Grammar.Points, pointIdx, pointIdx+1)
	w.DirtyGrammar = true
	return true
}

func (w *Workspace) ToggleVerbForm(lessonIdx int, form string) bool {
	if lessonIdx < 0 || lessonIdx >= len(w.Book.Lessons) || !jpcourse.ValidVerbForm(form) {
		return false
	}
	l := &w.Book.Lessons[lessonIdx]
	l.VerbForms = toggleForm(l.VerbForms, form, jpcourse.VerbForms)
	w.DirtyCourse = true
	return true
}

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
