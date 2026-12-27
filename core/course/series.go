package course

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type Series struct {
	Name    string
	Volumes []Course
	Active  int
}

var volumeTitle = regexp.MustCompile(`^(.*?)[\s　]*(?:第[\s　]*|(?i:vol\.?|volume)[\s　]*)?([0-9０-９]{1,3})[\s　]*(?:冊|册|巻|卷)?$`)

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

func GroupSeries(courses []Course) []Series {
	var out []Series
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
			out = append(out, Series{Name: name})
		}
		out[i].Volumes = append(out[i].Volumes, c)
	}
	for i := range out {
		s := &out[i]
		slices.SortStableFunc(s.Volumes, func(a, b Course) int {
			_, va := SeriesOf(a)
			_, vb := SeriesOf(b)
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

func (s Series) Current() Course {
	return s.Volumes[s.Active]
}

type ReachedLesson struct {
	Course Course
	Lesson Lesson
}

func (s Series) ReachedLessons() []ReachedLesson {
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

func (s Series) FirstUnmet(keyOf EntryKey, met func(key string) bool) (course Course, lesson Lesson, unmet int, ok bool) {
	for _, r := range s.ReachedLessons() {
		n := 0
		for _, key := range r.Course.Keys(r.Lesson.Number, true, keyOf) {
			if !met(key) {
				n++
			}
		}
		if n > 0 {
			return r.Course, r.Lesson, n, true
		}
	}
	return Course{}, Lesson{}, 0, false
}

func (s Series) AllKeys(keyOf EntryKey) []string {
	seen := map[string]bool{}
	var keys []string
	for _, c := range s.Volumes {
		for _, l := range c.Lessons {
			keys = l.appendKeys(keys, seen, keyOf)
		}
	}
	return keys
}

func (s Series) Next() (course Course, lesson Lesson, ok bool) {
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
	return Course{}, Lesson{}, false
}

func (c Course) Reached() Lesson {
	for _, l := range c.Lessons {
		if l.Number >= c.CurrentLesson {
			return l
		}
	}
	return c.Lessons[len(c.Lessons)-1]
}
