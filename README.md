# nihon-go-fsrs

A self-contained Japanese drill app powered by FSRS-6. It runs as a Telegram
Mini App or a standalone local web app, serves spaced-repetition drills over a
single SQLite database, and ships as a static Go binary with an embedded
SvelteKit frontend. Audio clips and third-party datasets live outside the
binary so you can run immediately out of the box or plug in your own data pack.

## Quick start

Run the current source checkout with one local account. Install the build
tools listed in [CONTRIBUTING.md](CONTRIBUTING.md), then run the following
from the repository root.

```sh
task build
mkdir -p tmp
BOT_TOKEN= TZ=Asia/Tokyo ./build/bot \
  --local-user-id=1 --ui-listen=127.0.0.1:7003 --db-path=./tmp/nihon-go.db
```

Open <http://localhost:7003/ui/> and tap **Start learning**. Progress is kept
in `./tmp/nihon-go.db`. The app starts with the built-in kana, ~200
beginner words, ~100 N5 kanji and the graded readings; see
[External Data Packs](#out-of-the-box-vs-external-data-packs) to add more.

- `LOCAL_USER_ID` signs **anyone who can reach the port** into that account,
  so keep the port bound to `127.0.0.1` or put your own sign-in in front.
- Use `localhost` rather than a LAN address: the session cookie is marked
  `Secure`, which browsers accept only over HTTPS or on localhost.
- `TZ` is the fallback day boundary for learners whose browser has not reported
  a timezone yet; each learner's own zone is picked up at sign-in.

### Sign-in options

| Setting | Who can sign in |
|---|---|
| `LOCAL_USER_ID=<id>` | Everyone who reaches the server, as that one account (a personal server) |
| `BOT_TOKEN` + `WEB_APP_URL` | Telegram users, through the Mini App or a `/otp` code from the bot; `ALLOWED_TELEGRAM_IDS` limits who |
| empty `ALLOWED_TELEGRAM_IDS` | Anyone, as a temporary guest (guest progress is purged and cannot be moved to an account) |
| `cmd/web --dev-mode` | The dev user, with a login code printed in the terminal |

When `ALLOWED_TELEGRAM_IDS` is set, audio clips under `/ui/static/audio/` are
served only to a signed-in session as well, so the files in `NIHONGO_AUDIO_DIR`
are not open to anyone who guesses a path. With the list empty they stay
public, as before.

Without `BOT_TOKEN` the app runs in web-only mode. Set `BOT_LOCALE=zh-TW`
to make Traditional Chinese the bot's default for learners who never picked a
language (default `en`). The bot refreshes its Telegram command menu every
time it starts.

## Drills

| Drill | Question → answer | Data source |
|---|---|---|
| Kana (五十音) | romaji ↔ kana, audio → kana, or romaji → kana written by hand | built-in kana tables (optional `kana-audio.json` + clips in `NIHONGO_AUDIO_DIR`) |
| Vocabulary | kanji → reading · reading → meaning · meaning → kanji · listening | built-in `StarterWords` (~200 N5–N4 words) merged with optional `words.json` |
| Verb conjugation | dictionary form → ます / て / た / ない / 可能 / 意向 / ば / 受身 / 使役 | rule-derived over loaded N5–N1 verbs |
| Adjective conjugation | い/な adjective → negative / past / past negative / て / adverbial / conditional | rule-derived over loaded `[イ形]` / `[ナ形]` / `[i-adj]` / `[na-adj]` tags |
| Particle cloze | example sentence with one particle blanked | active when `particles.json` is provided in `--data-dir` |
| Sentence cloze | example sentence with its headword blanked | active when `cloze.json` is provided in `--data-dir` |
| Textbook sentences | an imported textbook sentence's translation → Japanese sentence; a saved role-play correction offers the learner's own line as a wrong option | learner-imported course JSON or `NIHONGO_COURSES_DIR`, and corrections saved in role-play |
| Grammar | a sentence with a grammar point blanked → form that fills it, with a short explanation after the answer | built-in `StarterGrammar` (34 N5 points with original en / zh-TW explanations) filled with Tatoeba sentences from `grammar-examples.json`; plus `grammar/*.json` rules that match an imported course's book title |
| Word order | translated sentence + shuffled chunks → tap chunks back into order | imported course examples cut into 3–7 chunks by `domain.OrderChunks` |
| Numbers and counters | written number → reading (`3本 → さんぼん`, `4時 → よじ`, `300 → さんびゃく`) | built-in rules in `internal/domain/counter.go` |
| Kanji | kanji → reading · meaning and readings → pick the kanji · write the kanji by hand (self-graded) | built-in `StarterKanji` (~100 N5 kanji) merged with optional `kanji.json` |

Kana, vocabulary, and sentence cloze accept typed answers as well as multiple
choice. Interface text supports **English (`en`)** and **Traditional Chinese
(`zh-TW`)** with automatic Telegram/browser detection and an in-app switcher.

The kanji result card shows on and kun readings, stroke count, the meaning and
up to three loaded words spelled with the kanji. Handwritten kanji reuse the kana
writing pad: write from the readings and meaning, then compare with the glyph.

Handwriting kana plays the prompt's audio (or browser speech synthesis if no
audio file is configured), provides a stroke guide box for finger or mouse
practice, and overlays the standard glyph for self-grading.

