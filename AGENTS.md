# AGENTS.md

Guidance for AI agents working in this repository. The [docs](docs/README.md)
are the authoritative product, configuration and architecture reference
([architecture](docs/architecture.md)); this file only adds what an agent needs
to work correctly here.

`nihon-go-fsrs` is a self-contained Japanese-learning drill app (Telegram Mini
App or local web app): shared FSRS-6 scheduling over built-in kana, beginner
vocabulary (`StarterWords`), conjugations, counters, and graded reading, plus
runtime-loaded external Data Packs (`--data-dir` / `NIHONGO_DATA_DIR`) and
audio clips (`--audio-dir` / `NIHONGO_AUDIO_DIR`). It ships as a static Go
binary with the SvelteKit frontend embedded; Node.js is a build dependency only.

## Commands

Use `task` (go-task) for anything the Taskfile covers. While iterating on a
single package, a targeted bare `go test ./internal/service/practice -run
TestRecordAnswer` is fine — but `task` (vet + full suite) must pass before
work is done:

| Command | Purpose |
|---|---|
| `task` | vet + test — the default verification for any Go change |
| `task fmt` | format (golangci-lint fmt: gofumpt + goimports + gci) and `go mod tidy` |
| `task lint` | golangci-lint run (CI pins v2.16.0 built with the go.mod toolchain; match it with `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0`) |
| `task build` | build SvelteKit, then both static binaries into `build/` |
| `task frontend` | npm ci, Svelte/TS check, tests, static build |
| `task frontend-verify` | rebuild and compare all committed frontend output |
| `task run-web` | dev-mode Mini App on :7003, no bot/Telegram needed |
| `task api-types` | compare the server's JSON in the Go tests with the hand-written types in `frontend/src/lib/models.ts` |
| `task integration` | the checks CI does not run: race detector, sqlc output, known vulnerabilities, browser and website acceptance, container image. Needs Chrome and Docker; without them run the parts that work and say which did not |
| `task site` | build the website, `docs/` included, and check its links and translations |
| `task sqlc` | regenerate `internal/repository/sqlite/sqlitedb` after editing `queries.sql`/`schema.sql` |
| `task pack-open` / `pack-jmdict` | download open JMdict + Tatoeba + JLPT CSVs and generate `./tmp/open-pack` |
| `task pack-anki` / `gen-particles` / `gen-cloze` / `gen-kana-audio` | build external Data Pack JSONs and audio clips into `--data-dir` / `--audio-dir` |

- **Always run `task fmt` after editing code** so formatting matches the
  repo's conventions, and `task` before considering work done.
- The dev DB is `./tmp/nihon-go.db` (gitignored, created on first run);
  `task run-web-clean` resets it and `task db-dump` prints its state
  distribution.
- Go tests use the stdlib `testing` package only — table-driven with
  `t.Run`, no assertion libraries. Tests use synthetic fixtures from
  `internal/testutil` or package-local test fixtures — never commit copyrighted
  decks or textbook data.
- Frontend source lives in `frontend/`; use Node.js 22+ and npm.
  `npm --prefix frontend run test` runs plain Node tests without test packages.
  CI uses Node.js 26. Type checks use TypeScript 7.0.2 via `svelte-check --tsgo`
  and the pinned `@typescript/native` alias. TypeScript 6 is a Svelte tool API
  dependency only.

## Architecture

Pragmatic clean layering; dependency direction points inward only:

- `cmd/web`, `cmd/bot` — binaries (web-only vs web + Telegram launch bot);
  each loads the optional `--data-dir` Data Pack (`datapack.Load`) and wires the
  SQLite store into `practice.ProgressRepository`. `cmd/internal/server` holds
  the flags and wiring they share.
- `cmd/pack-jmdict`, `cmd/pack-anki`, `cmd/gen-particles`, `cmd/gen-cloze`,
  `cmd/gen-kana-audio`, `cmd/check-reading` — standalone offline tools for
  building open-licensed or user-supplied external Data Packs and verifying
  reading feeds.
- `bootstrap/` — shared `urfave/cli` entry point for `cmd/web` and `cmd/bot`.
- `internal/app/webapp` — HTTP JSON API layer and embedded SvelteKit static frontend.
- `internal/app/japanese` — the drills and pages only Japanese has. It
  reaches the web app only through `internal/app/webpart`, and the web app does
  not import it.
- `internal/app/bot` — Telegram bot layer (start button, reminders, admin).
- `internal/service/practice` — question engines (`BuildQuizzes(*domain.Catalog)`)
  + the Japanese policy for the core due/new/seen scheduler (`study.Scheduler`).
