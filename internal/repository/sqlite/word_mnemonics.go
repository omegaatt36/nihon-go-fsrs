package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

var _ learner.MnemonicStore = (*Store)(nil)

type wordMnemonicBody struct {
	Tip      string                `json:"tip"`
	Examples []wordMnemonicExample `json:"examples"`
}

type wordMnemonicExample struct {
	Target  string `json:"Japanese"`
	Reading string
	Meaning string
}

func (s *Store) WordMnemonic(ctx context.Context, userID int64, itemKey, locale string) (learner.Mnemonic, bool, error) {
	row, err := s.queries.GetWordMnemonic(ctx, sqlitedb.GetWordMnemonicParams{UserID: userID, ItemKey: itemKey, Locale: locale})
	if errors.Is(err, sql.ErrNoRows) {
		return learner.Mnemonic{}, false, nil
	}
	if err != nil {
		return learner.Mnemonic{}, false, fmt.Errorf("sqlite: load word mnemonic: %w", err)
	}
	var b wordMnemonicBody
	if err := json.Unmarshal([]byte(row.Body), &b); err != nil {
		return learner.Mnemonic{}, false, fmt.Errorf("sqlite: decode word mnemonic: %w", err)
	}
	at, err := parseTime(row.CreatedAt)
	if err != nil {
		return learner.Mnemonic{}, false, fmt.Errorf("sqlite: word mnemonic time: %w", err)
	}
	examples := make([]learner.MnemonicExample, len(b.Examples))
	for i, e := range b.Examples {
		examples[i] = learner.MnemonicExample(e)
	}
	return learner.Mnemonic{Tip: b.Tip, Examples: examples, Created: at}, true, nil
}

func (s *Store) SaveWordMnemonic(ctx context.Context, userID int64, itemKey, locale string, m learner.Mnemonic) error {
	examples := make([]wordMnemonicExample, len(m.Examples))
	for i, e := range m.Examples {
		examples[i] = wordMnemonicExample(e)
	}
	body, err := json.Marshal(wordMnemonicBody{Tip: m.Tip, Examples: examples})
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
