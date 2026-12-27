package domain

import "strings"

// zhuyinInitials hold two-letter initials before the one-letter ones they
// start with.
var zhuyinInitials = []struct{ pinyin, zhuyin string }{
	{"zh", "ㄓ"},
	{"ch", "ㄔ"},
	{"sh", "ㄕ"},
	{"b", "ㄅ"},
	{"p", "ㄆ"},
	{"m", "ㄇ"},
	{"f", "ㄈ"},
	{"d", "ㄉ"},
	{"t", "ㄊ"},
	{"n", "ㄋ"},
	{"l", "ㄌ"},
	{"g", "ㄍ"},
	{"k", "ㄎ"},
	{"h", "ㄏ"},
	{"j", "ㄐ"},
	{"q", "ㄑ"},
	{"x", "ㄒ"},
	{"r", "ㄖ"},
	{"z", "ㄗ"},
	{"c", "ㄘ"},
	{"s", "ㄙ"},
}

// zhuyinFinals are keyed by the final as pinyin writes it after an initial,
// with v for ü.
var zhuyinFinals = map[string]string{
	"a": "ㄚ", "o": "ㄛ", "e": "ㄜ", "ai": "ㄞ", "ei": "ㄟ", "ao": "ㄠ", "ou": "ㄡ", "an": "ㄢ", "en": "ㄣ", "ang": "ㄤ", "eng": "ㄥ", "er": "ㄦ",
	"i": "ㄧ", "ia": "ㄧㄚ", "ie": "ㄧㄝ", "iao": "ㄧㄠ", "iu": "ㄧㄡ", "ian": "ㄧㄢ", "in": "ㄧㄣ", "iang": "ㄧㄤ", "ing": "ㄧㄥ",
	"u": "ㄨ", "ua": "ㄨㄚ", "uo": "ㄨㄛ", "uai": "ㄨㄞ", "ui": "ㄨㄟ", "uan": "ㄨㄢ", "un": "ㄨㄣ", "uang": "ㄨㄤ", "ong": "ㄨㄥ",
	"v": "ㄩ", "ve": "ㄩㄝ", "van": "ㄩㄢ", "vn": "ㄩㄣ", "iong": "ㄩㄥ",
}

// zhuyinBareFinals are the syllables without an initial that pinyin spells
// unlike the final after one.
var zhuyinBareFinals = map[string]string{
	"yi": "i", "ya": "ia", "ye": "ie", "yao": "iao", "you": "iu", "yan": "ian", "yin": "in", "yang": "iang", "ying": "ing",
	"yu": "v", "yue": "ve", "yuan": "van", "yun": "vn", "yong": "iong",
	"wu": "u", "wa": "ua", "wo": "uo", "wai": "uai", "wei": "ui", "wan": "uan", "wen": "un", "wang": "uang", "weng": "ong",
}

// Zhuyin writes one pinyin syllable with tone marks in Zhuyin, the letters
// Taiwan learns to read with; "" when it is not a syllable.
func Zhuyin(pinyin string) string {
	syllable := pinyinFinal(pinyin)
	initial, final := "", syllable
	for _, i := range zhuyinInitials {
		if rest, ok := strings.CutPrefix(syllable, i.pinyin); ok {
			initial, final = i.zhuyin, rest
			break
		}
	}
	if initial == "" {
		if bare, ok := zhuyinBareFinals[syllable]; ok {
			final = bare
		}
	} else if strings.Contains("ㄐㄑㄒ", initial) && strings.HasPrefix(final, "u") {
		final = "v" + final[1:]
	}
	letters, ok := zhuyinFinals[final]
	if !ok {
		return ""
	}
	// ㄓ and the letters like it are syllables of their own.
	if final == "i" && initial != "" && strings.Contains("ㄓㄔㄕㄖㄗㄘㄙ", initial) {
		letters = ""
	}
	return initial + letters + zhuyinTone(pinyin)
}

func zhuyinTone(pinyin string) string {
	switch {
	case strings.ContainsAny(pinyin, "áéíóúǘ"):
		return "ˊ"
	case strings.ContainsAny(pinyin, "ǎěǐǒǔǚ"):
		return "ˇ"
	case strings.ContainsAny(pinyin, "àèìòùǜ"):
		return "ˋ"
	default:
		return ""
	}
}
