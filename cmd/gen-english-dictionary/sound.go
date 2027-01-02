package main

import "strings"

type soundBook map[string]string

func readSounds(path string) (soundBook, error) {
	book := soundBook{}
	err := eachLine(path, func(line string) error {
		line, _, _ = strings.Cut(line, "#")
		word, phones, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok && !strings.HasPrefix(line, ";;;") && !strings.Contains(word, "(") {
			book[strings.ToLower(word)] = ipaOf(strings.Fields(phones))
		}
		return nil
	})
	return book, err
}

func (b soundBook) ipa(text string) string {
	words := strings.FieldsFunc(text, func(c rune) bool { return c == ' ' || c == '-' })
	if whole, ok := b[text]; ok {
		return whole
	}
	for i, word := range words {
		if weak, ok := weakSounds[word]; ok && len(words) > 1 {
			words[i] = weak
			continue
		}
		sound, ok := b[word]
		if !ok {
			return ""
		}
		words[i] = sound
	}
	return strings.Join(words, " ")
}

var vowelSounds = map[string]string{
	"AA": "ɑː", "AE": "æ", "AH": "ʌ", "AO": "ɔː", "AW": "aʊ", "AY": "aɪ", "EH": "e", "ER": "ɝː", "EY": "eɪ",
	"IH": "ɪ", "IY": "iː", "OW": "oʊ", "OY": "ɔɪ", "UH": "ʊ", "UW": "uː",
	"AH0": "ə", "ER0": "ɚ", "IY0": "i",
}

var consonantSounds = map[string]string{
	"B": "b", "CH": "tʃ", "D": "d", "DH": "ð", "F": "f", "G": "ɡ", "HH": "h", "JH": "dʒ", "K": "k", "L": "l", "M": "m", "N": "n",
	"NG": "ŋ", "P": "p", "R": "r", "S": "s", "SH": "ʃ", "T": "t", "TH": "θ", "V": "v", "W": "w", "Y": "j", "Z": "z", "ZH": "ʒ",
}

var onsets = onsetSet("P R|P L|P Y|B R|B L|B Y|T R|T W|D R|D W|K R|K L|K W|K Y|G R|G L|G W|F R|F L|F Y|V Y|TH R|TH W|SH R|HH Y|M Y|" +
	"S P|S T|S K|S M|S N|S L|S W|S F|S P R|S P L|S P Y|S T R|S K R|S K W|S K Y|S K L")

func onsetSet(list string) map[string]bool {
	set := map[string]bool{}
	for onset := range strings.SplitSeq(list, "|") {
		set[onset] = true
	}
	return set
}

var shortStressed = map[string]bool{"AE1": true, "AH1": true, "EH1": true, "IH1": true, "UH1": true}

var weakSounds = map[string]string{"a": "ə", "an": "ən", "and": "ənd", "for": "fɚ", "of": "əv", "the": "ðə", "to": "tə"}

func isVowel(phone string) bool { return strings.ContainsAny(phone, "012") }

func nextVowel(phones []string) byte {
	for _, phone := range phones {
		if isVowel(phone) {
			return phone[len(phone)-1]
		}
	}
	return 0
}

func respell(phones []string) []string {
	var out []string
	for i, phone := range phones {
		last := i == len(phones)-1
		switch {
		case phone == "ER0" && !last && isVowel(phones[i+1]):
			out = append(out, "AH0", "R")
		case phone == "IH2" && nextVowel(phones[:i]) == 0 && nextVowel(phones[i+1:]) == '1':
			out = append(out, "IH0")
		case phone == "IY2" && !last && isVowel(phones[i+1]):
			out = append(out, "IY0")
		case phone == "IY0" && i == 1 && phones[0] == "R" && !last && !isVowel(phones[i+1]):
			out = append(out, "IH0")
		default:
			out = append(out, phone)
		}
	}
	return out
}

func ipaOf(phones []string) string {
	phones = respell(phones)
	sounds, marks := make([]string, len(phones)), make([]string, len(phones))
	syllables, previous := 0, 0
	for i, phone := range phones {
		base := strings.TrimRight(phone, "012")
		if base == phone {
			sounds[i] = consonantSounds[phone]
			continue
		}
		sound, reduced := vowelSounds[phone]
		if !reduced {
			sound = vowelSounds[base]
		}
		sounds[i] = sound
		start := 0
		if syllables > 0 {
			start = onsetStart(phones, previous, i)
			if strings.HasSuffix(phone, "2") && start == previous && i-previous > 0 && shortStressed[phones[previous-1]] {
				start++
			}
		}
		marks[start] = map[byte]string{'1': "ˈ", '2': "ˌ"}[phone[len(phone)-1]]
		syllables++
		previous = i + 1
	}
	var out strings.Builder
	for i, sound := range sounds {
		if syllables > 1 {
			out.WriteString(marks[i])
		}
		out.WriteString(sound)
	}
	return out.String()
}

func onsetStart(phones []string, from, vowel int) int {
	start := vowel
	for i := vowel - 1; i >= from; i-- {
		if onset := strings.Join(phones[i:vowel], " "); onset == "NG" || i < vowel-1 && !onsets[onset] {
			break
		}
		start = i
	}
	return start
}
