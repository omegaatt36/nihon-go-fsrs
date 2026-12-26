package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

var _ domain.WordMnemonicStore = (*Store)(nil)

type wordMnemonicBody struct {
	Tip      string                   `json:"tip"`
	Examples []domain.MnemonicExample `json:"examples"`
}

func (s *Store) WordMnemonic(ctx context.Context, userID int64, itemKey, locale string) (domain.WordMnemonic, bool, error) {
	row, err := s.queries.GetWordMnemonic(ctx, sqlitedb.GetWordMnemonicParams{UserID: userID, ItemKey: itemKey, Locale: locale})
	if errors.Is(err, sql.ErrNoRows) {
		return domain.WordMnemonic{}, false, nil
	}
	if err != nil {
		return domain.WordMnemonic{}, false, fmt.Errorf("sqlite: load word mnemonic: %w", err)
	}
	var b wordMnemonicBody
	if err := json.Unmarshal([]byte(row.Body), &b); err != nil {
		return domain.WordMnemonic{}, false, fmt.Errorf("sqlite: decode word mnemonic: %w", err)
	}
	at, err := parseTime(row.CreatedAt)
	if err != nil {
		return domain.WordMnemonic{}, false, fmt.Errorf("sqlite: word mnemonic time: %w", err)
	}
	return domain.WordMnemonic{Tip: b.Tip, Examples: b.Examples, Created: at}, true, nil
}

// SaveWordMnemonic replaces the learner's earlier aid for the word, so asking
// again swaps it rather than piling up versions.
func (s *Store) SaveWordMnemonic(ctx context.Context, userID int64, itemKey, locale string, m domain.WordMnemonic) error {
	body, err := json.Marshal(wordMnemonicBody{Tip: m.Tip, Examples: m.Examples})
	if err != nil {
		return fmt.Errorf("sqlite: encode word mnemonic: %w", err)
	}
	if err := s.queries.SaveWordMnemonic(ctx, sqlitedb.SaveWordMnemonicParams{
		UserID: userID, ItemKey: itemKey, Locale: locale, Body: string(body), CreatedAt: formatTime(m.Created),
	}); err != nil {
		return fmt.Errorf("sqlite: save word mnemonic: %w", err)
	}
	return nil
}
