package reading

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Feed markup is converted to text and ruby pairs, never passed through as HTML.
func parseHTML(value string) ([]domain.RubySegment, error) {
	d := xml.NewDecoder(strings.NewReader("<root>" + value + "</root>"))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	var out []domain.RubySegment
	var base, reading strings.Builder
	ruby, annotation, ignored := 0, 0, 0
	ignoredName := ""
	appendText := func(text string) {
		if text == "" {
			return
		}
		if ruby > 0 {
			if annotation > 0 {
				reading.WriteString(text)
			} else {
				base.WriteString(text)
			}
		} else if len(out) > 0 && out[len(out)-1].Reading == "" {
			out[len(out)-1].Text += text
		} else {
			out = append(out, domain.RubySegment{Text: text})
		}
	}
	for {
		// RSS contains HTML, whose optional closing tags are not XML nesting.
		token, err := d.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse feed markup: %w", err)
		}
		switch t := token.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if ignored > 0 {
				if name == ignoredName {
					ignored++
				}
				continue
			}
			switch name {
			case "script", "style", "iframe", "figure", "video", "audio", "noscript", "rp":
				ignored = 1
				ignoredName = name
			case "ruby":
				ruby++
			case "rt":
				annotation++
			case "p", "div", "br", "li", "h1", "h2", "h3", "blockquote":
				appendText("\n")
			}
		case xml.EndElement:
			if ignored > 0 {
				if strings.ToLower(t.Name.Local) == ignoredName {
					ignored--
				}
				continue
			}
			switch strings.ToLower(t.Name.Local) {
			case "rt":
				annotation = max(0, annotation-1)
			case "ruby":
				ruby = max(0, ruby-1)
				if ruby == 0 && base.Len() > 0 {
					out = append(out, domain.RubySegment{Text: base.String(), Reading: strings.TrimSpace(reading.String())})
					base.Reset()
					reading.Reset()
				}
			case "p", "div", "li", "h1", "h2", "h3", "blockquote":
				appendText("\n")
			}
		case xml.CharData:
			if ignored == 0 {
				appendText(string(t))
			}
		}
	}
	return out, nil
}

func plainText(segments []domain.RubySegment) string {
	var b strings.Builder
	for _, s := range segments {
		b.WriteString(s.Text)
	}
	return b.String()
}

const (
	sentenceEnds   = "。！？"
	openingQuotes  = "「『（"
	closingQuotes  = "」』）"
	lineBreaks     = "\n\r"
	afterQuotation = openingQuotes + lineBreaks + " 　"
)

// splitSentences cuts text into sentences. Quotation marks that close right
// after a sentence stay with it, and so does the と of 「行きます。」と言いました。
func splitSentences(segments []domain.RubySegment) [][]domain.RubySegment {
	out := make([][]domain.RubySegment, 0)
	var line []domain.RubySegment
	flush := func() {
		if strings.TrimSpace(plainText(line)) != "" {
			out = append(out, line)
		}
		line = nil
	}
	for _, s := range segments {
		if s.Reading != "" {
			line = append(line, s)
			continue
		}
		var b strings.Builder
		runes := []rune(s.Text)
		ended := false
		for i, r := range runes {
			lineBreak, closing := strings.ContainsRune(lineBreaks, r), strings.ContainsRune(closingQuotes, r)
			if !lineBreak {
				b.WriteRune(r)
			}
			ended = strings.ContainsRune(sentenceEnds, r) || ended && closing
			cut := lineBreak || ended
			if ended && i+1 < len(runes) {
				next := runes[i+1]
				cut = !strings.ContainsRune(closingQuotes, next) && (!closing || strings.ContainsRune(afterQuotation, next))
			}
			if cut {
				if b.Len() > 0 {
					line = append(line, domain.RubySegment{Text: b.String()})
					b.Reset()
				}
				flush()
			}
		}
		if b.Len() > 0 {
			line = append(line, domain.RubySegment{Text: b.String()})
		}
	}
	flush()
	return out
}

// SplitText cuts plain text into sentences.
func SplitText(text string) []string {
	var out []string
	for _, line := range splitSentences([]domain.RubySegment{{Text: text}}) {
		out = append(out, strings.TrimSpace(plainText(line)))
	}
	return out
}
