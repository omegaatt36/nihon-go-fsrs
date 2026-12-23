package webapp

import (
	"context"
	"log/slog"
	"strings"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// trackView is one training focus the learner can pick on the home screen: a
// JLPT level's words or one of their textbooks. Exactly one of Words and Course
// is set.
type trackView struct {
	// ID names the track in the learner's saved focus: the word set ("n5"),
	// "course:" and the course id, or "series:" and a textbook series' name.
	ID string
	// Aliases are older IDs that name this track too: a series' volumes.
	Aliases []string `json:",omitempty"`
	// Short is the selector's label; Title heads the track's card.
	Short  string
	Title  string
	Words  *wordPathView    `json:",omitempty"`
	Course *courseTrackView `json:",omitempty"`
}

// courseTrackView is a textbook series' progress at the lesson the learner
// reached in its current volume. Words the word list lacks count too, since
// they drill as the textbook's own words.
type courseTrackView struct {
	// ID, Lessons, CurrentLesson and LessonTitle describe the current volume.
	ID            int64
	Lessons       int
	CurrentLesson int
	LessonTitle   string
	// Volume is the current volume's number, 0 when it has none; Volumes
	// counts the series' volumes and VolumeTitle names the current one.
	Volume      int
	Volumes     int
	VolumeTitle string
	// Next is the lesson after the current one, in this volume or the next;
	// nil at the series' last lesson.
	Next *nextLessonView `json:",omitempty"`
	// LessonTotal, LessonLearned and LessonLearning count the current lesson's words.
	LessonTotal    int
	LessonLearned  int
	LessonLearning int
	// Total and Learned count the whole series' distinct words.
	Total   int
	Learned int
	// CanDo measures the current lesson's sentences and words in hand.
	CanDo course.LessonCanDo
	// Check is the current lesson's end-of-lesson check; nil when checks are off.
	Check *lessonCheckView `json:",omitempty"`
	// Today is the day's path through the current lesson; nil when the day
	// is not counted, as on a day the plan cannot load.
	Today []lessonStepView `json:",omitempty"`
}

// nextLessonView is the lesson a learner moves on to.
type nextLessonView struct {
	Course int64
	Lesson int
	Title  string
	Volume int
}

// trackLevels are always offered; a later level joins once the word path reaches it.
var trackLevels = []domain.WordSet{domain.SetN5, domain.SetN4}

// homeTracks lists the focuses offered on the home screen and the one to show
// when the learner has not picked any. Textbooks come first and the first of
// them is the default, since a learner who imported their own book studies
// from it; the JLPT levels follow as background word lists. Without a
// textbook the default is the word path's level, else the first track.
// A textbook's track carries the day's lesson path when day is set.
func (h *Handler) homeTracks(ctx context.Context, userID int64, p progress.Words, ok bool, path wordPathView, newLimit int, day *learningDay) ([]trackView, string) {
	tracks := h.courseTracks(ctx, userID, p, day)
	courses := len(tracks)
	if ok {
		levels := trackLevels
		if path.Show && !path.Done && !isTrackLevel(path.Set) {
			levels = append(append([]domain.WordSet{}, trackLevels...), domain.WordSet(path.Set))
		}
		for _, set := range levels {
			if len(h.vocabPoolKeys[set]) == 0 {
				continue
			}
			v := h.levelView(p, set, newLimit)
			tracks = append(tracks, trackView{ID: string(set), Short: set.Label(), Title: set.Label() + " 單字", Words: &v})
		}
	}
	if len(tracks) == 0 {
		return nil, ""
	}
	if courses > 0 {
		return tracks, tracks[0].ID
	}
	if path.Show && !path.Done {
		for _, t := range tracks {
			if t.ID == path.Set {
				return tracks, t.ID
			}
		}
	}
	return tracks, tracks[0].ID
}

func isTrackLevel(set string) bool {
	for _, s := range trackLevels {
		if string(s) == set {
			return true
		}
	}
	return false
}

// courseTracks lists one track per textbook series. A series of one volume
// keeps the course's own id; a longer one is named by its series, with each
// volume's course id as an alias so an older saved focus still finds it.
func (h *Handler) courseTracks(ctx context.Context, userID int64, p progress.Words, day *learningDay) []trackView {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load courses for home", "error", err)
		return nil
	}
	series := course.GroupSeries(courses)
	if len(series) == 0 {
		return nil
	}
	names := make([]string, len(series))
	for i, s := range series {
		names[i] = s.Name
	}
	shorts := courseShortLabels(names)
	rolePlay := h.aiAvailable(ctx, userID, domain.AIRolePlay)
	knowsSentence := h.learnedSentences(ctx, userID)
	var askable func(string) bool
	if h.lessonChecks != nil {
		askable = h.checkableWords(ctx, userID)
	}
	tracks := make([]trackView, 0, len(series))
	for i, s := range series {
		c := s.Current()
		v := courseTrack(s, p)
		v.CanDo = c.CanDo(v.CurrentLesson, domain.CourseEntryKey, p.IsLearned, knowsSentence)
		if askable != nil {
			v.Check = h.lessonCheckFor(c, v.CurrentLesson, askable, h.lessonChecksFor(ctx, userID, c.ID))
		}
		if day != nil {
			v.Today = h.lessonPath(c, v.CurrentLesson, day, rolePlay)
			if _, words := h.drill(domain.ItemVocab); words {
				v.Today = catchUpWords(v.Today, s, p, day)
			}
		}
		t := trackView{ID: progress.CourseTrackID(c.ID), Short: shorts[i], Title: c.Title, Course: &v}
		if len(s.Volumes) > 1 {
			t.ID, t.Title = progress.SeriesTrackID(s.Name), s.Name
			for _, vol := range s.Volumes {
				t.Aliases = append(t.Aliases, progress.CourseTrackID(vol.ID))
			}
		}
		tracks = append(tracks, t)
	}
	return tracks
}

