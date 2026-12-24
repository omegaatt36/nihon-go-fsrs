# Translation

The interface is available in English (`en`, the source language) and
Traditional Chinese (`zh-TW`).

## Where strings live

| Strings | File | Translated on |
|---|---|---|
| Web interface | `frontend/src/lib/locales/en.json`, `zh-TW.json` | [Hosted Weblate](https://hosted.weblate.org/projects/nihon-go-fsrs/), component "Web UI" |
| Telegram bot messages | `internal/app/bot/text.go` | Pull requests only |
| User documentation | `docs/*.md`, `docs/zh-TW/*.md` | Pull requests only |
| Website | `site/locales/en.json`, `zh-TW.json` | Pull requests only |
| Server error messages | Go handlers in `internal/app/webapp` | Pull requests only |
| Built-in word meanings (`Simple` in Chinese, `SimpleEN` in English) | `internal/domain/starter_words.go`, `passage_words.go` | Pull requests only |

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

## Documentation

The pages the [website](website.md) shows are English in `docs/` and Traditional
Chinese under the same file names in `docs/zh-TW/`. After changing an English
page:

1. Update the same sections of the Chinese page. A page and its translation have
   the same headings in the same order, because the website gives both the
   English anchors.
2. Run `task docs-translated -- features`, with the names of the pages you
   changed. It records in `docs/zh-TW/sources.json` which English text each
   Chinese section now matches. Run it too when an English edit needs no change
   in the Chinese, such as a typo.

`task site` and CI list every English section that changed since then. Until it is
settled, the Chinese page on the website says that the English one is newer.
If you cannot write the Chinese text, open the pull request with your best attempt
and say so.

How to write the Chinese:

- Use the wording of Taiwan, not of mainland China: 伺服器, 資料庫, 設定, 預設 and
  程式, not 服務器, 數據庫, 設置, 默認 and 程序.
  [OpenCC](https://github.com/longbridge/opencc) is a useful check: convert the
  page to simplified with `tw2s` and back with `s2twp`, and look at every
  difference. Do not paste its output, since it also changes correct words, such
  as 文件 into 檔案.
- Call things what the interface calls them in `zh-TW.json`, such as 錯誤本, 跟讀,
  情境對話 and 資料包.
- Keep each paragraph and list item on one line. A line break inside a Chinese
  sentence shows as a space, and the website build refuses it.
- Keep punctuation outside bold text, as in `**新文法**。`. GitHub shows the
  asterisks otherwise, and the build refuses that too.
- Leave flags, commands, file names and Japanese examples as they are.

## Adding a language

A new language needs a code change as well as a catalog: the locale list in
`frontend/src/lib/i18n.ts` names the supported languages. Please open an issue
first so the bot messages and the Weblate component can be set up for it too.
