# AGENTS.md

`nihon-go-fsrs` is a Japanese study app: a Go server with an embedded SvelteKit
frontend, FSRS scheduling and one SQLite file. The repository is public.

This file holds what the code, the checks and the docs do not tell you by
themselves. Read the page that fits the work before you start:

- [docs/architecture.md](docs/architecture.md): every package, the scheduler,
  storage and the behaviour to keep. Dependencies point inward, which `task lint`
  and `go test ./core` check.
- [CONTRIBUTING.md](CONTRIBUTING.md): setup, running the app, and how tests are
  written.
- [frontend/DESIGN.md](frontend/DESIGN.md), before changing a screen.
- [docs/upstream.md](docs/upstream.md#bring-a-drill), before adding a drill.

## Never

- **Never commit copyrighted material**: no textbook text, exercises, question
  banks, commercial decks or audio, in tests and fixtures either. Write your own
  examples. A test catches textbook course files, and nothing catches the rest.
- **Never add a Go module or an npm package without authorization.** Keep both
  TypeScript versions in `frontend/package.json`: `svelte-check` runs on 7, and
  Svelte's tools still need the API of 6.
- **Never edit generated files by hand.** For `core/webapp/frontend/`, edit
  `frontend/` and run `task frontend`. For `core/sqlite/sqlitedb/`, edit
  `queries.sql` and run `task sqlc`. CI checks the generated output. If
  `npm` or `sqlc` is missing, stop and report.
- **Never edit, reorder or remove an existing migration.** Append the next
  four-digit numbered SQL file in `core/sqlite/migrations/`, append its
  SHA-256 to `testdata/migrations.sha256`, and update `schema_current.sql`. Run `task sqlc` after schema changes.

## Before work is done

While iterating, run only the package you are changing with `go test`. At the end,
run every command the change touches; for Go that is at least the first three:

| Command | What it does |
|---|---|
| `task fmt` | Formats the Go code and tidies `go.mod` |
| `task` | `go vet` and all Go tests |
| `task lint` | golangci-lint. If it disagrees with CI, install the version pinned in `.github/workflows/test.yml` |
| `task frontend-verify` | Checks, tests and rebuilds the frontend, then compares the output with the git index, so stage the rebuilt files first |
| `task api-types` | Compares the server's JSON with `frontend/src/lib/models.ts`, which is written by hand |
| `task comments` | Checks that source code holds only directives, budgeted why-comments and public API docs |
| `task example` | Builds and tests `examples/spanish`, the sample app that `docs/own-app.md` quotes |
| `task site` | Builds the website from `docs/` and lists Chinese sections that are behind |
| `task integration` | What CI leaves out: race detector, known vulnerabilities, browser checks and the container image. Needs Chrome and Docker; without them, run the parts that work and say which did not |

## Docs

- Docs are part of the change. When behaviour that a page in `docs/` describes
  changes, update the page in the same pull request.
- Pages with a version in `docs/zh-TW/` need that one changed too, in the wording of
  Taiwan. Then run `task docs-translated -- <page>`
  ([how](docs/translation.md#documentation)).

## Style

- Write modern, idiomatic Go on the standard library and the modules already here.
  No speculative abstractions and no compatibility layers.
- Avoid comments. `task comments` (`internal/comments_test.go` and `scripts/check-comments.mjs`) rejects non-directive comments. Only write a `// why: …` (`/* why: … */` in CSS, `# why: …` in shell, max 3 lines, never in tests) for a non-obvious external, runtime, concurrency, or security trap, within the global budget. Exported names in `core/` and `jpcourse/` may also have a Go doc comment of at most 5 lines, outside the budget: write what the signature cannot say, such as what an implementation must keep to.
- Commits, pull requests and code comments are in English. Commits follow
  Conventional Commits, such as `feat(webapp): …`.
