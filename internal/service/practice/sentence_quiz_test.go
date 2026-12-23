package practice

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func testCourseSentences() []domain.CourseSentence {
	return []domain.CourseSentence{
		{Target: "私は学生です。", Meaning: "我是學生。", Course: 1, Lesson: 1},
		{Target: "私は学生ではありません。", Meaning: "我不是學生。", Course: 1, Lesson: 1},
		{Target: "私は学生ですか。", Meaning: "我是學生嗎？", Course: 1, Lesson: 1},
		{Target: "陳さんは先生です。", Meaning: "陳先生是老師。", Course: 1, Lesson: 1},
		{Target: "私は学生です", Meaning: "同一句換個標點。", Course: 1, Lesson: 1},
		{Target: "わたしはがくせいです。", Meaning: "我是學生。", Course: 1, Lesson: 1},
		{Target: "これは本です。", Meaning: "這是書。", Course: 1, Lesson: 2},
		{Target: "それは辞書です。", Meaning: "那是字典。", Course: 1, Lesson: 2},
		{Target: "あれは雑誌です。", Meaning: "那是雜誌。", Course: 1, Lesson: 3},
		{Target: "私は学生でした。", Meaning: "我以前是學生。", Course: 2, Lesson: 1},
	}
}

func TestGenerateSentenceOptions(t *testing.T) {
	course := testCourseSentences()
	answer := course[0]
	for range 100 {
		q, ok := GenerateSentence(answer, course)
		if !ok {
			t.Fatal("no question")
		}
		if q.Prompt != answer.Meaning || q.Answer != answer.Target {
			t.Fatalf("prompt %q answer %q, want the translation and the sentence", q.Prompt, q.Answer)
		}
		if len(q.Options) != optionCount || !slices.Contains(q.Options, answer.Target) {
			t.Fatalf("options %v, want four including the answer", q.Options)
		}
		for _, o := range q.Options {
			// Same translation (わたしはがくせいです), same words (no 。), or another course.
			if o == "わたしはがくせいです。" || o == "私は学生です" || o == "私は学生でした。" {
				t.Fatalf("options %v include %q, which is not a fair distractor", q.Options, o)
			}
			// Lesson 1 has three fair distractors, so later lessons stay out.
			if o == "これは本です。" || o == "それは辞書です。" || o == "あれは雑誌です。" {
				t.Fatalf("options %v reach past the answer's lesson", q.Options)
			}
		}
	}
}

func TestGenerateSentenceWidensToLaterLessons(t *testing.T) {
	course := testCourseSentences()
	q, ok := GenerateSentence(course[6], course[6:9])
	if ok {
		t.Fatalf("question %v from two other sentences, want none", q)
	}
	q, ok = GenerateSentence(course[6], course[:9])
	if !ok || len(q.Options) != optionCount {
		t.Fatalf("question %v ok=%v, want one from the earlier lesson", q, ok)
	}
	q, ok = GenerateSentence(course[0], append([]domain.CourseSentence{course[0]}, course[6:9]...))
	if !ok || !slices.Contains(q.Options, "あれは雑誌です。") {
		t.Fatalf("question %v ok=%v, want later lessons used when earlier ones run out", q, ok)
	}
}

func TestBigramSimilarity(t *testing.T) {
	if s := bigramSimilarity("私は学生です", "私は学生です"); s != 1 {
		t.Errorf("same text = %v, want 1", s)
	}
	near := bigramSimilarity("私は学生です", "私は学生ではありません")
	far := bigramSimilarity("私は学生です", "あれは雑誌")
	if near <= far {
		t.Errorf("near %v <= far %v", near, far)
	}
	if s := bigramSimilarity("あ", "あい"); s != 0 {
		t.Errorf("one rune = %v, want 0", s)
	}
}

