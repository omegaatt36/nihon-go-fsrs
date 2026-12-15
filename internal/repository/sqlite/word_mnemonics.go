package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var _ domain.WordMnemonicStore = (*Store)(nil)

type wordMnemonicBody struct {
	Tip      string                   `json:"tip"`
	Examples []domain.MnemonicExample `json:"examples"`
}

func (s *Store) WordMnemonic(ctx context.Context, userID int64, itemKey, locale string) (domain.WordMnemonic, bool, error) {
	var body, created string
	err := s.db.QueryRowContext(ctx,
		`SELECT body, created_at FROM word_mnemonics WHERE user_id=? AND item_key=? AND locale=?`,
		userID, itemKey, locale).Scan(&body, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.WordMnemonic{}, false, nil
	}
	if err != nil {
		return domain.WordMnemonic{}, false, fmt.Errorf("sqlite: load word mnemonic: %w", err)
	}
	var b wordMnemonicBody
	if err := json.Unmarshal([]byte(body), &b); err != nil {
		return domain.WordMnemonic{}, false, fmt.Errorf("sqlite: decode word mnemonic: %w", err)
	}
	at, err := parseTime(created)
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
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO word_mnemonics(user_id, item_key, locale, body, created_at) VALUES(?,?,?,?,?)
		 ON CONFLICT(user_id, item_key, locale) DO UPDATE SET body=excluded.body, created_at=excluded.created_at`,
		userID, itemKey, locale, string(body), formatTime(m.Created)); err != nil {
		return fmt.Errorf("sqlite: save word mnemonic: %w", err)
	}
	return nil
}