## Out-of-the-box vs. External Data Packs

Without any external files, `nihon-go-fsrs` boots cleanly with:
- Built-in kana tables (`Hiragana`, `Katakana`, `Dakuon`, `Handakuon`, `Yoon`, `Gaikoku`)
- Built-in `StarterWords` (~200 beginner words tagged for verb & adjective drills)
- Built-in number & counter drills
- Built-in `StarterKanji` (~100 N5 kanji written for this project) for the kanji drill
- A JLPT-style mock test (kanji reading and writing in kanji from the built-in words; the context and grammar parts appear when `cloze.json` / `particles.json` are present)
- Built-in N5 分級短文 (12 original graded passages) + Global Voices 日本語 RSS (CC BY 3.0)
- User-imported textbook courses (`我的課本`) and sentence / word-order drills

When `particles.json`, `cloze.json`, `grammar-examples.json`, or matching
`grammar/*.json` rules are absent, those optional drills are omitted cleanly from the home cards, queues,
and settings without affecting other drills.

### Data Pack Layout (`--data-dir` / `NIHONGO_DATA_DIR`)

Point `--data-dir` (or `NIHONGO_DATA_DIR`) at any directory containing any subset
of these optional UTF-8 JSON files:

| File | Schema | Purpose |
|---|---|---|
| `words.json` | `[]domain.Word` (`Kanji`, `Kana`, `Romaji`, `Simple`, `English`, `ExampleJP`, `ExampleEN`, `Audio`, `Level`, `Alts`, `Pitch`) | Extended vocabulary merged with `StarterWords` (pack wins on duplicate `Kanji\tKana` key) |
| `kanji.json` | `[]domain.Kanji` (`Char`, `On`, `Kun`, `Meaning`, `MeaningEN`, `Strokes`, `Level`) | Kanji drill pool, placed before `StarterKanji` (a pack entry lacking a gloss or level keeps the built-in one). Kun readings use KANJIDIC2 notation: `た.べる` shows as `た（べる）` |
| `particles.json` | `[]domain.ParticleSentence` (`Key`, `Level`, `Prefix`, `Answer`, `Suffix`, `Translation`) | Particle fill-in-the-blank drill items |
| `cloze.json` | `[]domain.ClozeSentence` (`Key`, `Level`, `Prefix`, `Answer`, `Suffix`, `KanjiBlank`, `Translation`) | Sentence headword cloze drill items |
| `kana-audio.json` | `map[string]string` (`{"あ": "abc123.mp3", ...}`) | Maps each hiragana key to its `.mp3` filename under `NIHONGO_AUDIO_DIR/kana/` |
| `grammar-examples.json` | `[]domain.GrammarExampleSet` (`key` of a `StarterGrammar` point, `examples[]` with `ja`, `en`, `zh`, `source`, `license`, `id`, `author`, `en_id`, `en_author`, `zh_id`, `zh_author`) | Example sentences for the built-in N5 grammar points; each sentence keeps its source, licence and Tatoeba IDs so it can be credited or removed. Written by `task pack-open` |
| `grammar/*.json` | `domain.GrammarBookFile` (`book`, `points[]` with `key`, `lesson`, `title`, `pattern`, `note`, `blanks[]` regex strings, `options[]`, `alike[][]`) | Regex-based blanking rules matched to imported courses by `book` title |
| `reading-sources.json` | `[]reading.Source` (`ID`, `Name`, `URL`, `FeedURL`, `License`, `Notice`, `AutoRuby`) | Appends extra `https://` RSS reading sources after built-in `n5` and `globalvoices` (`n5` and `globalvoices` cannot be overridden) |

