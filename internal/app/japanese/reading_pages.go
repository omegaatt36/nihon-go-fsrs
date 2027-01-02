package japanese

import (
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/passage"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

const ownTitleLength = 24

type readingPages struct {
	host
	reader *reading.Reader
	index  *readingCatalogIndex
	own    passage.OwnTexts
}

func newReadingPages(h host, reader *reading.Reader, ownTexts learner.OwnTextStore) readingPages {
	rd := readingPages{host: h, reader: reader, index: newReadingCatalogIndex(h.catalog.Words)}
	rd.own = passage.OwnTexts{
		Host: h, Store: ownTexts, Split: reading.SplitText, Problem: notJapanese, KnownPct: rd.knownPct,
		PerMinute: reading.RunesPerMinute, TitleLength: ownTitleLength,
	}
	return rd
}

func (rd readingPages) page() webpart.Page {
	tutor := passage.Tutor{Host: rd, Feed: rd.tutoredFeed}
	return webpart.Page{Name: "reading", Get: rd.serve, Requests: append([]webpart.Request{
		{Method: http.MethodPost, Path: "reading/shadow", Serve: rd.rate},
		{Method: http.MethodPost, Path: "reading/ask", Serve: tutor.Ask},
		{Method: http.MethodPost, Path: "reading/own/story", Serve: rd.story},
		{Method: http.MethodGet, Path: "reading/words", Serve: rd.sentenceWords},
		{Method: http.MethodPost, Path: "reading/learn-next", Serve: rd.learnNext},
	}, rd.own.Requests()...)}
}

func notJapanese(r *http.Request, text string) string {
	if domain.HasKana(text) {
		return ""
	}
	return webpart.LocaleText(r, "Paste a text in Japanese. This one has no kana.", "請貼上日文文章，這段文字裡沒有假名。")
}

var dictionaryCredit = webpart.Credit{Name: "Kagome + IPA dictionary", URL: "https://github.com/ikawaha/kagome", License: "MIT / IPA Dictionary License"}

func feedCredits(reader *reading.Reader) []webpart.Credit {
	var credits []webpart.Credit
	for _, s := range reader.Sources() {
		if !s.Graded {
			credits = append(credits, webpart.Credit{Name: s.Name, URL: s.URL, License: s.License})
		}
	}
	return credits
}