- `internal/service/datapack` — loads optional external Data Pack JSON files into
  `*domain.Catalog` and extra `reading.Source` definitions.
- `internal/service/courseimport` — imports textbook course files from
  `NIHONGO_COURSES_DIR`; its tests fail if a course file is committed outside
  `testdata/`.
- `internal/service/reading` — built-in graded passages and RSS feeds.
- `internal/service/ai` — every call to Gemini, with its busy check, hourly
  limits and daily quotas; the webapp writes the prompts and reads the answers.
- `internal/domain` — kana tables, `StarterWords`, verb/adjective/counter
  rules, `Catalog`, `GrammarCatalog`, `OpenGrammar` (textbook-free N5 points in
  `StarterGrammar`, sentences from a pack's `grammar-examples.json`) and the
  Japanese drill kinds.
- `internal/repository/sqlite` — modernc.org/sqlite store; `sqlitedb/` is
  sqlc-generated.
- `core/` — public packages with nothing Japanese or app-specific in them, the
  start of the shared upstream core: `learning` (FSRS cards), `study`
  (`Progress`, `ItemKind`, answer history, daily plan, storage interfaces, the
  scheduler `Scheduler` and its `Policy`), `course` (the course file format,
  lessons, series and the course store interface), `mcp` (Model
  Context Protocol server), `otp` (one-time sign-in codes) and `coordinator`
  (starts/stops the Mini App server and bot together).

Rules:

- `service` and `domain` must never import `app` or `repository`; the concrete
  store is injected at `main` (checked by `task lint`, like the split between
  `webapp` and `japanese`).
- A new field of `webapp.Params` is set in `cmd/internal/server` or listed in its
  test, because a missing store switches its feature off without an error.
- Packages under `core/` import only the standard library, `go-fsrs` and other
  `core/` packages (checked by `go test ./core`).
- **Never hand-edit generated files**: `internal/repository/sqlite/sqlitedb/`
  (run `task sqlc`) and `internal/app/webapp/frontend/` (edit `frontend/` sources
  and run `task frontend`). If `npm` or `sqlc` is unavailable, stop and report.
- Schema changes: write a new standalone `.sql` file, add a `//go:embed` var,
  and append it to the ordered `migrations` slice in
  `internal/repository/sqlite/store.go`; keep `schema_current.sql` in sync.
  Existing migrations are immutable — never edit, reorder, or delete an entry.
  A new one adds its line to `testdata/migrations.sha256`; the tests name it.
- Docs are part of the change: update `docs/` when behaviour it describes
  changes. A new or changed flag goes in `docs/configuration.md` (checked by
  `go test ./cmd/...`), and examples in `docs/courses.md` must import
  (checked by `go test ./internal/service/courseimport`).
- The user pages of `docs/` have a Traditional Chinese version in `docs/zh-TW/`,
  and the website publishes both. When you change an English section, change the
  Chinese one too, in Taiwan wording, then run `task docs-translated -- <page>`
  ([how](docs/translation.md#documentation)). CI fails while a section is behind.
- Embedding is enumerated in `internal/app/webapp/embed.go` (`all:frontend`).
  Audio clips are served from disk (`NIHONGO_AUDIO_DIR`), never embedded.
- Adding a drill starts with a question engine in `internal/service/practice`
  (one file per drill: `quiz.go` kana, `word_quiz.go`, `verb_quiz.go`,
  `particle_quiz.go`, `cloze_quiz.go`) wired through `practice.BuildQuizzes`,
  then its web side in `internal/app/japanese`.

## Go style

- Write modern, idiomatic Go: lean on the standard library and the module's
  existing dependencies; no speculative abstractions or compatibility layers.
- Formatting is enforced by golangci-lint's formatters (`gofumpt` with extras,
  `goimports` with `local-prefixes: github.com/omegaatt36/nihon-go-fsrs`, `gci`
  section order standard → default → local). Run `task fmt`.
- Dependencies are deliberate: a small `go.mod` and a locked SvelteKit build
  toolchain. Do not add Go modules or extra npm packages without authorization.
- Commits follow conventional commits (`feat(webapp): …`, `refactor(sqlite): …`).

## Comments

- DRY applies to comments: if the code already says it, the comment is noise.
  Keep only what code cannot express — the *why*, a non-obvious constraint, or
  a pointer to an invariant that spans files.
- **Never write spec/task bookkeeping comments** such as `T9 (spec R5)` or
  `(spec R2 — …)` in any source file.