Point `--audio-dir` (or `NIHONGO_AUDIO_DIR`) at an external audio directory.
The server loads `audio-manifest.json` (plus optional `ATTRIBUTION.audio.md`)
when present, resolving deterministic clips (`kana/`, `words/`, `examples/`,
`reading/`, `counters/`, `grammar/`) with `?v=<rev>` cache-busting, while
preserving compatibility with `words.json` `Audio` references and
`kana-audio.json`. When no clip is found or `--audio-dir` is unset, audio
requests return 404 and the frontend falls back to browser speech synthesis
where applicable.

## Data Pipeline

No copyrighted `.apkg` decks, textbook extracts, or generated audio binaries are
committed to this repository. Build an external data pack into `./tmp/`
(gitignored) using either open-licensed datasets or your own Anki decks:

### Option 1: Open-Data Pack (`JMdict` + `KANJIDIC2` + `Tatoeba` + Open JLPT CSVs)

Generate a complete N5–N1 vocabulary, verb, adjective, particle, and sentence
cloze pack from openly licensed sources (`CC BY-SA 4.0` / `CC BY 2.0 FR` /
`CC-BY`, attributed in the generated `ATTRIBUTION.md` separately from the MIT
application source):

```sh
# 1. Download JMdict, KANJIDIC2, open-anki-jlpt-decks CSVs, and Tatoeba archives,
#    then build words.json, kanji.json, particles.json, cloze.json,
#    grammar-examples.json, and ATTRIBUTION.md
task pack-open
# Optional Traditional Chinese preference (OpenCC s2twp + Tatoeba cmn when linked):
# task pack-open -- --lang=zh-TW

# 2. Run the web app with the generated open pack
task run-web -- --data-dir=./tmp/open-pack
```

`cmd/pack-jmdict` supports `--lang=en` (default, emitting English POS tags such
as `[v5・vt]`, `[v1・vi]`, `[i-adj]`, `[na-adj]`) and `--lang=zh-TW`, caching
upstream archives under `--cache-dir` (default `./tmp/jmdict-cache`).
`kanji.json` keeps the KANJIDIC2 characters that carry a JLPT level, with their
Japanese readings, English meanings and stroke counts (`--no-kanji` skips it).
KANJIDIC2 still uses the pre-2010 four-level JLPT lists, so old level 2 maps to
N2 and no kanji is tagged N3. The EDRDG licence asks apps to credit KANJIDIC2;
the generated `ATTRIBUTION.md` does so for the pack.

The `Open data pack` GitHub Actions workflow builds this pack (`en` and
`zh-TW`) from the live upstream sources every Monday, and can be run by hand.
It checks each pack with `TestOpenDataPackSmoke`, which loads the pack the way
the web app does and confirms it serves words, kanji, particle and cloze
questions; the test skips unless `NIHONGO_SMOKE_DATA_DIR` is set. The pack is
never committed or published as a release. To check a pack you built yourself
(the path must be absolute, because `go test` runs in the package directory):

```sh
NIHONGO_SMOKE_DATA_DIR="$PWD/tmp/open-pack" go test ./internal/app/webapp -run '^TestOpenDataPackSmoke$' -count=1 -v
```

