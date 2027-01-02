package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunWritesTheDictionary(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	write(t, dir, map[string]string{
		"data.noun": "  1 licence\n00000001 03 n 01 run 0 000 | a test\n00000005 15 n 01 Paris 0 000 | a city\n00000006 28 n 02 Monday 0 Mon 0 000 | a day\n00000007 20 n 01 run_plant 0 000 | a plant\n",
		"data.adj":  "",
		"index.sense": "monday%1:28:00:: 00000006 1 9\nparis%1:15:00:: 00000005 1 0\nrun%1:04:00:: 00000001 1 2\nrun%2:38:00:: 00000002 1 90\n" +
			"run_plant%1:20:00:: 00000007 1 0\nrun_out%2:30:00:: 00000003 1 4\nmitigate%2:30:00:: 00000004 1 1\nzzz%2:30:00:: 00000004 1 0\n",
		"verb.exc": "ran run\nrunning run\nwent go\n", "noun.exc": "", "adj.exc": "", "adv.exc": "",
		"cow.xml": `<?xml version="1.0"?><LexicalResource><Lexicon>
<LexicalEntry><Lemma writtenForm="测试"/><Sense synset="cow-00000001-n"/></LexicalEntry>
<LexicalEntry><Lemma writtenForm="跑"/><Sense synset="cow-00000002-v"/></LexicalEntry>
<LexicalEntry><Lemma writtenForm="奔跑"/><Sense synset="cow-00000002-v"/></LexicalEntry>
<LexicalEntry><Lemma writtenForm="用完"/><Sense synset="cow-00000003-v"/></LexicalEntry>
<LexicalEntry><Lemma writtenForm="星期一"/><Sense synset="cow-00000006-n"/></LexicalEntry>
<LexicalEntry><Lemma writtenForm="草"/><Sense synset="cow-00000007-n"/></LexicalEntry>
</Lexicon></LexicalResource>`,
		"cmudict.dict": "run R AH1 N\nrun(2) R AH0 N\nout AW1 T\nmonday M AH1 N D IY0\nmitigate M IH1 T AH0 G EY2 T # verb\n",
	})
	if err := run(config{wordnet: dir, cow: filepath.Join(dir, "cow.xml"), cmudict: filepath.Join(dir, "cmudict.dict"), out: out}, io.Discard); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"words.tsv":     "mitigate\tˈmɪtəˌɡeɪt\t\nMonday\tˈmʌndi\t[名] 星期一\nrun\trʌn\t[動] 奔跑；跑\nrun out\trʌn aʊt\t[動] 用完\n",
		"irregular.tsv": "ran\trun\nrunning\trun\n",
	} {
		got, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestIPA(t *testing.T) {
	for phones, want := range map[string]string{
		"P R AA1 B L AH0 M":           "ˈprɑːbləm",
		"K AH0 M P L IY1 T":           "kəmˈpliːt",
		"IH2 K S P EH1 K T":           "ɪkˈspekt",
		"D IH2 S AY1 D":               "dɪˈsaɪd",
		"S AE1 L ER0 IY0":             "ˈsæləri",
		"B AE1 K AH2 P":               "ˈbækˌʌp",
		"R IY0 L IY1 S":               "rɪˈliːs",
		"S T R AE1 T AH0 JH IY0":      "ˈstrætədʒi",
		"AE2 F T ER0 N UW1 N":         "ˌæftɚˈnuːn",
		"IH2 M IY1 D IY2 AH0 T L IY0": "ɪˈmiːdiətli",
		"T AE1 S K":                   "tæsk",
		"S IH1 NG ER0":                "ˈsɪŋɚ",
	} {
		if got := ipaOf(strings.Fields(phones)); got != want {
			t.Errorf("%s = %s, want %s", phones, got, want)
		}
	}
}

func TestInTaiwan(t *testing.T) {
	for _, tt := range []struct{ words, want string }{
		{"計算機 電腦 電子計算機", "電腦 電子電腦"},
		{"計算機 計算器", "計算機 計算器"},
		{"品質 質量", "品質"},
		{"質量", "質量"},
		{"中國 臺灣", "臺灣"},
		{"巴剎 市場", "市場"},
		{"新聞報道 新聞報導", "新聞報導"},
	} {
		if got := strings.Join(inTaiwan(strings.Fields(tt.words)), " "); got != tt.want {
			t.Errorf("%q = %q, want %q", tt.words, got, tt.want)
		}
	}
}
