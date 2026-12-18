package domain

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// CourseSeries is the volumes of one textbook series in reading order. A book
// that belongs to no series is a series of one volume.
type CourseSeries struct {
	Name    string
	Volumes []Course
	// Active indexes the volume the learner is in.
	Active int
}

// volumeTitle splits a title that ends in a volume number: "Primer 2",
// "Primer 第2冊", "Primer Vol. 2". Full-width digits are read too.
var volumeTitle = regexp.MustCompile(`^(.*?)[\s　]*(?:第[\s　]*|(?i:vol\.?|volume)[\s　]*)?([0-9０-９]{1,3})[\s　]*(?:冊|册|巻|卷)?$`)

// SeriesOf returns the series a course belongs to and its volume in it. The
// course file's own series and volume win; otherwise a title ending in a
// number is read as series and volume, and any other title is a series of its
// own with volume 0.
func SeriesOf(c Course) (name string, volume int) {
	name, volume = c.Series, c.Volume
	titleName, titleVolume := splitVolumeTitle(c.Title)
	if name == "" {
		name = titleName
	}
	if volume == 0 {
		volume = titleVolume
	}
	return name, volume
}

func endsInDigit(s string) bool {
	r := []rune(s)
	return len(r) > 0 && unicode.IsDigit(r[len(r)-1])
}

func splitVolumeTitle(title string) (string, int) {
	m := volumeTitle.FindStringSubmatch(title)
	if m == nil {
		return title, 0
	}
	name := strings.TrimRightFunc(m[1], func(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) })
	// A name ending in a digit means the number is longer than a volume's,
	// such as a year: "Notes 2026" is no fourth volume.
	if name == "" || endsInDigit(m[1]) {
		return title, 0
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' {
			return r - '０' + '0'
		}
		return r
	}, m[2])
	volume, err := strconv.Atoi(digits)
	if err != nil || volume == 0 {
		return title, 0
	}
	return name, volume
}

// GroupSeries groups courses into series, in the order each series' first
// book was imported. Volumes run by volume number, then import order; a
// course without lessons is left out.
func GroupSeries(courses []Course) []CourseSeries {
	var out []CourseSeries
	index := map[string]int{}
	for _, c := range courses {
		if len(c.Lessons) == 0 {
			continue
		}
		name, _ := SeriesOf(c)
		i, ok := index[name]
		if !ok {
			i = len(out)
			index[name] = i
			out = append(out, CourseSeries{Name: name})
		}
		out[i].Volumes = append(out[i].Volumes, c)
	}
	for i := range out {
		s := &out[i]
		slices.SortStableFunc(s.Volumes, func(a, b Course) int {
			_, va := SeriesOf(a)
			_, vb := SeriesOf(b)
			// A volume without a number goes after the numbered ones.
			if (va == 0) != (vb == 0) {
				if va == 0 {
					return 1
				}
				return -1
			}
			return cmp.Or(cmp.Compare(va, vb), cmp.Compare(a.ID, b.ID))
		})
		var latest int64
		for j, c := range s.Volumes {
			if c.LessonSetOrder > latest {
				s.Active, latest = j, c.LessonSetOrder
			}
		}
	}
	return out
}

// Current is the volume the learner is in.
func (s CourseSeries) Current() Course {
	return s.Volumes[s.Active]
}

// ReachedLesson is one lesson the learner has reached and the volume it is in.
type ReachedLesson struct {
	Course Course
	Lesson CourseLesson
}

// ReachedLessons returns the lessons the learner has reached in reading
// order: every lesson of the earlier volumes and the current volume's lessons
// up to its reached one.
func (s CourseSeries) ReachedLessons() []ReachedLesson {
	var out []ReachedLesson
	for i, c := range s.Volumes[:s.Active+1] {
		through := c.Lessons[len(c.Lessons)-1].Number
		if i == s.Active {
			through = c.Reached().Number
		}
		for _, l := range c.Lessons {
			if l.Number > through {
				break
			}
			out = append(out, ReachedLesson{Course: c, Lesson: l})
		}
	}
	return out
}

// FirstUnmet finds the earliest lesson the learner has reached that still
// holds a word met reports false for, searching earlier volumes first and the
// current volume up to its reached lesson. unmet counts that lesson's words
// not yet met; ok is false when every reached word is met.
func (s CourseSeries) FirstUnmet(met func(key string) bool) (course Course, lesson CourseLesson, unmet int, ok bool) {
	for _, r := range s.ReachedLessons() {
		n := 0
		for _, key := range r.Course.CourseKeys(r.Lesson.Number, true) {
			if !met(key) {
				n++
			}
		}
		if n > 0 {
			return r.Course, r.Lesson, n, true
		}
	}
	return Course{}, CourseLesson{}, 0, false
}

// AllKeys returns the distinct item keys of every volume.
func (s CourseSeries) AllKeys() []string {
	seen := map[string]bool{}
	var keys []string
	for _, c := range s.Volumes {
		for _, l := range c.Lessons {
			for _, e := range l.Entries {
				if key := e.Key(); key != "" && !seen[key] {
					seen[key] = true
					keys = append(keys, key)
				}
			}
		}
	}
	return keys
}

// Next returns the lesson after the reached one: the next lesson of the
// current volume, or the first lesson of the next volume. ok is false at the
// series' last lesson.
func (s CourseSeries) Next() (course Course, lesson CourseLesson, ok bool) {
	c := s.Current()
	reached := c.Reached().Number
	for _, l := range c.Lessons {
		if l.Number > reached {
			return c, l, true
		}
	}
	if s.Active+1 < len(s.Volumes) {
		next := s.Volumes[s.Active+1]
		return next, next.Lessons[0], true
	}
	return Course{}, CourseLesson{}, false
}

// Reached is the lesson the learner set, or the next lesson after it when
// that number has no lesson. c must have a lesson.
func (c Course) Reached() CourseLesson {
	for _, l := range c.Lessons {
		if l.Number >= c.CurrentLesson {
			return l
		}
	}
	return c.Lessons[len(c.Lessons)-1]
}
