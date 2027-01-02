// Package drill asks questions about a course's words and sentences, and about any list
// of facts an app writes as data. It picks what to ask with a scheduler and builds the
// options. It knows no study language, screen or store.
package drill

import (
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// DailySentences is how many new sentences CoursePolicy starts a day, beside the
// learner's daily limit.
const DailySentences = 2

// CoursePolicy returns scheduling rules that suit any course: listening starts ten items a
// day, and a card missed on five days of a month rests for two weeks. Shadowing is rated by
// the learner and never rests. Learners can mark lesson words. Each call returns a new value, so
// an app can add its own kinds.
func CoursePolicy() study.Policy {
	return study.Policy{
		RolloutDirections: map[study.ItemKind]map[string]bool{
			KindSentence:   {SentenceListening: true},
			KindLessonWord: {LessonWordListening: true},
		},
		RolloutDailyStarts: 10,
		ExtraDailyStarts:   map[study.ItemKind]int{KindSentence: DailySentences, KindGrammar: DailyGrammar},
		MarkedKinds:        map[study.ItemKind]bool{KindLessonWord: true},
		SelfRatedKinds:     map[study.ItemKind]bool{KindShadow: true},
		Rest: study.RestRule{
			MissedDays: 5, Window: 30 * 24 * time.Hour, For: 14 * 24 * time.Hour,
			Never: map[study.ItemKind]bool{KindShadow: true},
		},
	}
}
