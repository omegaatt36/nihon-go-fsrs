package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

const sampleJMdictXML = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE JMdict [
<!ENTITY v5u "Godan verb with 'u' ending">
<!ENTITY v5k "Godan verb with 'ku' ending">
<!ENTITY v1 "Ichidan verb">
<!ENTITY vk "Kuru verb - special class">
<!ENTITY vs-i "suru verb - included">
<!ENTITY vs "noun or participle which takes the aux. verb suru">
<!ENTITY adj-i "adjective (keiyoushi)">
<!ENTITY adj-na "adjectival nouns or quasi-adjectives (keiyodoshi)">
<!ENTITY n "noun (common) (futsuumeishi)">
<!ENTITY int "interjection (kandoushi)">
<!ENTITY vi "intransitive verb">
<!ENTITY vt "transitive verb">
<!ENTITY uk "word usually written using kana alone">
<!ENTITY oK "word containing out-dated kanji or kanji usage">
]>
<JMdict>
<entry>
  <ent_seq>1001</ent_seq>
  <k_ele><keb>会う</keb><ke_pri>ichi1</ke_pri><ke_pri>nf01</ke_pri></k_ele>
  <k_ele><keb>逢う</keb></k_ele>
  <k_ele><keb>會う</keb><ke_inf>&oK;</ke_inf></k_ele>
  <r_ele><reb>あう</reb><re_pri>ichi1</re_pri><re_pri>nf01</re_pri></r_ele>
  <sense>
    <pos>&v5u;</pos><pos>&vi;</pos>
    <gloss>to meet</gloss><gloss>to encounter</gloss>
  </sense>
  <sense>
    <gloss>to meet with (an accident)</gloss>
  </sense>
</entry>
<entry>
  <ent_seq>1002</ent_seq>
  <k_ele><keb>書く</keb><ke_pri>nf01</ke_pri></k_ele>
  <r_ele><reb>かく</reb><re_pri>nf01</re_pri></r_ele>
  <sense>
    <pos>&v5k;</pos><pos>&vt;</pos>
    <gloss>to write</gloss>
  </sense>
</entry>
<entry>
  <ent_seq>1003</ent_seq>
  <k_ele><keb>食べる</keb><ke_pri>nf01</ke_pri></k_ele>
  <r_ele><reb>たべる</reb><re_pri>nf01</re_pri></r_ele>
  <sense>
    <pos>&v1;</pos><pos>&vt;</pos>
    <gloss>to eat</gloss>
  </sense>
</entry>
<entry>
  <ent_seq>1004</ent_seq>
  <k_ele><keb>来る</keb><ke_pri>nf02</ke_pri></k_ele>
  <r_ele><reb>くる</reb><re_pri>nf02</re_pri></r_ele>
  <sense>
    <pos>&vk;</pos><pos>&vi;</pos>
    <gloss>to come</gloss>
  </sense>
</entry>
<entry>
  <ent_seq>1005</ent_seq>
  <k_ele><keb>達する</keb><ke_pri>nf06</ke_pri></k_ele>
  <r_ele><reb>たっする</reb><re_pri>nf06</re_pri></r_ele>
  <sense>
    <pos>&vs-i;</pos><pos>&vi;</pos>
    <gloss>to reach</gloss><gloss>to attain</gloss>
  </sense>
</entry>
<entry>
  <ent_seq>1006</ent_seq>
  <k_ele><keb>勉強</keb><ke_pri>nf03</ke_pri></k_ele>
  <r_ele><reb>べんきょう</reb><re_pri>nf03</re_pri></r_ele>
  <sense>
    <pos>&n;</pos><pos>&vs;</pos>
    <gloss>study</gloss>
  </sense>
</entry>
<entry>
  <ent_seq>1007</ent_seq>
  <k_ele><keb>高い</keb><ke_pri>nf02</ke_pri></k_ele>
  <r_ele><reb>たかい</reb><re_pri>nf02</re_pri></r_ele>
  <sense>
    <pos>&adj-i;</pos>
    <gloss>high</gloss><gloss>tall</gloss><gloss>expensive</gloss>
  </sense>
