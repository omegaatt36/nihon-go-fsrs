package domain

import "unicode"

// Furigana splits text into ruby segments, pairing each run of kanji (and any
// other letter whose sound is not written, such as a digit) with its part of
// reading, the whole text read in kana. Kana in text anchor the split; marks
// and spaces need no reading. ok is false when reading does not fit text, so
// the caller can show the reading on its own instead.
func Furigana(text, reading string) ([]RubySegment, bool) {
	type run struct {
		text  string
		kind  byte // 'k' kana, 'r' needs a reading, 's' silent
		match []rune
	}
	var runs []run
	for _, r := range text {
		kind := byte('r')
		switch {
		case isKana(r):
			kind = 'k'
		case unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r):
			kind = 's'
		}
		if n := len(runs); n > 0 && runs[n-1].kind == kind {
			runs[n-1].text += string(r)
			continue
		}
		runs = append(runs, run{text: string(r), kind: kind})
	}
	var want []rune
	for _, r := range reading {
		if isKana(r) {
			want = append(want, []rune(foldKana(string(r)))...)
		}
	}
	for i := range runs {
		if runs[i].kind == 'k' {
			runs[i].match = []rune(foldKana(runs[i].text))
		}
	}

	// ends[i] is where run i's reading ends once a fit is found; dead
	// remembers (run, position) pairs that cannot lead to a fit.
	ends := make([]int, len(runs))
	dead := map[[2]int]bool{}
	var fit func(i, pos int) bool
	fit = func(i, pos int) bool {
		if i == len(runs) {
			return pos == len(want)
		}
		if dead[[2]int{i, pos}] {
			return false
		}
		switch runs[i].kind {
		case 's':
			ends[i] = pos
			if fit(i+1, pos) {
				return true
			}
		case 'k':
			m := runs[i].match
			if pos+len(m) <= len(want) && string(want[pos:pos+len(m)]) == string(m) {
				ends[i] = pos + len(m)
				if fit(i+1, ends[i]) {
					return true
				}
			}
		default:
			for end := pos + 1; end <= len(want); end++ {
				ends[i] = end
				if fit(i+1, end) {
					return true
				}
			}
		}
		dead[[2]int{i, pos}] = true
		return false
	}
	if !fit(0, 0) {
		return nil, false
	}

	var segs []RubySegment
	pos := 0
	for i, r := range runs {
		if r.kind == 'r' {
			segs = append(segs, RubySegment{Text: r.text, Reading: string(want[pos:ends[i]])})
		} else if n := len(segs); n > 0 && segs[n-1].Reading == "" {
			segs[n-1].Text += r.text
		} else {
			segs = append(segs, RubySegment{Text: r.text})
		}
		pos = ends[i]
	}
	return segs, true
}
