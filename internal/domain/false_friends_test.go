package domain

import "testing"

func TestMarkFalseFriends(t *testing.T) {
	words := []Word{
		{Kanji: "手紙", Kana: "てがみ"},
		{Kanji: "てがみ", Kana: "てがみ"},
		{Kanji: "先生", Kana: "せんせい", FalseFriend: "pack note"},
		{Kanji: "水", Kana: "みず"},
	}
	got := MarkFalseFriends(words)
	if !got[0].IsFalseFriend() || got[0].FalseFriend == "" || got[0].FalseFriendEN == "" {
		t.Errorf("手紙 = %+v, want both built-in notes", got[0])
	}
	if got[1].IsFalseFriend() || got[3].IsFalseFriend() {
		t.Errorf("kana spelling or ordinary word marked: %+v, %+v", got[1], got[3])
	}
	if got[2].FalseFriend != "pack note" || got[2].FalseFriendEN != "" {
		t.Errorf("先生 = %+v, want the pack's own note kept", got[2])
	}
	if words[0].IsFalseFriend() {
		t.Error("MarkFalseFriends modified its input")
	}
}

func TestBuiltInFalseFriendsHaveBothNotes(t *testing.T) {
	for kanji, note := range builtInFalseFriends {
		if note.zh == "" || note.en == "" || !IsKanjiChar(string([]rune(kanji)[0])) {
			t.Errorf("%s: %+v", kanji, note)
		}
	}
}
