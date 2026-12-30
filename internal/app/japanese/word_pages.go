package japanese

import (
	"net/http"
	"net/url"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
)

type wordPages struct {
	host
	mnemonics learner.MnemonicStore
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

func wordHref(key string) string {
	return "/ui/browse/item?key=" + url.QueryEscape(key)
}

func wordDetail(h host) func(key string) string {
	return func(key string) string {
		if _, ok := h.catalog.FindWord(key); !ok {
			return ""
		}
		return wordHref(key)
	}
}