`NIHONGO_SMOKE_MIN_WORDS`, `_KANJI`, `_PARTICLES`, `_CLOZE` and `_GRAMMAR`
lower the minimum counts, which fit a full `task pack-open` build, for a
smaller pack.

### Option 2: Personal Anki Decks & Local VOICEVOX Audio

```sh
# 1. Import one or more personal Anki .apkg decks into words.json + 32k mono mp3 clips
task pack-anki -- --data-dir=./tmp/data-pack --audio-dir=./tmp/audio /path/to/decks/*.apkg

# 2. Derive particle and sentence cloze questions from words.json using Kagome IPA
task gen-particles -- --data-dir=./tmp/data-pack
task gen-cloze -- --data-dir=./tmp/data-pack

# 3. Synthesize 127 五十音 clips locally via VOICEVOX ENGINE + ffmpeg
task voicevox
# Wait until http://127.0.0.1:50021/version responds 200
task gen-kana-audio -- --data-dir=./tmp/data-pack --audio-dir=./tmp/audio
task voicevox-down

# 4. Run the web app with your local pack and audio
task run-web -- --data-dir=./tmp/data-pack --audio-dir=./tmp/audio
```

`cmd/pack-anki` de-duplicates entries, converts glosses to Traditional Chinese
via `opencc` (`s2twp`), and content-addresses audio files so redundant clips are
stored once. Rerunning `gen-kana-audio` overwrites `kana-audio.json` and writes
updated `kana/*.mp3` files using katakana spelling prompts to avoid particle
misreadings. Remember to comply with VOICEVOX attribution rules (see
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)) if you redistribute clips
generated with `gen-kana-audio`.

### Option 3: Manifest-Backed Audio Pack (`gen-open-audio` + VOICEVOX Nemo)

Build a deterministic, manifest-backed audio pack (`--audio-dir/audio-manifest.json`,
`SHA256SUMS`, `ATTRIBUTION.audio.md`, and deterministic `.mp3` subdirectories)
covering kana, vocabulary, examples, N5 graded reading, counters, open grammar,
and optional course vocabulary/examples:

```sh
# 1. Plan items deterministically (supports --data-dir, --courses-dir/--course-file,
#    --books, --lessons, --levels/--scope, --kinds, --overrides, and --dry-run)
task audio-plan -- --data-dir=./tmp/open-pack --scope=n5

# 2. Synthesize & FFmpeg QC-normalize (-16.0 LUFS, <= -1.0 dBTP, 24kHz mono 48k MP3)
#    using a running VOICEVOX Nemo engine and an external incremental --cache-dir
task audio-render-nemo -- --audio-dir=./tmp/open-audio --cache-dir=./tmp/audio-cache

# 3. Verify manifest, SHA256SUMS, MP3 format, loudness/peak QC, and coverage offline
task audio-verify -- --audio-dir=./tmp/open-audio --data-dir=./tmp/open-pack

# 4. Run the web app with the generated data and audio packs
task run-web -- --data-dir=./tmp/open-pack --audio-dir=./tmp/open-audio
```

`cmd/gen-open-audio` separates planning (`plan`), synthesis/QC (`render`), and
offline validation (`verify`):

- **`plan`**: deduplicates course lessons by `(book, lesson)`, shares catalog
  clips when course words match the same spoken kana, applies per-item
  pronunciation overrides (`kana_input`, `accent`, mora `adjustments`, and
  separate `:demo` pitch-contrast clips), and writes deterministic
  `audio-plan.jsonl`.
- **`render`**: keeps `build-cache.json` and `failed-items.json` in an external
  `--cache-dir` (rejecting paths inside `--audio-dir`), skips unchanged items,
  runs short-clip-safe padded EBU R128 normalization, checkpoints progress, and
  supports `--merge-manifest`, `--prune`, `--force-ids`, and `--retry-failed`.
- **`verify`**: checks `audio-manifest.json`, byte sizes, SHA-256 digests,
  `rev == sha256[:8]`, `SHA256SUMS`, FFprobe/FFmpeg QC bounds, and optional
  corpus coverage.

