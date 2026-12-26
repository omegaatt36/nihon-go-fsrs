package japanese

import (
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

// readingPages are the reading list and the reader, which also plays the
// sentences to shadow.
type readingPages struct {
	webpart.Host
	reader *reading.Reader
	// index looks the words of a text up in the word list.
	index *readingCatalogIndex
	// ownTexts keeps the texts learners paste to read; nil leaves them out.
	ownTexts domain.OwnTextStore
}

func newReadingPages(h webpart.Host, reader *reading.Reader, ownTexts domain.OwnTextStore) readingPages {
	return readingPages{Host: h, reader: reader, index: newReadingCatalogIndex(h.Catalog().Words), ownTexts: ownTexts}
}

func (rd readingPages) page() webpart.Page {
	return webpart.Page{Name: "reading", Get: rd.serve, Requests: []webpart.Request{
		{Method: http.MethodPost, Path: "reading/shadow", Serve: rd.rate},
		{Method: http.MethodPost, Path: "reading/ask", Serve: rd.ask},
		{Method: http.MethodPost, Path: "reading/own", Serve: rd.saveOwn},
		{Method: http.MethodPost, Path: "reading/own/story", Serve: rd.story},
		{Method: http.MethodPost, Path: "reading/own/delete", Serve: rd.deleteOwn},
		{Method: http.MethodGet, Path: "reading/words", Serve: rd.sentenceWords},
		{Method: http.MethodPost, Path: "reading/learn-next", Serve: rd.learnNext},
	}}
}

// dictionaryCredit names the dictionary behind every reading.
var dictionaryCredit = webpart.Credit{Name: "Kagome + IPA dictionary", URL: "https://github.com/ikawaha/kagome", License: "MIT / IPA Dictionary License"}

// feedCredits names the remote feeds and their licences.
func feedCredits(reader *reading.Reader) []webpart.Credit {
	var credits []webpart.Credit
	for _, s := range reader.Sources() {
		if !s.Graded {
			credits = append(credits, webpart.Credit{Name: s.Name, URL: s.URL, License: s.License})
		}
	}
	return credits
}
