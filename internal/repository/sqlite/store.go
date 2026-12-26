package sqlite

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

//go:embed schema.sql
var schemaSQL string

//go:embed schema_current.sql
var currentSchemaSQL string

// migrationAddProgressDirection rekeys progress to include direction. The
// file stays standalone so sqlc.yaml can include it in its schema list.
//
//go:embed migration_add_progress_direction.sql
var migrationAddProgressDirection string

//go:embed migration_repair_legacy_direction.sql
var migrationRepairLegacyDirection string

// migrationAddReminderDedup adds the daily reminder dedup table. The file
// stays standalone so sqlc.yaml can include it in its schema list.
//
//go:embed migration_add_reminder_dedup.sql
var migrationAddReminderDedup string

// migrationAddDailyActivity adds the daily activity table. The file
// stays standalone so sqlc.yaml can include it in its schema list.
//
//go:embed migration_add_daily_activity.sql
var migrationAddDailyActivity string

// migrationAddReminderSettings adds the per-user reminder settings table. See
// the .sql twin for why the file exists standalone.
//
//go:embed migration_add_reminder_settings.sql
var migrationAddReminderSettings string

// migrationAddWordMarks adds the per-user word mark table. The file stays
// standalone so sqlc.yaml can include it in its schema list.
//
//go:embed migration_add_word_marks.sql
var migrationAddWordMarks string

// migrationFSRSProgress replaces the Leitner progress table with the FSRS
// one, discarding existing progress. The file stays standalone so sqlc.yaml
// can include it in its schema list.
//
//go:embed migration_fsrs_progress.sql
var migrationFSRSProgress string

//go:embed migration_answer_history.sql
var migrationAnswerHistory string

//go:embed migration_daily_plan.sql
var migrationDailyPlan string

// migrationTimezone replaces the UTC offset columns with IANA zone names. The
// file stays standalone so sqlc.yaml can include it in its schema list.
//
//go:embed migration_timezone.sql
var migrationTimezone string

// migrationSessions adds the persistent session table.
//
//go:embed migration_sessions.sql
var migrationSessions string

// migrationLearnerPreferences adds the per-user settings/prefs blob table.
//
//go:embed migration_learner_preferences.sql
var migrationLearnerPreferences string

// migrationItemIntroductions keys daily-plan reservations by item kind.
//
//go:embed migration_item_introductions.sql
var migrationItemIntroductions string

//go:embed migration_answer_receipts.sql
var migrationAnswerReceipts string

//go:embed migration_drop_plan_minutes.sql
var migrationDropPlanMinutes string

//go:embed migration_live_sessions.sql
var migrationLiveSessions string

// migrationCourses adds learner-imported textbook courses.
//
//go:embed migration_courses.sql
var migrationCourses string

//go:embed migration_ai_usage.sql
var migrationAIUsage string

//go:embed migration_word_mnemonics.sql
var migrationWordMnemonics string

//go:embed migration_live_review.sql
var migrationLiveReview string

//go:embed migration_corrections.sql
var migrationCorrections string

// migrationCourseSeries adds a course's series, volume and the order its
// lesson was last set in.
//
//go:embed migration_course_series.sql
var migrationCourseSeries string

// migrationCourseLessonForms adds the conjugation forms a lesson teaches.
//
//go:embed migration_course_lesson_forms.sql
var migrationCourseLessonForms string

// migrationAccessTokens adds the tokens AI assistants read progress with.
//
//go:embed migration_access_tokens.sql
var migrationAccessTokens string

// migrationOAuthGrants adds the permissions AI apps sign in with.
//
//go:embed migration_oauth_grants.sql
var migrationOAuthGrants string

// migrationLessonChecks adds each learner's best end-of-lesson check.
//
//go:embed migration_lesson_checks.sql
var migrationLessonChecks string

// migrationCourseDialogue adds each textbook lesson's dialogue.
//
//go:embed migration_course_dialogue.sql
var migrationCourseDialogue string

// migrationCardSuggestions adds the cards AI assistants suggest.
//
//go:embed migration_card_suggestions.sql
var migrationCardSuggestions string

// migrationAnswerMistakes keeps recent wrong answers for the mistake coach.
//
//go:embed migration_answer_mistakes.sql
var migrationAnswerMistakes string

// migrationAnswerState records the state each answer left its card in.
//
//go:embed migration_answer_state.sql
var migrationAnswerState string

// migrationMilestones adds the milestones each learner has reached.
//
//go:embed migration_milestones.sql
var migrationMilestones string

// migrationSessionDevices names each session's device and lets it renew.
//
//go:embed migration_session_devices.sql
var migrationSessionDevices string

// migrationSignInCodes adds pending one-time sign-in codes.
//
//go:embed migration_sign_in_codes.sql
var migrationSignInCodes string

// migrationIdentities adds the outside sign-ins learners linked.
//
//go:embed migration_identities.sql
var migrationIdentities string

// migrationPush adds browser notification subscriptions and the choice to get
// reminders over Telegram.
//
//go:embed migration_push.sql
var migrationPush string

// migrationAccounts adds the admin's decisions about accounts, the requests to
// join and the record of both.
//
//go:embed migration_accounts.sql
var migrationAccounts string

// migrationDailyPlanExtras adds the new items learners ask for beyond their
// daily limit.
//
//go:embed migration_daily_plan_extras.sql
var migrationDailyPlanExtras string

//go:embed migration_own_texts.sql
var migrationOwnTexts string

//go:embed migration_card_rests.sql
var migrationCardRests string