Remember that `gen-open-audio` is an open-source build tool, whereas VOICEVOX Nemo terms are not an open-source license (they require mandatory attribution and strictly prohibit ML/AI training). Packs rendered with Nemo or `--courses-dir` are marked non-redistributable in `audio-manifest.json` and `ATTRIBUTION.audio.md` for private local use only.

## Localization & Hosted Weblate

UI strings live in flat, Weblate-ready JSON catalogs under
`frontend/src/lib/locales/`:

- [`en.json`](frontend/src/lib/locales/en.json) — English (base / source language)
- [`zh-TW.json`](frontend/src/lib/locales/zh-TW.json) — Traditional Chinese (正體中文)

Locale selection resolves `prefs.locale` → Telegram `language_code` →
browser `navigator.languages`, defaulting to `en` outside Chinese locales and
persisting across sessions in SQLite `learner_preferences`.

To add a language via PR or connect [Hosted Weblate](https://hosted.weblate.org)
(free for public FLOSS repositories):

- **File format**: JSON (`JSON`, monolingual base file `frontend/src/lib/locales/en.json`)
- **File mask**: `frontend/src/lib/locales/*.json`
- **Check flags**: `python-brace-format` (matches `{param}` placeholders)
- **Verification**: `npm --prefix frontend run test` enforces sorted keys, 100% key parity, non-empty values, and matching `{placeholder}` variables across all catalogs.

## Telegram Mini App

The app follows Telegram theme changes and uses native Back where supported.
Minimizing ends Live and releases the microphone. Start a new conversation
to resume. A local shadowing take stops and remains available for replay on
the current sentence. An unfinished pronunciation check is discarded.

## Daily learning plan

Home suggests five drill answers, three distinct N5 shadowing sentences on
recording-capable devices, and one spoken exchange when Live is available.
The next action respects selected review kinds and the active study track.
Starting drills from the plan limits the round to the remaining answers
(or fewer available reviews). Regular drills keep your saved session length.
The reading round favors due sentences, then unseen ones. A speaking goal
counts when both sides have a saved turn in a mission started that local day.
These are participation goals, independent of mastery and the new-card cap.

When a textbook is the home focus, the plan follows its current lesson
instead: the lesson's new words, grammar, example sentences and word order
(each counted by today's answers on that lesson's items), a role-play scene
kept to the lesson when Gemini is configured, and then due reviews. A drill
the lesson has too few items for is left out.

Home keeps one main button: the plan's next step. While the plan shows, the
review is one of its steps rather than a second button, and a textbook's
current-lesson button moves into the plan. Drills you have not answered yet,
other than kana and vocabulary, wait under a "more drills" toggle until you
start them.

## Reading

Select a sentence in any article to practice **Shadowing**. Listen at normal
or slow speed using browser Japanese speech synthesis, record up to 30 seconds,
and replay your take. Recording requires HTTPS or localhost and a browser with
MediaRecorder support. The app never uploads recordings. Changing sentences
or leaving the article discards the take. No AI key is needed.
Continuous practice starts at the selected sentence and wraps once. Rate each
take to play the next example, then repeat hesitant or missed sentences.
With a progress database, N5 rounds schedule each sentence separately with
FSRS (Again, Hard or Good). Reopen Reading on any signed-in device to review
due sentences. Only ratings and sentence identifiers leave the device.
Other sources use round-only ratings. Changed article revisions start fresh.

日文閱讀 opens on **N5 分級短文** (twelve original beginner passages built into
the binary in [graded.go](internal/service/reading/graded.go)) and **Global
Voices 日本語** (RSS under CC BY 3.0, with furigana generated by Kagome IPA).
Additional `https://` RSS sources can be appended via `reading-sources.json` in
your Data Pack. Each feed caches in memory for 30 minutes (5-minute retry
backoff on failure), retains original publication dates and attribution links,
and lets learners inspect sentence words against the loaded catalog
(`GET /ui/api/reading/words`).

With `--gemini-api-key`, allowlisted or admin accounts can ask sentence
questions, get pronunciation feedback (`POST /ui/api/pronounce`), ask why a
missed drill answer was wrong (`POST /ui/api/explain`) and get a memory aid
with example sentences for a weak word (`POST /ui/api/mnemonic`; a word they
marked weak or missed at least twice, saved so reopening it costs nothing),
practice short N5 role-play scenes with a character the model plays
(`/ui/role-play`; seven built-in everyday scenes, up to 12 learner lines each,
with corrections the learner can add to the sentence drill, suggested
replies and furigana; with an imported textbook
the partner keeps to the reached lesson's words and the words the learner
already knows),
all answered by
`--gemini-text-model` (default `gemini-4-hydrogen`; the old
`--gemini-reading-model` / `GEMINI_READING_MODEL` names still work), and
practice browser voice chat (`--gemini-live-model`, default `gemini-4-live`).
Everything stays completely off when `--gemini-api-key` is empty.

In Live, select a **Speaking mission** before starting voice chat. Say こんにちは
to begin one of seven N5 scenes. The recommended scene ranks weak, due, missed and
recently practiced words locally. Each scene has a grammar pattern and up
to five catalog targets. Known words are excluded. With no matching history,
the suggestion rotates daily. Free coaching still uses the daily digest. Hide the transcript for listening practice. Stop the
chat to review eligible answers through the same confirmation flow.

When a voice chat ends, the text model reads its transcript once and lists the
vocabulary from that session's study digest that the learner answered
(`POST /ui/api/live-review`). Only items the learner confirms are written to
the review schedule (`POST /ui/api/live-review/apply`), and only within 6 hours
of the chat, once per chat:

- An item counts only if the coach asked it and the learner's quoted answer
  appears in their own transcript lines; a right Japanese answer must also
  contain the word or its stem.
- A right answer is written as correct; a wrong answer, or one the coach had
  to give away, as a miss. A right answer after a hint, or anything the
  transcript can't confirm, is listed but never written. Items never asked are
  not listed at all.
- Writes go through the normal scheduler, so a right answer on a card that is
  not due yet is only logged as practice.

Each learner has a daily quota per AI feature, counted in SQLite per local day
of their daily-plan time zone, so a restart does not reset it. A failed model
call does not use up the quota, and `0` turns a feature off and hides it:

| Flag / env | Default | Counts |
|---|---|---|
| `--gemini-daily-reading` / `GEMINI_DAILY_READING` | 30 | reading questions |
| `--gemini-daily-pronounce` / `GEMINI_DAILY_PRONOUNCE` | 60 | pronunciation scorings |
| `--gemini-daily-live` / `GEMINI_DAILY_LIVE` | 6 | voice chat sessions (up to 15 minutes each; the admin is exempt) |
| `--gemini-daily-explain` / `GEMINI_DAILY_EXPLAIN` | 50 | wrong-answer explanations |
| `--gemini-daily-mnemonic` / `GEMINI_DAILY_MNEMONIC` | 20 | weak-word memory aids |
| `--gemini-daily-role-play` / `GEMINI_DAILY_ROLE_PLAY` | 120 | role-play partner replies |

The hourly per-process limits still apply on top of these.

## Textbook Courses

我的課本 lets a signed-in learner import their own textbook lesson files via the
UI or at startup via `--courses-dir` / `NIHONGO_COURSES_DIR` and
`--courses-user-id` / `NIHONGO_COURSES_USER_ID`.

A whole-book or single-lesson JSON looks like:

```json
{
  "book": "Sample Japanese 1",
  "lesson": 1,
  "title": "Lesson 1",
  "words": [
    { "ja": "私", "kana": "わたし", "zh": "我", "pos": "代名詞" },
    { "ja": "学生", "kana": "がくせい", "zh": "學生", "pos": "名詞" }
  ],
  "examples": [
    { "ja": "私は学生です。", "zh": "我是學生。" }
  ]
}
```

A spreadsheet export works too: a `.csv` or `.tsv` file with a header row and
one word or example sentence per row. `book`, `lesson` and `ja` are required;
`title`, `type` (`word`, the default, or `example`), `kana`, `zh` and `pos` are
optional, in any order. Like a single-lesson JSON, a table replaces only the
lessons it names. A self-written sample is in
`internal/service/courseimport/testdata/sample-course.csv`.

```csv
book,lesson,title,type,ja,kana,zh,pos
Sample Japanese 1,1,Lesson 1,word,私,わたし,我,代名詞
Sample Japanese 1,1,,example,私は学生です。,,我是學生。,
```

- Course words match against the loaded catalog (handling okurigana variants,
  masu stems via `pos`, alternative notations, and gloss overlap disambiguation)
  and share FSRS progress with vocabulary drills.
- A word the catalog lacks is still drilled, as the textbook's own word, from
  its `ja`, `kana` and `zh`. It needs a kana reading (`kana`, or `ja` written in
  kana); a word with neither is listed in its lesson but not asked.
- Each lesson shows what you can already do with it: the example sentences
  learned in the sentence drill and the words you know. The home card counts
  the current lesson's sentences and says when every word and sentence of it
  is in hand.
- Course files are yours and often copyrighted: keep them out of this
  repository. `go test ./...` fails if a file that parses as a course is
  committed outside a `testdata/` directory.
- Course examples feed **課本句子** (translation → Japanese) and **排語序**
  (3–7-chunk arrangement). If `grammar/*.json` provides rules whose `book` title
  matches the imported book (spaces ignored), **課本文法** is also enabled for
  that course.

## Scheduling & Architecture

- **FSRS-6** via `go-fsrs`: 90% target retention, `1m` / `10m` learning steps,
  `10m` relearning step, interval fuzzing enabled, and separate cards per
  `(item_kind, direction, item_key)`.
- Selection mixes due (`0.60`), new (`0.25`), and seen (`0.15`), honoring a
  shared daily new-item limit across drills and re-queuing misses after three
  intervening questions.
- Clean inward dependency layers:
  ```
  cmd/{web,bot} → internal/app/{webapp,bot} → internal/service/{practice,reading,datapack,courseimport}
                                    ↘ internal/domain ← internal/repository/sqlite
  ```
- SQLite progress persistence via `modernc.org/sqlite` + `sqlc` (`sqlitedb/`),
  with immutable embedded migrations in `internal/repository/sqlite/store.go`.

## Commands & Local Development

```sh
task                    # vet + full Go test suite
task fmt                # golangci-lint fmt + go mod tidy
task lint               # golangci-lint run
task build              # build frontend + static web and bot binaries into build/
task frontend           # npm ci + svelte-check + JS tests + static build
task frontend-verify    # verify committed embedded frontend matches build output
task frontend-acceptance # headless Chrome checks against a dev server (CI runs these too)
task run-web            # dev server on :7003 (auto-creates ./tmp/nihon-go.db)
task run-web-clean      # reset ./tmp/nihon-go.db and run-web
task reading-check      # verify configured reading feeds (pass `-- --data-dir=...`)
task audio-plan         # build deterministic audio-plan.jsonl for gen-open-audio
task audio-render-nemo  # synthesize and QC-normalize clips via VOICEVOX Nemo
task audio-verify       # verify audio-manifest.json, SHA256SUMS, and MP3 QC
task db-dump            # inspect FSRS state distribution in ./tmp/nihon-go.db
task sqlc               # regenerate internal/repository/sqlite/sqlitedb
```

Run locally without Telegram or Docker:

```sh
task run-web
# open http://localhost:7003/ui/
```

Dev mode prints a one-time OTP login code in the terminal (`otp` issues another).
For production Telegram Mini App deployments, run `cmd/bot` behind HTTPS with
`--bot-token`, `--web-app-url`, and `--allowed-telegram-ids`.

For learners whose device has not reported a time zone, the daily plan uses
`TZ` or the named zone linked from `/etc/localtime`. The fallback is UTC if
the host zone has no recognized name.

The in-app **About and data sources** page (linked from the home page) lists
the loaded data pack files, the pack's `ATTRIBUTION.md` and the bundled
credits, so keep `ATTRIBUTION.md` next to any pack you serve.

See [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. Bugs and
feature ideas go through the issue forms, and security problems are reported
privately as [SECURITY.md](SECURITY.md) describes.

## License

MIT — see [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
