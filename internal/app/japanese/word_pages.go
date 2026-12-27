package japanese

import (
	"net/http"
	"net/url"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type wordPages struct {
	webpart.Host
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

func wordHref(key string) string {
	return "/ui/browse/item?key=" + url.QueryEscape(key)
}

func wordDetail(h webpart.Host) func(key string) string {
	return func(key string) string {
		if _, ok := h.Catalog().FindWord(key); !ok {
			return ""
		}
		return wordHref(key)
	}
}