// courseTrack counts a series' progress at the lesson reached in its current volume.
func courseTrack(s course.Series, p progress.Words) courseTrackView {
	c := s.Current()
	lesson := c.Reached()
	_, volume := course.SeriesOf(c)
	v := courseTrackView{
		ID: c.ID, Lessons: len(c.Lessons), CurrentLesson: lesson.Number, LessonTitle: lesson.Title,
		Volume: volume, Volumes: len(s.Volumes), VolumeTitle: c.Title,
	}
	lessonKeys := c.Keys(lesson.Number, true, domain.CourseEntryKey)
	v.LessonTotal = len(lessonKeys)
	v.LessonLearned, v.LessonLearning, _ = p.Count(lessonKeys)
	all := s.AllKeys(domain.CourseEntryKey)
	v.Total = len(all)
	v.Learned, _, _ = p.Count(all)
	if next, l, ok := s.Next(); ok {
		_, nextVolume := course.SeriesOf(next)
		v.Next = &nextLessonView{Course: next.ID, Lesson: l.Number, Title: l.Title, Volume: nextVolume}
	}
	return v
}

// courseShortLabels turns series names into selector labels. One series is
// just 我的課本; names that share a prefix lose it, so "初級日語 1" and
// "初級日語 2", two books the title reading could not join, become 第 1 冊
// and 第 2 冊.
func courseShortLabels(titles []string) []string {
	out := make([]string, len(titles))
	if len(titles) == 1 {
		out[0] = "我的課本"
		return out
	}
	prefix := commonPrefix(titles)
	for i, t := range titles {
		rest := strings.TrimSpace(strings.TrimPrefix(t, prefix))
		switch {
		case rest == "" || prefix == "":
			out[i] = t
		case isDigits(rest):
			out[i] = "第 " + rest + " 冊"
		default:
			out[i] = rest
		}
	}
	return out
}

// commonPrefix is the titles' shared start, cut back so it never splits a
// number: "書 10" and "書 11" share "書 ", not "書 1".
func commonPrefix(titles []string) string {
	if len(titles) == 0 {
		return ""
	}
	prefix := []rune(titles[0])
	for _, t := range titles[1:] {
		r := []rune(t)
		n := 0
		for n < len(prefix) && n < len(r) && prefix[n] == r[n] {
			n++
		}
		prefix = prefix[:n]
	}
	for len(prefix) > 0 && unicode.IsDigit(prefix[len(prefix)-1]) {
		prefix = prefix[:len(prefix)-1]
	}
	return string(prefix)
}

func isDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}
