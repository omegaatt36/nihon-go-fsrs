package webapp

import (
	"context"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// trackView is one training focus the learner can pick on the home screen: a
// JLPT level's words or one of their textbooks. Exactly one of Words and Course
// is set.
type trackView struct {
	// ID names the track in the learner's saved focus: the word set ("n5") or
	// "course:" and the course id.
	ID string
	// Short is the selector's label; Title heads the track's card.
	Short  string
	Title  string
	Words  *wordPathView    `json:",omitempty"`
	Course *courseTrackView `json:",omitempty"`
}

// courseTrackView is a textbook's progress at the lesson the learner reached.
// Words the word list lacks count too, since they drill as the textbook's own words.
type courseTrackView struct {
	ID            int64
	Lessons       int
	CurrentLesson int
	LessonTitle   string
	// LessonTotal, LessonLearned and LessonLearning count the current lesson's words.
	LessonTotal    int
	LessonLearned  int
	LessonLearning int
	// Total and Learned count the whole book's distinct words.
	Total   int
	Learned int
	// CanDo measures the current lesson's sentences and words in hand.
	CanDo domain.LessonCanDo
	// Today is the day's path through the current lesson; nil when the day
	// is not counted, as on a day the plan cannot load.
	Today []lessonStepView `json:",omitempty"`
}

// trackLevels are always offered; a later level joins once the word path reaches it.
var trackLevels = []domain.WordSet{domain.SetN5, domain.SetN4}

// homeTracks lists the focuses offered on the home screen and the one to show
// when the learner has not picked any. Textbooks come first and the first of
// them is the default, since a learner who imported their own book studies
// from it; the JLPT levels follow as background word lists. Without a
// textbook the default is the word path's level, else the first track.
// A textbook's track carries the day's lesson path when day is set.
func (h *Handler) homeTracks(ctx context.Context, userID int64, p wordProgress, ok bool, path wordPathView, newLimit int, day *learningDay) ([]trackView, string) {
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

func (h *Handler) courseTracks(ctx context.Context, userID int64, p wordProgress, day *learningDay) []trackView {
	if h.courses == nil {
		return nil
	}
	summaries, err := h.courses.Courses(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to list courses for home", "error", err)
		return nil
	}
	titles := make([]string, len(summaries))
	for i, s := range summaries {
		titles[i] = s.Title
	}
	shorts := courseShortLabels(titles)
	rolePlay := h.aiAvailable(userID, domain.AIRolePlay)
	knowsSentence := h.learnedSentences(ctx, userID)
	var tracks []trackView
	for i, s := range summaries {
		c, found, err := h.courses.Course(ctx, userID, s.ID)
		if err != nil {
			slog.WarnContext(ctx, "failed to load a course for home", "error", err, "course", s.ID)
			continue
		}
		if !found || len(c.Lessons) == 0 {
			continue
		}
		v := courseTrack(c, p)
		v.CanDo = c.CanDo(v.CurrentLesson, p.isLearned, knowsSentence)
		if day != nil {
			v.Today = h.lessonPath(c, v.CurrentLesson, day, rolePlay)
		}
		tracks = append(tracks, trackView{ID: "course:" + strconv.FormatInt(c.ID, 10), Short: shorts[i], Title: c.Title, Course: &v})
	}
	return tracks
}

// courseTrack counts a course's progress at its reached lesson.
func courseTrack(c domain.Course, p wordProgress) courseTrackView {
	lesson := reachedLesson(c)
	v := courseTrackView{ID: c.ID, Lessons: len(c.Lessons), CurrentLesson: lesson.Number, LessonTitle: lesson.Title}
	lessonKeys := c.CourseKeys(lesson.Number, true)
	v.LessonTotal = len(lessonKeys)
	v.LessonLearned, v.LessonLearning, _ = p.count(lessonKeys)
	all := c.CourseKeys(math.MaxInt, false)
	v.Total = len(all)
	v.Learned, _, _ = p.count(all)
	return v
}

// reachedLesson is the lesson the learner set, or the next lesson after it
// when that number has no lesson. c must have a lesson.
func reachedLesson(c domain.Course) domain.CourseLesson {
	for _, l := range c.Lessons {
		if l.Number >= c.CurrentLesson {
			return l
		}
	}
	return c.Lessons[len(c.Lessons)-1]
}

// courseShortLabels turns course titles into selector labels. One course is
// just 我的課本; volumes of one series lose their shared name, so
// "初級日語 1" and "初級日語 2" become 第 1 冊 and 第 2 冊.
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
