package webapp

import (
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func trackIDs(tracks []trackView) []string {
	ids := make([]string, len(tracks))
	for i, t := range tracks {
		ids[i] = t.ID
	}
	return ids
}

func TestHomeTracksOfferN5AndN4(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	home := getHome(t, h)
	if got := trackIDs(home.Tracks); !slices.Equal(got, []string{"n5", "n4"}) {
		t.Fatalf("tracks = %v, want n5 and n4", got)
	}
	if home.DefaultTrack != "n5" {
		t.Errorf("DefaultTrack = %q, want n5", home.DefaultTrack)
	}
	n5 := home.Tracks[0]
	if n5.Words == nil || n5.Words.Total != len(h.vocabPoolKeys[domain.SetN5]) || n5.Short != "N5" || n5.Title != "N5 單字" {
		t.Errorf("n5 track = %+v", n5)
	}
}

func TestHomeTracksHiddenWithoutDB(t *testing.T) {
	if home := getHome(t, newTestHandler(t)); len(home.Tracks) != 0 || home.DefaultTrack != "" {
		t.Errorf("tracks = %v default %q, want none without a scheduler", trackIDs(home.Tracks), home.DefaultTrack)
	}
}

func TestHomeTracksDefaultFollowsWordPath(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	for _, key := range h.vocabPoolKeys[domain.SetN5] {
		seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), key)
	}
	if got := getHome(t, h).DefaultTrack; got != "n4" {
		t.Errorf("DefaultTrack = %q, want n4 once N5 is learned", got)
	}
}

func TestHomeTracksAddLaterLevelOnceReached(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	for _, set := range []domain.WordSet{domain.SetN5, domain.SetN4} {
		for _, key := range h.vocabPoolKeys[set] {
			seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), key)
		}
	}
	home := getHome(t, h)
	if got := trackIDs(home.Tracks); !slices.Equal(got, []string{"n5", "n4", "n3"}) || home.DefaultTrack != "n3" {
		t.Errorf("tracks = %v default %q, want n3 added and chosen", got, home.DefaultTrack)
	}
}

func TestHomeTracksShowCourseAtCurrentLesson(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	course := importTestCourse(t, h)
	serve(t, h.handleCourseCurrent, "/ui/api/course/current", url.Values{"id": {strconv.FormatInt(course.ID, 10)}, "lesson": {"2"}})
	lesson2 := course.Lessons[1]
	var firstKey string
	for _, e := range lesson2.Entries {
		if e.Key != "" {
			firstKey = e.Key
			break
		}
	}
	seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), firstKey)

	home := getHome(t, h)
	want := "course:" + strconv.FormatInt(course.ID, 10)
	if got := trackIDs(home.Tracks); !slices.Equal(got, []string{want, "n5", "n4"}) {
		t.Fatalf("tracks = %v, want the course before the levels", got)
	}
	if home.DefaultTrack != want {
		t.Errorf("DefaultTrack = %q, want the course %q", home.DefaultTrack, want)
	}
	tr := home.Tracks[0]
	c := tr.Course
	if tr.Short != "我的課本" || tr.Title != "課本" || c == nil {
		t.Fatalf("course track = %+v", tr)
	}
	if c.CurrentLesson != 2 || c.Lessons != 2 || c.LessonTotal != lesson2.Matched || c.LessonLearned != 1 {
		t.Errorf("course progress = %+v, want lesson 2 with %d words, 1 learned", *c, lesson2.Matched)
	}
	if c.Total != course.Lessons[0].Matched+lesson2.Matched || c.Learned != 1 {
		t.Errorf("course totals = %+v", *c)
	}
}

func TestCourseShortLabels(t *testing.T) {
	cases := []struct {
		titles []string
		want   []string
	}{
		{[]string{"初級日語讀本 1", "初級日語讀本 2"}, []string{"第 1 冊", "第 2 冊"}},
		{[]string{"書 10", "書 11"}, []string{"第 10 冊", "第 11 冊"}},
		{[]string{"範例日語 初級", "範例日語 中級"}, []string{"初級", "中級"}},
		{[]string{"課本", "文法書"}, []string{"課本", "文法書"}},
		{[]string{"初級日語讀本 1"}, []string{"我的課本"}},
	}
	for _, tc := range cases {
		if got := courseShortLabels(tc.titles); !slices.Equal(got, tc.want) {
			t.Errorf("courseShortLabels(%v) = %v, want %v", tc.titles, got, tc.want)
		}
	}
}