func TestGenerateSentenceOffersTheLearnersMistake(t *testing.T) {
	correction := domain.Correction{Said: "私が学生です。", Target: "私は学生です。", Meaning: "我是學生喔。"}.Sentence()
	tests := []struct {
		name   string
		answer domain.CourseSentence
		pool   []domain.CourseSentence
		ok     bool
	}{
		{"borrows from any course", correction, testCourseSentences(), true},
		{"mistake alone is not enough", correction, testCourseSentences()[6:7], false},
		{"mistake equal to the answer is dropped", domain.CourseSentence{Target: "はい。", Meaning: "是。", Wrong: "はい"}, testCourseSentences()[6:8], false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, ok := GenerateSentence(tt.answer, tt.pool)
			if ok != tt.ok {
				t.Fatalf("question %v ok=%v, want ok=%v", q, ok, tt.ok)
			}
			if ok && (!slices.Contains(q.Options, tt.answer.Wrong) || !slices.Contains(q.Options, tt.answer.Target) || len(q.Options) != optionCount) {
				t.Errorf("options %v, want the answer and the learner's mistake", q.Options)
			}
		})
	}
}

func TestGenerateListeningOptions(t *testing.T) {
	course := append(testCourseSentences(), domain.CourseSentence{Target: "私が学生です。", Meaning: "我不是學生", Course: 1, Lesson: 1})
	answer := course[0]
	for range 100 {
		q, ok := GenerateListening(answer, course)
		if !ok {
			t.Fatal("no question")
		}
		if q.Prompt != answer.Target || q.Answer != answer.Meaning {
			t.Fatalf("prompt %q answer %q, want the sentence and its translation", q.Prompt, q.Answer)
		}
		if len(q.Options) != optionCount || !slices.Contains(q.Options, answer.Meaning) {
			t.Fatalf("options %v, want four including the answer", q.Options)
		}
		seen := map[string]bool{}
		for _, o := range q.Options {
			if core := sentenceCore(o); seen[core] {
				t.Fatalf("options %v offer one meaning twice", q.Options)
			} else {
				seen[core] = true
			}
			if o == "同一句換個標點。" || o == "我以前是學生。" {
				t.Fatalf("options %v include %q, which is the same sentence or another course's", q.Options, o)
			}
		}
	}
}

func TestGenerateListeningLeavesOutTheLearnersMistake(t *testing.T) {
	correction := domain.CourseSentence{Target: "コーヒーをください。", Meaning: "請給我咖啡。", Wrong: "コーヒーがください。"}
	q, ok := GenerateListening(correction, testCourseSentences())
	if !ok || slices.Contains(q.Options, correction.Wrong) {
		t.Errorf("options %v ok=%v, want translations only", q.Options, ok)
	}
	if _, ok := GenerateListening(correction, testCourseSentences()[:2]); ok {
		t.Error("a question from two other sentences, want none")
	}
}

func TestListeningPickerKeepsToLearnedSentences(t *testing.T) {
	pool := testCourseSentences()
	readErr := errors.New("database closed")
	key := pool[3].ItemKey()
	tests := []struct {
		name    string
		repo    *stubProgressRepository
		want    int
		wantErr error
	}{
		{"nothing learned yet", &stubProgressRepository{}, -1, nil},
		{"one learned sentence", &stubProgressRepository{
			learnedIn:  map[string]struct{}{key: {}},
			introduced: map[string]struct{}{key: {}},
			plan:       study.DailyPlan{Timezone: "UTC"},
		}, 3, nil},
		{"failed read", &stubProgressRepository{learnedInErr: readErr}, -1, readErr},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewScheduler(tt.repo).ListeningPicker(t.Context(), 1, time.Now())(pool)
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("picked %d, %v; want %d, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
	if got, err := (*Scheduler)(nil).ListeningPicker(t.Context(), 1, time.Now())(pool); got != -1 || err != nil {
		t.Errorf("without a database picked %d, %v; want nothing to play", got, err)
	}
}
