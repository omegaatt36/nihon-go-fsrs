# Contributing

Thanks for helping with nihon-go-fsrs. This page covers what a pull request
needs. [AGENTS.md](AGENTS.md) has the rules that no check enforces, and they apply
to people as much as to coding agents. [docs/architecture.md](docs/architecture.md)
explains how the code is laid out.

For a bug or a feature idea, open an issue with one of the issue forms first.
Report security problems privately as [SECURITY.md](SECURITY.md) describes.

## Setup

- Go 1.27 (see `go.mod`), Node.js 26 with npm as used in CI, and
  [go-task](https://taskfile.dev/).
- `task frontend` installs the frontend toolchain and builds it.
- `task run-web` starts a dev server on <http://localhost:7003/ui/> and prints a
  sign-in code in the terminal. No Telegram bot is needed.
- `task pack-open` builds an open-data pack into `./tmp/open-pack`; run the dev
  server on it with `task run-web -- --data-dir=./tmp/open-pack`.
- `task frontend-acceptance` walks through the app in headless Chrome.
- `task screenshots` walks a fresh install's first session in English, with
  built-in data only, and saves phone-sized screenshots to `tmp/screenshots`;
  `task screenshots -- zh-TW` does it in Traditional Chinese.

## Before you open a pull request

Run all of these and make sure each one passes:

```sh
task fmt              # format Go code and tidy go.mod
task                  # go vet + the full Go test suite
task lint             # golangci-lint
task comments         # only directives, budgeted why-comments and public API docs
task frontend         # svelte-check, frontend tests and the static build
task frontend-verify  # the committed build output matches the sources
```

CI runs these too, but not `task integration`: the race detector,
known vulnerabilities, the browser and website checks and the container image. Run
it when a change touches one of those. It needs Chrome and Docker; without them,
start the **Integration** workflow on your branch from the Actions page, which
also keeps the screenshots.

- The built frontend in `internal/app/webapp/frontend/` and the sqlc code in
  `internal/repository/sqlite/sqlitedb/` are generated. Edit `frontend/` or the
  SQL files and regenerate with `task frontend` or `task sqlc`, and commit the
  whole output.
- Database changes go in a new migration file. Never edit an existing one.
- When the JSON of a page changes, change its type in
  `frontend/src/lib/models.ts` too. `task api-types` compares the two.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/),
  for example `feat(webapp): …` or `fix(practice): …`. Write commits, pull
  requests and code comments in English.
- Please open an issue before adding a Go module or an npm package. The
  dependency list is kept small on purpose.
- When a change alters something the [documentation](docs/README.md)
  describes, update the page in the same pull request. Tests check that
  `docs/configuration.md` lists every flag and that the examples in
  `docs/courses.md` import. Pages with a version in `docs/zh-TW/` need that one
  updated too; `task site` lists what is behind.

## Tests

Go tests use the standard `testing` package, table-driven with `t.Run`, and
synthetic fixtures from `internal/testutil` or the package itself. Frontend
tests are plain Node tests under `frontend/tests/`.

## Content and copyright

Only original or openly licensed content belongs in this repository. Do not
commit textbook text, exercises, question banks, commercial decks or audio
whose licence does not allow redistribution, including in tests or fixtures.
Personal study material belongs in a runtime data pack (`--data-dir`) and an
audio folder (`--audio-dir`) outside the repository.

Open data used by a pack, such as JMdict, KANJIDIC2 or Tatoeba, must be
credited in the pack's `ATTRIBUTION.md`. The app shows that file on its
About page.

## Translations

Interface strings live in `frontend/src/lib/locales/en.json` and `zh-TW.json`.
Add every new key to both files and keep the keys sorted. The i18n test checks
both. [docs/translation.md](docs/translation.md) covers the Chinese documentation
and adding a language.
