package webapp

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// testWAV builds what the recorder sends: 16 kHz mono 16-bit PCM of silence.
func testWAV(samples int) []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	b.WriteString("RIFF")
	_ = binary.Write(&b, le, uint32(36+samples*2))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(16000), uint32(32000), uint16(2), uint16(16)} {
		_ = binary.Write(&b, le, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, le, uint32(samples*2))
	b.Write(make([]byte, samples*2))
	return b.Bytes()
}

func postPronounce(h *Handler, userID int64, query url.Values, audio []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/ui/api/pronounce?"+query.Encode(), bytes.NewReader(audio))
	req.Header.Set("Content-Type", "audio/wav")
	signIn(h, req, userID)
	rec := httptest.NewRecorder()
	h.handlePronounce(rec, req)
	return rec
}

func TestPronounceScoresTranscription(t *testing.T) {
	gemini := newFakeGemini(t, http.StatusOK, `{"candidates":[{"content":{"parts":[{"text":"{\"heard\":\"わたしわがくせーでした\"}"}]}}]}`)
	h := newLiveTestHandler(t, true, "", gemini)
	h.readingTutor.client = gemini.client
	h.readingTutor.endpoint = "https://gemini.invalid/generate"
	wav := testWAV(16000)
	if !validPronounceWAV(wav) {
		t.Fatal("test recording rejected")
	}
	rec := postPronounce(h, 0, url.Values{"text": {"私は学生です。"}}, wav)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		View string
		Data pronounceView
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.View != "pronounce_result" || !got.Data.Scored || got.Data.Expected != "わたしわがくせいです" || got.Data.Heard != "わたしわがくせえでした" || got.Data.Score != 80 {
		t.Fatalf("result: %+v", got.Data)
	}
	request, _ := json.Marshal(gemini.gotBody)
	// The model hears only the audio: the target would bias its transcription.
	if strings.Contains(string(request), "学生") || !strings.Contains(string(request), "audio/wav") || gemini.gotKey != "secret-key" {
		t.Fatalf("model request: %s", request)
	}
	// A word passes its own kana, which wins over the dictionary.
	rec = postPronounce(h, 0, url.Values{"text": {"何"}, "kana": {"なに"}}, wav)
	if !strings.Contains(rec.Body.String(), `"Expected":"なに"`) {
		t.Fatalf("kana not used: %s", rec.Body.String())
	}
	// A number has no known reading: the transcription comes back unscored.
	rec = postPronounce(h, 0, url.Values{"text": {"ABCです"}}, wav)
	if !strings.Contains(rec.Body.String(), `"Scored":false`) {
		t.Fatalf("unknown reading scored: %s", rec.Body.String())
	}
}

func TestPronounceRejectsBadInput(t *testing.T) {
	gemini := newFakeGemini(t, http.StatusOK, `{}`)
	h := newLiveTestHandler(t, true, "", gemini)
	h.readingTutor.client = gemini.client
	wav := testWAV(16000)
	long := testWAV(16000 * 11)
	wrongRate := testWAV(16000)
	binary.LittleEndian.PutUint32(wrongRate[24:28], 44100)
	for _, tc := range []struct {
		name  string
		query url.Values
		audio []byte
	}{
		{"no text", url.Values{}, wav},
		{"long text", url.Values{"text": {strings.Repeat("あ", 61)}}, wav},
		{"too long", url.Values{"text": {"ねこ"}}, long},
		{"too short", url.Values{"text": {"ねこ"}}, testWAV(100)},
		{"wrong rate", url.Values{"text": {"ねこ"}}, wrongRate},
		{"not wav", url.Values{"text": {"ねこ"}}, bytes.Repeat([]byte("x"), 20000)},
	} {
		if rec := postPronounce(h, 0, tc.query, tc.audio); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", tc.name, rec.Code)
		}
	}
	if gemini.gotBody != nil || len(h.readingTutor.speakUsers.hits) != 0 {
		t.Error("invalid requests reached the model or used quota")
	}
	blocked := newLiveTestHandler(t, false, "", gemini)
	if rec := postPronounce(blocked, 7, url.Values{"text": {"ねこ"}}, wav); rec.Code != http.StatusForbidden {
		t.Errorf("unrestricted account: status %d", rec.Code)
	}
}

func TestBootstrapShowsSpeakOnlyToLiveUsers(t *testing.T) {
	speak := func(h *Handler, userID int64) bool {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/ui/api/bootstrap", nil)
		if userID != 0 {
			signIn(h, req, userID)
		}
		rec := httptest.NewRecorder()
		h.handleBootstrap(rec, req)
		var body struct{ Data struct{ SpeakEnabled bool } }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data.SpeakEnabled
	}
	restricted := newLiveTestHandler(t, false, "42", newFakeGemini(t, http.StatusOK, ""))
	if !speak(restricted, 42) {
		t.Fatal("an allowlisted account should see pronunciation scoring")
	}
	if speak(restricted, 0) {
		t.Fatal("a signed-out visitor should not see pronunciation scoring")
	}
	if speak(newLiveTestHandler(t, false, "", newFakeGemini(t, http.StatusOK, "")), 7) {
		t.Fatal("an open guest site should not offer pronunciation scoring")
	}
	if speak(newTestHandler(t), 42) {
		t.Fatal("pronunciation scoring needs a Gemini key")
	}
}