//go:embed migration_own_text_known.sql
var migrationOwnTextKnown string

// migrations is append-only once released. Index i+1 is the PRAGMA
// user_version after step i applies, so old versions keep their meaning.
var migrations = []string{
	schemaSQL,
	migrationAddProgressDirection,
	migrationRepairLegacyDirection,
	migrationAddReminderDedup,
	migrationAddDailyActivity,
	migrationAddReminderSettings,
	migrationAddWordMarks,
	migrationFSRSProgress,
	migrationAnswerHistory,
	migrationDailyPlan,
	migrationSessions,
	migrationTimezone,
	migrationLearnerPreferences,
	migrationItemIntroductions,
	migrationAnswerReceipts,
	migrationDropPlanMinutes,
	migrationLiveSessions,
	migrationCourses,
	migrationAIUsage,
	migrationWordMnemonics,
	migrationLiveReview,
	migrationCorrections,
	migrationCourseSeries,
	migrationCourseLessonForms,
	migrationAccessTokens,
	migrationOAuthGrants,
	migrationLessonChecks,
	migrationCourseDialogue,
	migrationCardSuggestions,
	migrationAnswerMistakes,
	migrationAnswerState,
	migrationMilestones,
	migrationSessionDevices,
	migrationSignInCodes,
	migrationIdentities,
	migrationPush,
	migrationAccounts,
	migrationDailyPlanExtras,
	migrationOwnTexts,
	migrationCardRests,
	migrationOwnTextKnown,
}

// Store wraps the *sql.DB and generated sqlc queries for the progress table.
type Store struct {
	db      *sql.DB
	queries *sqlitedb.Queries
}

// Open opens the SQLite database at path and applies pending migrations.
// It creates missing parent directories, and accepts ":memory:" for tests.
func Open(ctx context.Context, path string) (*Store, error) {
	if path != ":memory:" {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("sqlite: create db directory %s: %w", dir, err)
			}
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open %s: %w", path, err)
	}
	db.SetMaxOpenConns(1) // SQLite is single-writer, so extra connections risk "database is locked"

	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout = 5000;"); err != nil {
		db.Close()
		return nil, fmt.Errorf("sqlite: set busy_timeout: %w", err)
	}
	if _, _, err := inspectDatabase(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	if path != ":memory:" {
		if _, err := db.ExecContext(ctx, "PRAGMA journal_mode = WAL;"); err != nil {
			db.Close()
			return nil, fmt.Errorf("sqlite: set journal_mode=WAL: %w", err)
		}
	}

	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, queries: sqlitedb.New(db)}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// migrate applies steps beyond the current PRAGMA user_version, each in a
// transaction that also bumps user_version, so a crash cannot desync them.
func migrate(ctx context.Context, db *sql.DB) error {
	version, fresh, err := inspectDatabase(ctx, db)
	if err != nil {
		return err
	}
	if fresh {
		return applyCurrentSchema(ctx, db)
	}
	for i := version; i < len(migrations); i++ {
		start := time.Now()
		if err := applyMigration(ctx, db, i); err != nil {
			return err
		}
		slog.InfoContext(ctx, "sqlite migration committed", "from", i, "to", i+1, "elapsed", time.Since(start))
	}
	return nil
}

// Check the legacy progress columns before enabling WAL on a user-supplied file.
func inspectDatabase(ctx context.Context, db *sql.DB) (version int, fresh bool, err error) {
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, false, fmt.Errorf("sqlite: read user_version: %w", err)
	}
	if version < 0 || version > len(migrations) {
		return 0, false, fmt.Errorf("sqlite: unsupported schema version %d (supported 0..%d), use a compatible binary or restore a backup", version, len(migrations))
	}
	if version == 0 {
		if err := db.QueryRowContext(ctx, "SELECT NOT EXISTS (SELECT 1 FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*')").Scan(&fresh); err != nil {
			return 0, false, fmt.Errorf("sqlite: inspect schema: %w", err)
		}
		if fresh {
			return 0, true, nil
		}
	}
	var known bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='progress')
        AND (SELECT count(*) FROM pragma_table_info('progress') WHERE name IN
        ('user_id','item_kind','item_key','due_at','correct','wrong','last_seen')) = 7
        AND EXISTS(SELECT 1 FROM pragma_table_info('progress') WHERE name = CASE WHEN ? < 8 THEN 'box' ELSE 'stability' END)`, version).Scan(&known); err != nil {
		return 0, false, fmt.Errorf("sqlite: inspect progress: %w", err)
	}
	if !known {
		return 0, false, fmt.Errorf("sqlite: unrecognized database, check the configured path")
	}
	return version, false, nil
}

// applyCurrentSchema creates the final table shape and sets user_version to
// len(migrations) directly, so a fresh install never replays old migrations.
func applyCurrentSchema(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin fresh schema: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, currentSchemaSQL); err != nil {
		return fmt.Errorf("sqlite: apply current schema: %w", err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(migrations))); err != nil {
		return fmt.Errorf("sqlite: set user_version to %d: %w", len(migrations), err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit fresh schema: %w", err)
	}
	return nil
}

func applyMigration(ctx context.Context, db *sql.DB, i int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin migration %d: %w", i+1, err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
		return fmt.Errorf("sqlite: apply migration %d: %w", i+1, err)
	}
	// PRAGMA user_version rejects bound parameters, and i+1 is never user input.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
		return fmt.Errorf("sqlite: bump user_version to %d: %w", i+1, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit migration %d: %w", i+1, err)
	}
	return nil
}
