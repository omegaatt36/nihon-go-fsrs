package jpcourse

import (
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestOrderChunksCutsAtParticles(t *testing.T) {
	words := map[string]bool{"たまご": true, "子ども": true}
	cases := map[string][]string{
		"私は友達に写真をもらいました。":         {"私は", "友達に", "写真を", "もらいました。"},
		"それはどこのかばんですか。":           {"それは", "どこの", "かばんですか。"},
		"李さんはあの店でコーヒーを飲みません。":     {"李さんは", "あの店で", "コーヒーを", "飲みません。"},
		"私は昨日たまごとお肉を食べませんでした。":    {"私は", "昨日", "たまごと", "お肉を", "食べませんでした。"},
		"私は1週間に2回映画を見ます。":         {"私は", "1週間に", "2回", "映画を", "見ます。"},
		"王さんは午前8時半から午後4時まで勉強します。": {"王さんは", "午前8時半から", "午後4時まで", "勉強します。"},
		"時間がありませんから、どこへも行きません。":   {"時間が", "ありませんから、", "どこへも", "行きません。"},
		"公園に犬や猫や子どもなどがいます。":       {"公園に", "犬や", "猫や", "子どもなどが", "います。"},
		"日本は きれいな国です。":            nil,
		"奈良はきれいな町ですね。":            {"奈良は", "きれいな", "町ですね。"},
		"こんにちは。これは雑誌です。":          nil,
		"「好吃」は日本語で何ですか。":          nil,
		"きれいです。":                  nil,
	}
	for ja, want := range cases {
		got, ok := OrderChunks(ja, words)
		if want == nil {
			if ok {
				t.Errorf("OrderChunks(%q) = %q, want it skipped", ja, got)
			}
			continue
		}
		if !ok || !slices.Equal(got, want) {
			t.Errorf("OrderChunks(%q) = %q, %v; want %q", ja, got, ok, want)
		}
	}
}

func TestInspectOrderChunksReasonsAndFileWords(t *testing.T) {
	if chunks, ok, reason := InspectOrderChunks("。", nil); ok || chunks != nil || reason != "empty body" {
		t.Errorf("empty body = (%v, %v, %q)", chunks, ok, reason)
	}
	if chunks, ok, reason := InspectOrderChunks("日本は きれいな国です。", nil); ok || chunks != nil || !strings.Contains(reason, "disallowed") {
		t.Errorf("disallowed = (%v, %v, %q)", chunks, ok, reason)
	}
	if chunks, ok, reason := InspectOrderChunks("きれいです。", nil); ok || len(chunks) != 1 || !strings.Contains(reason, "outside [3,7]") {
		t.Errorf("short = (%v, %v, %q)", chunks, ok, reason)
	}

	words := FileOrderWords([]course.FileLesson{
		{Words: []course.FileWord{{Target: "駅"}, {Target: "たまご"}}},
	})
	if words["駅"] || !words["たまご"] {
		t.Fatalf("FileOrderWords = %v, want only multi-rune words", words)
	}
	chunks, ok, reason := InspectOrderChunks("私はたまごを買います。", words)
	if !ok || reason != "" || !slices.Equal(chunks, []string{"私は", "たまごを", "買います。"}) {
		t.Errorf("with FileOrderWords = (%v, %v, %q)", chunks, ok, reason)
	}
}

func TestCourseOrdersScope(t *testing.T) {
	c := course.Course{
		ID: 4,
		Lessons: []course.Lesson{
			{
				Number: 1,
				Entries: []course.Entry{
					{Word: "たまご"},
				},
				Examples: []course.Example{
					{Target: "私はたまごを買います。", Meaning: "我買蛋。"},
				},
			},
			{
				Number: 2,
				Examples: []course.Example{
					{Target: "私は駅で切符を買います。", Meaning: "我在車站買車票。"},
				},
			},
		},
	}
	orders := CourseOrders(c, 2, false)
	if len(orders) != 2 || orders[0].ItemKey() != "私はたまごを買います。" {
		t.Fatalf("CourseOrders all = %+v", orders)
	}
	only2 := CourseOrders(c, 2, true)
	if len(only2) != 1 || only2[0].Lesson != 2 {
		t.Fatalf("CourseOrders only=true = %+v", only2)
	}
}
