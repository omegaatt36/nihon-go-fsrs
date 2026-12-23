package domain

import (
	"slices"
	"strings"
	"testing"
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

func TestOrdersCoverSampleCourse(t *testing.T) {
	words := testFixtureWords()
	c := testSampleCourse(NewVocabIndex(words))
	ov := OrderVocabulary(words)
	orders := CourseOrders(c, 3, false, ov)
	if len(orders) < 5 {
		t.Fatalf("only %d of sample course sentences cut into chunks", len(orders))
	}
	lessons := map[int]bool{}
	for _, o := range orders {
		lessons[o.Lesson] = true
		if strings.Join(o.Chunks, "") != o.Target {
			t.Errorf("chunks %q do not rejoin to %q", o.Chunks, o.Target)
		}
		if len(o.Chunks) < orderMinChunks || len(o.Chunks) > orderMaxChunks {
			t.Errorf("%q has %d chunks", o.Target, len(o.Chunks))
		}
		for _, chunk := range o.Chunks {
			if chunk == "" || strings.HasPrefix(chunk, "、") {
				t.Errorf("%q has a bad chunk %q", o.Target, chunk)
			}
		}
		if o.ItemKey() != o.Target || o.Meaning == "" || o.Course != 7 {
			t.Errorf("order %+v", o)
		}
	}
	for l := 1; l <= 3; l++ {
		if !lessons[l] {
			t.Errorf("lesson %d has no word-order sentence", l)
		}
	}
	for _, o := range CourseOrders(c, 3, true, ov) {
		if o.Lesson != 3 {
			t.Errorf("only lesson 3 asked, got lesson %d", o.Lesson)
		}
	}
}
