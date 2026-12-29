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

type trackView struct {
	ID      string
	Aliases []string `json:",omitempty"`
	Short   string
	Title   string
	Words   *wordPathView    `json:",omitempty"`
	Course  *courseTrackView `json:",omitempty"`
}

type courseTrackView struct {
	ID             int64
	Lessons        int
	CurrentLesson  int
	LessonTitle    string
	Volume         int
	Volumes        int
	VolumeTitle    string
	Next           *nextLessonView `json:",omitempty"`
	LessonTotal    int
	LessonLearned  int
	LessonLearning int
	Total          int
	Learned        int
	CanDo          course.LessonCanDo
	Check          *lessonCheckView `json:",omitempty"`
	Today          []lessonStepView `json:",omitzero"`
}

type nextLessonView struct {
	Course int64
	Lesson int
	Title  string
	Volume int
}

var trackLevels = []domain.WordSet{domain.SetN5, domain.SetN4}

func (h *Handler) homeTracks(ctx context.Context, userID int64, p progress.Words, ok bool, path wordPathView, newLimit int, day *learningDay) ([]trackView, string) {
	tracks := h.courseTracks(ctx, userID, p, day)
	courses := len(tracks)
	if ok {
		levels := trackLevels
		if path.Show && !path.Done && !isTrackLevel(path.Set) {
			levels = append(append([]domain.WordSet{}, trackLevels...), domain.WordSet(path.Set))
		}
		for _, set := range levels {
			if len(h.wordLevels[set]) == 0 {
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
		v := courseTrack(s, p, h.words.Key)
		v.CanDo = c.CanDo(v.CurrentLesson, h.words.Key, p.IsLearned, knowsSentence)
		if askable != nil {
			v.Check = h.lessonCheckFor(c, v.CurrentLesson, askable, h.lessonChecksFor(ctx, userID, c.ID))
		}
		if day != nil {
			v.Today = h.catchUpWords(h.lessonPath(ctx, userID, c, v.CurrentLesson, p, day, rolePlay), s, p, day)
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

func courseTrack(s course.Series, p progress.Words, keyOf course.EntryKey) courseTrackView {
	c := s.Current()
	lesson := c.Reached()
	_, volume := course.SeriesOf(c)
	v := courseTrackView{
		ID: c.ID, Lessons: len(c.Lessons), CurrentLesson: lesson.Number, LessonTitle: lesson.Title,
		Volume: volume, Volumes: len(s.Volumes), VolumeTitle: c.Title,
	}
	lessonKeys := c.Keys(lesson.Number, true, keyOf)
	v.LessonTotal = len(lessonKeys)
	v.LessonLearned, v.LessonLearning, _ = p.Count(lessonKeys)
	all := s.AllKeys(keyOf)
	v.Total = len(all)
	v.Learned, _, _ = p.Count(all)
	if next, l, ok := s.Next(); ok {
		_, nextVolume := course.SeriesOf(next)
		v.Next = &nextLessonView{Course: next.ID, Lesson: l.Number, Title: l.Title, Volume: nextVolume}
	}
	return v
}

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
