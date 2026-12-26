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

//go:embed migration_add_progress_direction.sql
var migrationAddProgressDirection string

//go:embed migration_repair_legacy_direction.sql
var migrationRepairLegacyDirection string

//go:embed migration_add_reminder_dedup.sql
var migrationAddReminderDedup string

//go:embed migration_add_daily_activity.sql
var migrationAddDailyActivity string

//go:embed migration_add_reminder_settings.sql
var migrationAddReminderSettings string

//go:embed migration_add_word_marks.sql
var migrationAddWordMarks string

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

//go:embed migration_application_id.sql
var migrationApplicationID string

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
	migrationApplicationID,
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
	version, _, err := inspectDatabase(ctx, db)
	if err != nil {
		db.Close()
		return nil, err
	}
	if path != ":memory:" {
		if _, err := db.ExecContext(ctx, "PRAGMA journal_mode = WAL;"); err != nil {
			db.Close()
			return nil, fmt.Errorf("sqlite: set journal_mode=WAL: %w", err)
		}
	}

	if version < len(migrations) {
		if err := migrate(ctx, db, path); err != nil {
			db.Close()
			return nil, err
		}
	}
	return &Store{db: db, queries: sqlitedb.New(db)}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// Keep the writer lock from the version check through commit. A failed
// upgrade leaves the entire database at the version in the backup.
func migrate(ctx context.Context, db *sql.DB, path string) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("sqlite: lock for upgrade: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK") }()
	version, fresh, err := inspectDatabase(ctx, conn)
	if err != nil {
		return err
	}
	if version == len(migrations) {
		return nil
	}
	start := time.Now()
	if fresh {
		if _, err := conn.ExecContext(ctx, currentSchemaSQL); err != nil {
			return fmt.Errorf("sqlite: apply current schema: %w", err)
		}
	} else {
		backup, err := backupBeforeUpgrade(ctx, path, version)
		if err != nil {
			return fmt.Errorf("sqlite: backup before upgrade from %d: %w", version, err)
		}
		slog.InfoContext(ctx, "sqlite backup complete", "path", backup)
		for i := version; i < len(migrations); i++ {
			if _, err := conn.ExecContext(ctx, migrations[i]); err != nil {
				return fmt.Errorf("sqlite: apply migration %d: %w", i+1, err)
			}
		}
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(migrations))); err != nil {
		return fmt.Errorf("sqlite: set user_version: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("sqlite: commit upgrade: %w", err)
	}
	if !fresh {
		slog.InfoContext(ctx, "sqlite upgrade committed", "from", version, "to", len(migrations), "elapsed", time.Since(start))
	}
	return nil
}

type schemaReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Check the legacy progress columns before enabling WAL on a user-supplied file.
func inspectDatabase(ctx context.Context, db schemaReader) (version int, fresh bool, err error) {
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, false, fmt.Errorf("sqlite: read user_version: %w", err)
	}
	if version < 0 || version > len(migrations) {
		return 0, false, fmt.Errorf("sqlite: unsupported schema version %d (supported 0..%d), use a compatible binary or restore a backup", version, len(migrations))
	}
	// Version 42 stamps existing databases with the NGFS identifier.
	const applicationID = 0x4E474653
	var id int
	if err := db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&id); err != nil {
		return 0, false, fmt.Errorf("sqlite: read application_id: %w", err)
	}
	if id != applicationID && (id != 0 || version >= 42) {
		return 0, false, fmt.Errorf("sqlite: unexpected application ID %d", id)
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
