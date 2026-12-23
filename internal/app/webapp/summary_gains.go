package webapp

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// maxGainWords is how many newly learned words the summary names.
const maxGainWords = 5

// summaryGainsView is what a round added to the learner's progress.
type summaryGainsView struct {
	// Met counts items answered for the first time during the round.
	Met int
	// Learned counts words that reached review in every direction during the
	// round, and Words names the first of them.
	Learned int
	Words   []string
	// Tracks are the home focuses whose words the round moved on, so the
	// summary can show the one the learner studies.
	Tracks []trackGainView
}

// trackGainView is a home focus's word count now and how much of it the round added.
type trackGainView struct {
	// ID matches the home screen's trackView.ID.
	ID string
	// Lesson and Volume name a textbook's current lesson; Level names a word list.
	Lesson  int    `json:",omitempty"`
	Volume  int    `json:",omitempty"`
	Level   string `json:",omitempty"`
	Learned int
	Total   int
	Added   int
}

// maxRoundAge bounds how far back a summary looks, so a hand-edited start time
// cannot turn one summary into a scan of the whole history.
const maxRoundAge = 24 * time.Hour

// roundStart reads the round's start time from the summary form; ok is false
// when it is missing or out of range.
func roundStart(r *http.Request, now time.Time) (time.Time, bool) {
	since, err := time.Parse(time.RFC3339, r.PostFormValue("round_started"))
	if err != nil || since.After(now.Add(time.Minute)) || now.Sub(since) > maxRoundAge {
		return time.Time{}, false
	}
	return since, true
}

// summaryGains reports what the learner gained since the round began.
func (h *Handler) summaryGains(ctx context.Context, userID int64, since time.Time) (summaryGainsView, error) {
	var v summaryGainsView
	answers, err := h.scheduler.AnswersSince(ctx, userID, since)
	if err != nil {
		return v, fmt.Errorf("load the round's answers: %w", err)
	}
	type item struct {
		kind study.ItemKind
		key  string
	}
	met := make(map[item]struct{})
	for _, a := range answers {
		if a.IsNew && a.ItemKind != domain.ItemShadow {
			met[item{a.ItemKind, a.ItemKey}] = struct{}{}
		}
	}
	v.Met = len(met)

	learnedAt, err := h.scheduler.LearnedAt(ctx, userID, domain.ItemVocab)
	if err != nil {
		return v, fmt.Errorf("load when words were learned: %w", err)
	}
	var added []string
	for key, at := range learnedAt {
		if !at.Before(since) {
			added = append(added, key)
		}
	}
	slices.SortFunc(added, func(a, b string) int { return learnedAt[a].Compare(learnedAt[b]) })
	v.Learned = len(added)
	for _, key := range added[:min(len(added), maxGainWords)] {
		v.Words = append(v.Words, h.reviewLabel(domain.ItemVocab, key))
	}
	if len(added) > 0 {
		v.Tracks = h.trackGains(ctx, userID, added)
	}
	return v, nil
}

// trackGains counts, for each home focus, its words learned now and those of
// added among them.
func (h *Handler) trackGains(ctx context.Context, userID int64, added []string) []trackGainView {
	p, ok := h.loadWordProgress(ctx, userID)
	if !ok {
		return nil
	}
	fresh := make(map[string]struct{}, len(added))
	for _, key := range added {
		fresh[key] = struct{}{}
	}
	count := func(keys []string) (learned, gained int) {
		learned, _, _ = p.Count(keys)
		for _, key := range keys {
			if _, ok := fresh[key]; ok {
				gained++
			}
		}
		return learned, gained
	}

	var out []trackGainView
	if courses, err := h.loadCourses(ctx, userID); err == nil {
		for _, s := range course.GroupSeries(courses) {
			c := s.Current()
			lesson := c.Reached()
			keys := c.Keys(lesson.Number, true, domain.CourseEntryKey)
			learned, gained := count(keys)
			if gained == 0 {
				continue
			}
			_, volume := course.SeriesOf(c)
			id := progress.CourseTrackID(c.ID)
			if len(s.Volumes) > 1 {
				id = progress.SeriesTrackID(s.Name)
			}
			out = append(out, trackGainView{ID: id, Lesson: lesson.Number, Volume: volume, Learned: learned, Total: len(keys), Added: gained})
		}
	}
	for _, set := range trackLevels {
		keys := h.vocabPoolKeys[set]
		learned, gained := count(keys)
		if gained > 0 {
			out = append(out, trackGainView{ID: string(set), Level: set.Label(), Learned: learned, Total: len(keys), Added: gained})
		}
	}
	return out
}
