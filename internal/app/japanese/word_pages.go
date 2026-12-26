package japanese

import (
	"net/http"
	"net/url"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// wordPages are the word list and the page of one word.
type wordPages struct {
	webpart.Host
	// mnemonics keeps the memory aids learners asked for; nil keeps none.
	mnemonics domain.WordMnemonicStore
}

func (p wordPages) pages() []webpart.Page {
	return []webpart.Page{
		{Name: "browse", Get: p.serveList},
		{Name: "browse/item", Get: p.serveItem, Requests: []webpart.Request{
			{Method: http.MethodPost, Path: "browse/item/mark", Serve: p.mark},
			{Method: http.MethodPost, Path: "mnemonic", Serve: p.writeMnemonic},
		}},
	}
}

// wordHref links to a word's page. The "Kanji\tKana" key is query-escaped, so
// it survives as one URL-safe parameter.
func wordHref(key string) string {
	return "/ui/browse/item?key=" + url.QueryEscape(key)
}

// wordDetail is the DetailHref of the drills that practise catalog words.
func wordDetail(h webpart.Host) func(key string) string {
	return func(key string) string {
		if _, ok := h.Catalog().FindWord(key); !ok {
			return ""
		}
		return wordHref(key)
	}
}
