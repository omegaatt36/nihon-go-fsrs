package practice

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type historyWriter interface {
	RecordAnswer(context.Context, study.Progress, study.Progress, bool, study.InputMode, bool) error
}

type practiceWriter interface {
	RecordPractice(context.Context, study.Progress, study.InputMode, time.Time, string, string) error
}

func recordAnswer(ctx context.Context, repo study.CardStore, card study.Progress, correct bool, mode study.InputMode, now time.Time, attempt study.AnswerAttempt) error {
	var fingerprint string
	recorder, _ := repo.(study.AnswerRecorder)
	if attempt.ID != "" {
		if recorder == nil {
			return fmt.Errorf("record answer with request ID: %w", errors.ErrUnsupported)
		}
		fingerprint = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q:%q:%q:%t:%d:%q", card.ItemKind, card.Direction, card.ItemKey, correct, mode, attempt.Picked)))
		found, err := recorder.AnswerRecorded(ctx, card.UserID, attempt.ID, fingerprint)
		if err != nil || found {
			return err
		}
	}
	prev, ok, err := repo.Get(ctx, card.UserID, card.ItemKind, card.Direction, card.ItemKey)
	if err != nil {
		return err
	}
	if !ok {
		prev = card
	}
	if ok && correct && prev.DueAt.After(now) {
		if writer, ok := repo.(practiceWriter); ok {
			err = writer.RecordPractice(ctx, prev, mode, now, attempt.ID, fingerprint)
		}
	} else {
		var next study.Progress
		if card.ItemKind == domain.ItemShadow {
			next, err = study.AdvanceShadow(prev, attempt.Picked, now)
		} else {
			next, err = study.Advance(prev, correct, now)
		}
		if err != nil {
			return err
		}
		if recorder != nil {
			err = recorder.RecordAnswerOnce(ctx, prev, next, correct, mode, !ok, attempt.ID, fingerprint)
		} else if writer, supported := repo.(historyWriter); supported {
			err = writer.RecordAnswer(ctx, prev, next, correct, mode, !ok)
		} else {
			err = repo.Upsert(ctx, next)
		}
	}
	if err != nil {
		return err
	}

	// A streak failure cannot undo an answer that already committed.
	_ = repo.RecordActivityDay(ctx, card.UserID, now)
	return nil
}
