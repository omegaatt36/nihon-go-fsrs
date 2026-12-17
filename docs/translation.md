# Translation

The interface is available in English (`en`, the source language) and
Traditional Chinese (`zh-TW`).

## Where strings live

| Strings | File | Translated on |
|---|---|---|
| Web interface | `frontend/src/lib/locales/en.json`, `zh-TW.json` | [Hosted Weblate](https://hosted.weblate.org/projects/nihon-go-fsrs/), component "Web UI" |
| Telegram bot messages | `internal/app/bot/text.go` | Pull requests only |
| Server error messages | Go handlers in `internal/app/webapp` | Pull requests only |
| Built-in word meanings (`Simple` in Chinese, `SimpleEN` in English) | `internal/domain/starter_words.go` | Pull requests only |

The web catalogs are flat JSON objects. Placeholders are written `{name}`.
`npm --prefix frontend run test` checks that every catalog has the same keys,
sorted alphabetically, with no empty values and the same placeholders.

The language is picked from the learner's choice in the app, then Telegram's
`language_code`, then the browser's languages, and falls back to English.

## Translating on Weblate

The Weblate component reads `frontend/src/lib/locales/*.json` with `en.json`
as the monolingual base file, and sends changes back as GitHub pull requests.
Its `python-brace-format` check matches the `{name}` placeholders.

Because the built frontend is committed, a pull request that changes a
catalog also needs the build output regenerated with `task frontend`; CI's
frontend check fails until it is. A maintainer can do that on the Weblate pull
request before merging.

## Adding an interface string

Add the key to both `en.json` and `zh-TW.json`, keep the keys sorted, and run
`task frontend`. If you cannot write the Chinese text, open the pull request
with your best attempt and say so; it can be corrected on Weblate.

## Adding a language

A new language needs a code change as well as a catalog: the locale list in
`frontend/src/lib/i18n.ts` names the supported languages. Please open an issue
first so the bot messages and the Weblate component can be set up for it too.
