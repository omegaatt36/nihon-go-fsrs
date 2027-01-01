package japanese

import (
	"context"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type mnemonicWord struct {
	Kanji   string
	Kana    string
	Meaning string
	English string
	Level   string
}

func wordMnemonics(h host, store learner.MnemonicStore) webpart.Mnemonics {
	return webpart.Mnemonics{
		Host: h, Store: store, Kinds: []study.ItemKind{domain.ItemVocab, domain.ItemVerb, domain.ItemAdjective},
		Word: func(ctx context.Context, userID int64, key string) (any, bool) {
			w, found := h.FindWord(ctx, userID, key)
			return mnemonicWord{w.Kanji, w.Kana, w.Simple, w.English, string(w.Level)}, found
		},
	}
}
