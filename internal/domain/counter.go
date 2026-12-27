package domain

import (
	"slices"
	"strconv"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const ItemCounter study.ItemKind = "counter"

const CounterRead = "read"

type CounterGroup string

const (
	CounterAllGroups CounterGroup = "all"
	CounterThings    CounterGroup = "things"
	CounterTime      CounterGroup = "time"
	CounterNumbers   CounterGroup = "numbers"
)

var CounterGroups = []CounterGroup{CounterAllGroups, CounterThings, CounterTime, CounterNumbers}

func (g CounterGroup) Valid() bool {
	switch g {
	case CounterAllGroups, CounterThings, CounterTime, CounterNumbers:
		return true
	}
	return false
}

func (g CounterGroup) Label() string {
	switch g {
	case CounterThings:
		return "東西和人"
	case CounterTime:
		return "時間和日期"
	case CounterNumbers:
		return "數字"
	default:
		return "全部"
	}
}

func (g CounterGroup) Matches(item CounterGroup) bool {
	return g == CounterAllGroups || !g.Valid() || g == item
}

type CounterItem struct {
	Written  string
	Readings []string
	Counter  string
	Meaning  string
	Group    CounterGroup
	Wrong    []string
}

func (c CounterItem) ItemKey() string {
	return c.Written
}

func (c CounterItem) Accepts(reading string) bool {
	return slices.Contains(c.Readings, reading)
}

type counterSpec struct {
	counter  string
	meaning  string
	group    CounterGroup
	readings [11]string
}

var counterSpecs = []counterSpec{
	{"つ", "個（日語固有的數法，用來數東西）", CounterThings, [11]string{"ひとつ", "ふたつ", "みっつ", "よっつ", "いつつ", "むっつ", "ななつ", "やっつ", "ここのつ", "", ""}},
	{"人", "人", CounterThings, [11]string{"ひとり", "ふたり", "さんにん", "よにん", "ごにん", "ろくにん", "しちにん/ななにん", "はちにん", "きゅうにん", "じゅうにん", "なんにん"}},
	{"台", "台、輛：機器和車子", CounterThings, [11]string{"いちだい", "にだい", "さんだい", "よんだい", "ごだい", "ろくだい", "ななだい", "はちだい", "きゅうだい", "じゅうだい", "なんだい"}},
	{"枚", "張、件：薄薄的東西", CounterThings, [11]string{"いちまい", "にまい", "さんまい", "よんまい", "ごまい", "ろくまい", "ななまい", "はちまい", "きゅうまい", "じゅうまい", "なんまい"}},
	{"冊", "本：書和筆記本", CounterThings, [11]string{"いっさつ", "にさつ", "さんさつ", "よんさつ", "ごさつ", "ろくさつ", "ななさつ", "はっさつ", "きゅうさつ", "じゅっさつ/じっさつ", "なんさつ"}},
	{"本", "枝、瓶：細長的東西", CounterThings, [11]string{"いっぽん", "にほん", "さんぼん", "よんほん", "ごほん", "ろっぽん", "ななほん", "はっぽん/はちほん", "きゅうほん", "じゅっぽん/じっぽん", "なんぼん"}},
	{"杯", "杯、碗", CounterThings, [11]string{"いっぱい", "にはい", "さんばい", "よんはい", "ごはい", "ろっぱい", "ななはい", "はっぱい/はちはい", "きゅうはい", "じゅっぱい/じっぱい", "なんばい"}},
	{"個", "個：小東西", CounterThings, [11]string{"いっこ", "にこ", "さんこ", "よんこ", "ごこ", "ろっこ", "ななこ", "はっこ/はちこ", "きゅうこ", "じゅっこ/じっこ", "なんこ"}},
	{"頭", "頭：大型動物", CounterThings, [11]string{"いっとう", "にとう", "さんとう", "よんとう", "ごとう", "ろくとう", "ななとう", "はっとう/はちとう", "きゅうとう", "じゅっとう/じっとう", "なんとう"}},
	{"匹", "隻：小動物", CounterThings, [11]string{"いっぴき", "にひき", "さんびき", "よんひき", "ごひき", "ろっぴき", "ななひき", "はっぴき/はちひき", "きゅうひき", "じゅっぴき/じっぴき", "なんびき"}},
	{"回", "次", CounterThings, [11]string{"いっかい", "にかい", "さんかい", "よんかい", "ごかい", "ろっかい", "ななかい", "はっかい/はちかい", "きゅうかい", "じゅっかい/じっかい", "なんかい"}},
	{"階", "樓", CounterThings, [11]string{"いっかい", "にかい", "さんがい/さんかい", "よんかい", "ごかい", "ろっかい", "ななかい", "はっかい/はちかい", "きゅうかい", "じゅっかい/じっかい", "なんがい/なんかい"}},
	{"歳", "歲", CounterThings, [11]string{"いっさい", "にさい", "さんさい", "よんさい", "ごさい", "ろくさい", "ななさい", "はっさい", "きゅうさい", "じゅっさい/じっさい", "なんさい"}},
	{"時", "點（時刻）", CounterTime, [11]string{"いちじ", "にじ", "さんじ", "よじ", "ごじ", "ろくじ", "しちじ", "はちじ", "くじ", "じゅうじ", "なんじ"}},
	{"分", "分（時間）", CounterTime, [11]string{"いっぷん", "にふん", "さんぷん", "よんぷん/よんふん", "ごふん", "ろっぷん", "ななふん/しちふん", "はっぷん/はちふん", "きゅうふん", "じゅっぷん/じっぷん", "なんぷん"}},
	{"月", "月（月份）", CounterTime, [11]string{"いちがつ", "にがつ", "さんがつ", "しがつ", "ごがつ", "ろくがつ", "しちがつ", "はちがつ", "くがつ", "じゅうがつ", "なんがつ"}},
	{"日", "號（日期）", CounterTime, [11]string{"ついたち", "ふつか", "みっか", "よっか", "いつか", "むいか", "なのか", "ようか", "ここのか", "とおか", "なんにち"}},
}

var counterExtras = []struct {
	counter  string
	n        int
	readings string
}{
	{"歳", 20, "はたち/にじゅっさい/にじっさい"},
	{"時", 11, "じゅういちじ"},
	{"時", 12, "じゅうにじ"},
	{"分", 15, "じゅうごふん"},
	{"分", 20, "にじゅっぷん/にじっぷん"},
	{"分", 30, "さんじゅっぷん/さんじっぷん"},
	{"月", 11, "じゅういちがつ"},
	{"月", 12, "じゅうにがつ"},
	{"日", 14, "じゅうよっか"},
	{"日", 20, "はつか"},
	{"日", 24, "にじゅうよっか"},
}

var counterWrong = map[string][]string{
	"1つ":    {"ひとり", "いちつ", "ついたち"},
	"2つ":    {"ふたり", "ふつか", "につ"},
	"3つ":    {"みっか", "みつ", "さんつ"},
	"4つ":    {"よっか", "よつ", "よんつ"},
	"5つ":    {"いつか", "ごつ", "いっつ"},
	"6つ":    {"むいか", "むつ", "ろくつ"},
	"7つ":    {"なのか", "しちつ", "なつ"},
	"8つ":    {"ようか", "やつ", "はっつ"},
	"9つ":    {"ここのか", "きゅうつ", "ここつ"},
	"1人":    {"いちにん", "ひとつ", "いちり"},
	"2人":    {"ににん", "ふたつ", "ふつり"},
	"4人":    {"しにん", "よっにん", "よんり"},
	"何人":    {"なんり", "なににん", "なんひと"},
	"4時":    {"よんじ", "しじ", "よっじ"},
	"7時":    {"しっじ", "ななつじ", "しちし"},
	"9時":    {"きゅうじ", "ここのじ", "くし"},
	"4月":    {"よんがつ", "よがつ", "よっがつ"},
	"7月":    {"ななつき", "ななげつ", "しちげつ"},
	"9月":    {"きゅうがつ", "ここのがつ", "くげつ"},
	"1日":    {"いちにち", "ひとつ", "ついたつ"},
	"2日":    {"ににち", "ふたつ", "ふたか"},
	"3日":    {"さんにち", "みっつ", "みつか"},
	"4日":    {"よんにち", "よっつ", "しにち"},
	"5日":    {"ごにち", "いつつ", "いっか"},
	"6日":    {"ろくにち", "むっつ", "むっか"},
	"7日":    {"しちにち", "ななつ", "ななか"},
	"8日":    {"はちにち", "やっつ", "やっか"},
	"9日":    {"くにち", "ここのつ", "きゅうにち"},
	"10日":   {"じゅうにち", "とお", "とおにち"},
	"14日":   {"じゅうよんにち", "じゅうしにち", "じゅうよっつ"},
	"20日":   {"にじゅうにち", "はたち", "ふつか"},
	"24日":   {"にじゅうよんにち", "にじゅうしにち", "にじゅうよっつ"},
	"20歳":   {"ふつか", "はつか", "にじゅうさい"},
	"3階":    {"さっかい", "さんばい", "みっかい"},
	"100":   {"いっぴゃく", "いちひゃく", "ひゃっ"},
	"1000":  {"いちせん", "いっせん", "せんえん"},
	"10000": {"まん", "じゅうせん", "いっまん"},
}

func CounterByKey(key string) (CounterItem, bool) {
	for _, c := range CounterItems {
		if c.ItemKey() == key {
			return c, true
		}
	}
	return CounterItem{}, false
}

var counterNumbers = []int{
	11, 14, 17, 19, 40, 70, 90,
	100, 300, 400, 600, 700, 800, 900,
	1000, 3000, 4000, 8000, 9000, 10000,
	365, 1500, 3800, 50000, 75000,
}

var CounterItems = buildCounterItems()

func buildCounterItems() []CounterItem {
	var out []CounterItem
	add := func(written, readings, counter, meaning string, group CounterGroup) {
		item := CounterItem{
			Written:  written,
			Readings: strings.Split(readings, "/"),
			Counter:  counter,
			Meaning:  meaning,
			Group:    group,
			Wrong:    counterWrong[written],
		}
		out = append(out, item)
	}
	for _, spec := range counterSpecs {
		for i, readings := range spec.readings {
			if readings == "" {
				continue
			}
			number := "何"
			if i < 10 {
				number = strconv.Itoa(i + 1)
			}
			add(number+spec.counter, readings, spec.counter, spec.meaning, spec.group)
		}
		for _, e := range counterExtras {
			if e.counter == spec.counter {
				add(strconv.Itoa(e.n)+spec.counter, e.readings, spec.counter, spec.meaning, spec.group)
			}
		}
	}
	for _, n := range counterNumbers {
		add(strconv.Itoa(n), strings.Join(NumberReadings(n), "/"), "", "數字", CounterNumbers)
	}
	return out
}

var (
	digitReadings    = [10][]string{nil, {"いち"}, {"に"}, {"さん"}, {"よん", "し"}, {"ご"}, {"ろく"}, {"なな", "しち"}, {"はち"}, {"きゅう", "く"}}
	hundredReadings  = [10]string{"", "ひゃく", "にひゃく", "さんびゃく", "よんひゃく", "ごひゃく", "ろっぴゃく", "ななひゃく", "はっぴゃく", "きゅうひゃく"}
	thousandReadings = [10]string{"", "せん", "にせん", "さんぜん", "よんせん", "ごせん", "ろくせん", "ななせん", "はっせん", "きゅうせん"}
)

func NumberReadings(n int) []string {
	if n <= 0 || n >= 100_000_000 {
		return nil
	}
	if n >= 10000 {
		man, rest := n/10000, n%10000
		head := belowTenThousand(man)
		if man == 1 {
			head = "いち"
		}
		return []string{head + "まん" + belowTenThousand(rest)}
	}
	if n < 100 {
		tens, units := n/10, n%10
		var prefixes []string
		switch tens {
		case 0:
			prefixes = []string{""}
		case 1:
			prefixes = []string{"じゅう"}
		default:
			prefixes = []string{digitReadings[tens][0] + "じゅう"}
		}
		suffixes := []string{""}
		if units > 0 {
			suffixes = digitReadings[units]
			if tens == 0 {
				suffixes = suffixes[:1]
			}
		}
		var out []string
		for _, p := range prefixes {
			for _, s := range suffixes {
				out = append(out, p+s)
			}
		}
		return out
	}
	return []string{belowTenThousand(n)}
}

func belowTenThousand(n int) string {
	var b strings.Builder
	b.WriteString(thousandReadings[n/1000])
	b.WriteString(hundredReadings[n/100%10])
	if t := n / 10 % 10; t > 0 {
		if t > 1 {
			b.WriteString(digitReadings[t][0])
		}
		b.WriteString("じゅう")
	}
	if u := n % 10; u > 0 {
		b.WriteString(digitReadings[u][0])
	}
	return b.String()
}