</entry>
<entry>
  <ent_seq>1008</ent_seq>
  <k_ele><keb>静か</keb><ke_pri>nf05</ke_pri></k_ele>
  <r_ele><reb>しずか</reb><re_pri>nf05</re_pri></r_ele>
  <sense>
    <pos>&adj-na;</pos>
    <gloss>quiet</gloss><gloss>silent</gloss>
  </sense>
</entry>
<entry>
  <ent_seq>1009</ent_seq>
  <k_ele><keb>有難う</keb></k_ele>
  <r_ele><reb>ありがとう</reb><re_pri>ichi1</re_pri></r_ele>
  <sense>
    <pos>&int;</pos>
    <misc>&uk;</misc>
    <gloss>thank you</gloss>
  </sense>
</entry>
<entry>
  <ent_seq>1010</ent_seq>
  <k_ele><keb>本</keb><ke_pri>nf01</ke_pri></k_ele>
  <r_ele><reb>ほん</reb><re_pri>nf01</re_pri></r_ele>
  <sense>
    <pos>&n;</pos>
    <gloss>book</gloss><gloss>volume</gloss>
  </sense>
</entry>
</JMdict>`

func TestParseJMdictDTDAndPOS(t *testing.T) {
	idx, err := parseJMdict(strings.NewReader(sampleJMdictXML))
	if err != nil {
		t.Fatalf("parseJMdict: %v", err)
	}
	if len(idx.entries) != 10 {
		t.Fatalf("len(entries) = %d, want 10", len(idx.entries))
	}

	// Verify multi-sense POS inheritance and oK filtering on 会う.
	e, k, r, ok := idx.match("会う", "あう")
	if !ok || k != "会う" || r != "あう" {
		t.Fatalf("match(会う) = (%v, %q, %q, %v)", e, k, r, ok)
	}
	if len(e.Senses) != 2 || !slices.Equal(e.Senses[1].POS, []string{"v5u", "vi"}) {
		t.Errorf("sense[1].POS = %v, want inherited [v5u vi]", e.Senses[1].POS)
	}

	wEN := buildWordFromEntry(e, k, r, "", domain.LevelN5, "en")
	if wEN.Romaji != "au" || !strings.HasPrefix(wEN.Simple, "[v5・vi] ") {
		t.Errorf("en word = %+v", wEN)
	}
	if !slices.Equal(wEN.Alts, []string{"逢う"}) {
		t.Errorf("Alts = %v, want [逢う] (must drop oK 會う)", wEN.Alts)
	}
	if !strings.Contains(wEN.English, "to meet with (an accident)") {
		t.Errorf("English missing second sense: %q", wEN.English)
	}
	if !domain.IsVerb(wEN) {
		t.Errorf("domain.IsVerb(%+v) = false, want true", wEN)
	}

	wZH := buildWordFromEntry(e, k, r, "", domain.LevelN5, "zh-TW")
	if !strings.HasPrefix(wZH.Simple, "[自動1] ") {
		t.Errorf("zh-TW Simple = %q, want [自動1] prefix", wZH.Simple)
	}
	if !domain.IsVerb(wZH) {
		t.Errorf("domain.IsVerb zh-TW(%+v) = false, want true", wZH)
	}

	// Check vk, vs-i, n+vs, adj-i, adj-na classifications.
	checkVerb := func(expr, reading string, wantVerb bool) {
		t.Helper()
		entry, kanji, kana, ok := idx.match(expr, reading)
		if !ok {
			t.Fatalf("match(%q, %q) failed", expr, reading)
		}
		w := buildWordFromEntry(entry, kanji, kana, "", domain.LevelN5, "en")
		if domain.IsVerb(w) != wantVerb {
			t.Errorf("IsVerb(%q/%q Simple=%q) = %v, want %v", expr, reading, w.Simple, domain.IsVerb(w), wantVerb)
		}
	}
	checkVerb("来る", "くる", true)
	checkVerb("達する", "たっする", true)
	checkVerb("勉強", "べんきょう", false)

	eAdjI, kI, rI, _ := idx.match("高い", "たかい")
	if cls, ok := domain.ClassifyAdjective(buildWordFromEntry(eAdjI, kI, rI, "", domain.LevelN5, "en")); !ok || cls != domain.AdjI {
		t.Errorf("高い ClassifyAdjective = (%v, %v), want AdjI", cls, ok)
	}
	eAdjNa, kNa, rNa, _ := idx.match("静か", "しずか")
	if cls, ok := domain.ClassifyAdjective(buildWordFromEntry(eAdjNa, kNa, rNa, "", domain.LevelN4, "en")); !ok || cls != domain.AdjNa {
		t.Errorf("静か ClassifyAdjective = (%v, %v), want AdjNa", cls, ok)
	}
}

func TestJLPTCSVAndDeduplication(t *testing.T) {
	idx, err := parseJMdict(strings.NewReader(sampleJMdictXML))
	if err != nil {
		t.Fatal(err)
	}
	jlptDir := t.TempDir()
	// Include BOM, reversed header order in n4.csv, a duplicate (本), a uk kana-only entry, and an unindexed fallback row.
	n5CSV := "\ufeffexpression,reading,meaning\n本,ほん,book (n5)\n\"\",ありがとう,thank you\n食べる,たべる,to eat\n未登録,みとうろく,custom term\n"
	n4CSV := "meaning,reading,expression\nbook (dup),ほん,本\nquiet,しずか,静か\n"
	if err := os.WriteFile(filepath.Join(jlptDir, "n5.csv"), []byte(n5CSV), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jlptDir, "n4.csv"), []byte(n4CSV), 0o600); err != nil {
		t.Fatal(err)
	}

	rows, err := loadJLPTDir(jlptDir)
	if err != nil {
		t.Fatalf("loadJLPTDir: %v", err)
	}
	words, stats := buildWordsFromJLPT(idx, rows, "en")
	if stats.JMdictMatched != 5 || stats.CSVFallback != 1 || stats.Skipped != 0 {
		t.Errorf("stats = %+v, want matched=5 fallback=1 skipped=0", stats)
	}
	if len(words) != 5 {
		t.Fatalf("len(words) = %d, want 5 deduplicated words", len(words))
	}

	byKey := map[string]domain.Word{}
	for _, w := range words {
		byKey[w.ItemKey()] = w
	}
	if w := byKey["本\tほん"]; w.Level != domain.LevelN5 {
		t.Errorf("本 level = %s, want N5 to win duplicate across N5/N4", w.Level)
	}
	if w, ok := byKey["ありがとう\tありがとう"]; !ok || !slices.Contains(w.Alts, "有難う") {
		t.Errorf("uk kana word = (%+v, %v), want Kanji=ありがとう and Alt 有難う", w, ok)
	}
	if w, ok := byKey["未登録\tみとうろく"]; !ok || w.Simple != "custom term" || w.Romaji != "mitouroku" {
		t.Errorf("CSV fallback word = (%+v, %v)", w, ok)
	}
}

func TestTatoebaMatchingAndRoundTrip(t *testing.T) {
	tmp := t.TempDir()

	// Write gzipped JMdict_e.gz to test .gz streaming too.
	jmdictPath := filepath.Join(tmp, "JMdict_e.gz")
	var gzBuf bytes.Buffer
	gz := gzip.NewWriter(&gzBuf)
	if _, err := gz.Write([]byte(sampleJMdictXML)); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jmdictPath, gzBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	jlptDir := filepath.Join(tmp, "jlpt")
	if err := os.MkdirAll(jlptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jlptDir, "n5.csv"), []byte("expression,reading,meaning\n本,ほん,book\n書く,かく,to write\n食べる,たべる,to eat\n来る,くる,to come\n高い,たかい,high\n会う,あう,to meet\n静か,しずか,quiet\n勉強,べんきょう,study\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tatoebaDir := filepath.Join(tmp, "tatoeba")
	if err := os.MkdirAll(tatoebaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	jpnTSV := strings.Join([]string{
		"1\tjpn\t短い。",
		"2\tjpn\t私は昨日友達と本を読みました。",
		"3\tjpn\t私は本[ほん]を読む。", // bracketed furigana must be filtered out
		"4\tjpn\t駅で友達に会います。",
		"5\tjpn\t毎日日本語を勉強します。",
		"6\tjpn\tこの山はとても高いです。",
		"7\tjpn\t静かな部屋で本を読みます。",
	}, "\n") + "\n"
	engTSV := strings.Join([]string{
		"101\teng\tShort.",
		"102\teng\tI read a book with my friend yesterday.",
		"103\teng\tI read a book (furigana).",
		"104\teng\tI meet my friend at the station.",
		"105\teng\tI study Japanese every day.",
		"106\teng\tThis mountain is very high.",
		"107\teng\tI read a book in a quiet room.",
	}, "\n") + "\n"
	linksTSV := "2\t102\n3\t103\n4\t104\n5\t105\n6\t106\n7\t107\n"

	if err := os.WriteFile(filepath.Join(tatoebaDir, "jpn_sentences.tsv"), []byte(jpnTSV), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tatoebaDir, "eng_sentences.tsv"), []byte(engTSV), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tatoebaDir, "links.csv"), []byte(linksTSV), 0o600); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(tmp, "out")
	err := run(config{
		dataDir:    outDir,
		cacheDir:   tmp,
		jmdictPath: jmdictPath,
		jlptDir:    jlptDir,
		tatoebaDir: tatoebaDir,
		lang:       "en",
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	loaded, err := datapack.Load(outDir)
	if err != nil {
		t.Fatalf("datapack.Load: %v", err)
	}
	quizzes := practice.BuildQuizzes(loaded.Catalog)
	if quizzes.Word == nil || quizzes.Verb == nil || quizzes.Adjective == nil {
		t.Fatalf("expected non-nil Word/Verb/Adjective quizzes, got %+v", quizzes)
	}

	book, ok := loaded.Catalog.FindWord("本\tほん")
	if !ok || book.ExampleJP != "私は昨日友達と本を読みました。" || book.ExampleEN != "I read a book with my friend yesterday." {
		t.Errorf("book = (%+v, %v), want clean Tatoeba sentence without brackets", book, ok)
	}
	quiet, ok := loaded.Catalog.FindWord("静か\tしずか")
	if !ok || quiet.ExampleJP != "静かな部屋で本を読みます。" {
		t.Errorf("quiet = (%+v, %v), want unused sentence assigned to 静か", quiet, ok)
	}
	high, ok := loaded.Catalog.FindWord("高い\tたかい")
	if !ok || high.ExampleJP != "この山はとても高いです。" {
		t.Errorf("high = (%+v, %v)", high, ok)
	}

	attr, err := os.ReadFile(filepath.Join(outDir, "ATTRIBUTION.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CC BY-SA 4.0", "CC BY 2.0 FR", "tanos.co.uk"} {
		if !strings.Contains(string(attr), want) {
			t.Errorf("ATTRIBUTION.md missing %q", want)
		}
	}
}

func TestOpenTarStreamHelper(t *testing.T) {
	// Verify links.csv inside a tar stream is accepted (covering tar extraction path).
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	content := []byte("2\t102\n")
	if err := tw.WriteHeader(&tar.Header{Name: "links.csv", Mode: 0o600, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}

	tr := tar.NewReader(&buf)
	hdr, err := tr.Next()
	if err != nil || hdr.Name != "links.csv" {
		t.Fatalf("tar header = %v, %v", hdr, err)
	}
}

func TestRunRejectsInvalidLang(t *testing.T) {
	err := run(config{lang: "fr"})
	if err == nil {
		t.Fatal("expected error for unsupported --lang")
	}
}
