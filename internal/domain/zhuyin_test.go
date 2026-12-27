package domain

import "testing"

func TestZhuyin(t *testing.T) {
	tests := map[string]string{
		"shān": "ㄕㄢ", "shí": "ㄕˊ", "zǐ": "ㄗˇ", "rì": "ㄖˋ", "xué": "ㄒㄩㄝˊ", "jú": "ㄐㄩˊ", "quán": "ㄑㄩㄢˊ", "xiōng": "ㄒㄩㄥ",
		"liù": "ㄌㄧㄡˋ", "huí": "ㄏㄨㄟˊ", "chūn": "ㄔㄨㄣ", "nǚ": "ㄋㄩˇ", "lǜ": "ㄌㄩˋ", "dōng": "ㄉㄨㄥ", "guó": "ㄍㄨㄛˊ",
		"yī": "ㄧ", "yǒu": "ㄧㄡˇ", "yuè": "ㄩㄝˋ", "yuán": "ㄩㄢˊ", "yòng": "ㄩㄥˋ", "wǔ": "ㄨˇ", "wèi": "ㄨㄟˋ", "wén": "ㄨㄣˊ", "wáng": "ㄨㄤˊ",
		"ān": "ㄢ", "ěr": "ㄦˇ", "": "", "xyz": "",
	}
	for pinyin, want := range tests {
		if got := Zhuyin(pinyin); got != want {
			t.Errorf("Zhuyin(%q) = %q, want %q", pinyin, got, want)
		}
	}
}
