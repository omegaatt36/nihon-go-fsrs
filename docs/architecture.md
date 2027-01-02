# Architecture

nihon-go-fsrs is one Go module that builds two server binaries and a few
offline tools. The SvelteKit frontend is built to static files, committed, and
embedded in the binaries. Progress lives in one SQLite file.

## Layers

Dependencies point inward only: `service` and `domain` never import `app` or
`repository`, and the concrete store is wired in at `main`. The packages under
`core/` are public and know nothing of Japanese or of this app: they import only
the standard library, `go-fsrs` and each other, which `core/doc_test.go` checks.
They are the first parts of the shared core that the
[upstream plan](upstream.md) extracts.

```text
cmd/web, cmd/bot ── bootstrap (flags, signals, time zone)
      │
      ▼
core/hosting     ── the settings of a server, and the wiring of everything below
core/coordinator ── starts and stops the servers together
      │
      ▼
core/webapp           ── HTTP JSON API under /ui/api, embedded frontend under /ui/, /mcp and /oauth for AI assistants
internal/app/japanese ── the web side of the drills and pages only Japanese has
core/webpart          ── what the two share: a drill, a page, and what the web app lends them
core/observability    ── operational metrics on a listener of their own
core/mcp              ── stateless Model Context Protocol server the webapp mounts at /mcp
internal/app/bot      ── Telegram bot: /start, /otp, delivering reminders
      │
      ▼
core/practice                 ── the scheduler over a full store, the daily plan and the study log
internal/service/jpquiz       ── Japanese question engines and scheduling rules
internal/service/datapack     ── loads a Data Pack into a domain.Catalog
core/courseimport             ── imports a folder of course files at start-up
internal/service/reading      ── graded passages and RSS feeds with furigana
core/otp                      ── one-time sign-in codes
core/webpush                  ── encrypted browser notifications
core/publicnet                ── HTTP to addresses others chose, public ones only
core/oidc                     ── sign-in with Google or another OpenID Connect provider
core/progress                 ── where a learner stands: today, course lesson, weak items
core/reminder                 ── the daily reminder: who is due, when, and over which channel
core/push                     ── browser notifications to the devices that asked for them
core/remindertext             ── what the daily reminder says
core/access                   ── who may use the server and what for, requests to join, the admin's decisions
core/accesstoken              ── tokens AI assistants read progress with
core/oauth                    ── OAuth sign-in that hands AI apps those tokens
core/ai                       ── calls to Gemini, within the busy check, hourly limits and daily quotas
core/live                     ── transcripts and reviews of voice conversations
core/ratelimit                ── fixed-window request counter
      │
      ▼
internal/domain ── drill rules, catalogs and what the app says of Japanese
           ├──► core/language ── what an app teaches: reading aid, voice, course rules, AI instructions
           ├──► core/roleplay ── scenes to act out with an AI partner
           ├──► core/learning ── FSRS card transitions and recall probability
           ├──► core/learner  ── corrections, lesson checks, milestones and other records, with their store interfaces
           └──► core/course   ── course files, lessons, series and the course store interface
      ▲
      │ implements
core/sqlite ── modernc.org/sqlite store, sqlc queries, migrations
```

## Packages

| Path | Responsibility |
|---|---|
| `cmd/web` | Web app alone, with `--dev-mode` for local work |
| `cmd/bot` | Web app plus the Telegram bot; the container image runs this |
| `cmd/english-web` | The [English prototype](english-prototype.md), a second study app on the same core; the image holds it too |
| `cmd/internal/server` | What `cmd/web` and `cmd/bot` add to `core/hosting`: the data pack, recordings, courses and the Japanese parts |
| `cmd/internal/sharedflags` | The dev flags of `cmd/web` and the English prototype |
| `cmd/pack-jmdict`, `cmd/gen-particles`, `cmd/gen-cloze` | Build an open-data pack |
| `cmd/pack-anki`, `cmd/gen-kana-audio` | Build a personal pack and audio |
| `cmd/gen-open-audio` | Plan, synthesize and verify an audio pack with `audio-manifest.json` |
| `cmd/gen-site-trial` | Write the website's trial round from the on'yomi drill |
| `cmd/gen-english-dictionary` | Write the English app's dictionary from the Chinese Open Wordnet, WordNet and the CMU Pronouncing Dictionary |
| `cmd/check-reading` | Check reading feeds without storing articles |
| `bootstrap` | Shared `urfave/cli` entry point: signal handling and the fallback time zone |
| `core/coordinator` | Cancels sibling servers on failure and returns startup and shutdown errors |
| `core/webapp` | Handlers, sign-in and sessions, guest mode, rate limits, the prompts and answers of the AI features, audio serving, the embedded frontend (`frontend/` is generated), and the OAuth endpoints, consent page, client metadata fetching and `private_key_jwt` checks for AI apps. Knows no Japanese; only its tests run it with the Japanese parts |
| `internal/app/japanese` | Asks and grades the drills only Japanese has: kana, words, conjugation, particles, cloze, counters, kanji and on'yomi. Brings the grammar that the shared drill asks. Serves the pages only it has: the mock test, the grammar list, the on'yomi rules, the word list, a word's own page with its memory aid, graded reading with shadowing, the learner's own texts (`core/passage`) and stories by the AI, and the JLPT exam plan. Scores pronunciation. `cmd/internal/server` hands it to the web app |
| `core/webpart` | `Drill` and `Page`, what the web app needs from each, and `Host`, what they may ask of the web app. Neither side imports the other |
| `core/passage` | Reading in any language: what an article and a word in it are, the texts a learner saved, and the tutor who answers about a sentence. A language gives it how to cut a text into sentences and how to look up words. `OwnPage` is the whole reading page of a language that has only the learner's own texts, and `StudyWords` lets the learner study the words found there |
| `core/mcp` | A Model Context Protocol server over stateless Streamable HTTP (revision 2026-07-28, plus the `initialize` handshake of earlier revisions). Knows nothing of Japanese or of this app: the webapp gives it the tools and a token check. Standard library only |
| `internal/app/bot` | Bot commands, sign-in codes and delivering reminders over Telegram |
| `core/observability` | Operational metrics on a listener of their own |
| `core/hosting` | Runs any study app as a server. `Config` has the address, the database, who may sign in, reminders, AI assistants and AI features, and describes each as a `Setting`, a flag with its environment variables. `Open` wires them to one store, and `Run` serves the web app with metrics and reminders. `bootstrap` turns the settings into the flags of the commands here |
| `core/access` | The one answer to who may sign in and use AI or audio: the configured allowlist plus the accounts the admin approved, limited or suspended. Every request asks it, so a decision works at once, and an unreadable database gives no rights |
| `core/reminder` | The daily reminder loop and the admin trigger. Whoever delivers a reminder implements `Sender`, and the app words it with a `Writer` |
| `core/remindertext` | A `Writer` for any study app: the reminder in the learner's interface language, without the drills they left out of review |
| `core/practice` | `study.Scheduler` over a full `Store`: the daily plan, marks and progress reads. Also the study log for AI tutors and Live mission ranking, from the words and scenes the app gives in `DigestOptions` |
| `internal/service/jpquiz` | One question engine per Japanese drill (`quiz.go`, `word_quiz.go`, `verb_quiz.go`, ...) built by `BuildQuizzes`, their pickers, the mock test and the Japanese scheduling rules (`Policy`). The lint rules keep it out of `practice` and the web app, and a test keeps it out of the English app |
| `internal/service/datapack` | Reads pack files and the audio manifest, merges them with the built-in data, audits audio |
| `core/courseimport` | Imports a folder of course files, such as `NIHONGO_COURSES_DIR`. The app gives it the course checks, the match against its word list and the key of any other word. `cmd/internal/server` does this for the Japanese app, and a test in `jpcourse` keeps course files out of the repository |
| `internal/service/reading` | Built-in graded passages, feed fetching and caching, furigana |
| `core/accesstoken` | Issues, checks and revokes the tokens AI assistants use; only hashes are stored |
| `core/oauth` | OAuth 2.1 for public clients: authorization codes with S256 PKCE, one-hour access tokens and rotating refresh tokens. The app says which scopes exist. Trusting a client's metadata document is the webapp's job |
| `core/ai` | The Gemini client. `Service.Ask` puts every text request through the same busy check, hourly limits and daily quota, and `ReserveLive` guards Live conversations. It returns a `LimitError` and the webapp words the message. It knows nothing of prompts or HTTP handlers. An app adds a feature by giving it a daily limit |
| `core/live` | What is kept of a Live conversation, and the checks of a model's review against the transcript. The app says how to compare spoken text in its language and which words count as an answer |
| `core/ratelimit` | Counts requests per key in fixed windows, in memory, for the AI limits and the webapp's |
| `internal/domain` | Kana, words, kanji, conjugation and counter rules, grammar, matching course words to them, Japanese as a study language with its AI instructions, and how Japanese speech in a Live review is compared |
| `core/drill` | The drills that work for any course: its sentences, their word order, its lesson words and those words left out of the sentences. Also choice drills written as data: which item to ask, the question and its options. Also the scheduling rules that suit any course (`CoursePolicy`) |
| `core/language` | `Language`, what an app teaches: tags, reading aid, speech voice, course rules, and the AI instructions for each learner language |
| `core/roleplay` | The built-in everyday role-play scenes, what a scene of an app needs, the scenes made from a lesson's dialogue or from weak words, and the limits on a conversation |
| `core/progress` | Read-only progress reports: today's work, the course series and lesson in focus, word counts and most-missed items. The home page and anything else that reports progress read it, so they agree |
| `core/learner` | Records about a learner besides cards, with a store interface for each: corrections and suggestions, mistakes, lesson checks, milestones, own texts, memory aids, preferences and reminder times |
| `core/learning` | FSRS card transitions, resets, recall probability and retention bands |
| `core/course` | Reads and checks course files (JSON, CSV, TSV), textbook grammar rule files (`GrammarBookFile`, `GrammarCatalog`), and models lessons, book series, the lesson reached and what a learner can do with a lesson. `OwnWords` keeps the words a learner saved, in a course of their own that `Textbooks` hides. Knows no language: the app passes the language's checks, word matching and progress keys. Standard library only |
| `jpcourse` | Japanese-specific course validation rules (verb/adjective form names, pure-kana check), vocabulary matching and word-order chunking (`OrderChunks`, `InspectOrderChunks`) with the word list the app cuts by (`OrderVocabulary`), usable by external course tools without importing `internal/` |
| `examples/spanish` | The app of [Make your own app](own-app.md), a Go module of its own that uses only `core/`. `task example` runs its tests |
| `tools/course-editor` | Experimental standalone Go module (Wails v3.2 + FluidUI) for authoring and live-validating course and grammar files |
| `core/sqlite` | The store, for every study app. An app keeps a table of its own through `DB`, and `ClearOnReset` ties it to the reset of a drill. `sqlitedb/` is generated by sqlc from `queries.sql` and `schema_current.sql`, the same schema that initializes new databases; `migrations/0001_initial.sql` is the first migration, not the current schema. |
| `internal/testutil` | Original fixtures and test helpers |
| `frontend/` | SvelteKit source; `task frontend` builds it into `core/webapp/frontend/`. Design rules are in [frontend/DESIGN.md](../frontend/DESIGN.md). |

## Scheduling

- FSRS via `go-fsrs` with its default weights, a 90% retention target,
  1 and 10 minute learning steps, a 10 minute relearning step, and interval
  fuzz on.
- A card is one `(item_kind, direction, item_key)` per learner. The kinds are
  kana, vocab, verb, adjective, particle, cloze, sentence, grammar, order,
  counter, kanji and onyomi, plus shadow for shadowing sentences. An on'yomi card
  is a rule, and each question asks it with another kanji. A course word that
  matches the vocabulary uses the vocabulary item's key, so both share progress.
- The next question is drawn from the due bucket 60% of the time, new 25% and
  already-seen 15%. An empty bucket falls through to the others, and new items
  are capped per day across drills. Once the cap is reached the learner can add
  five more for that day (`daily_plan_extras`). A lesson step of the daily plan
  (`plan=1` on the quiz link) names its buckets instead: new, then due, and never
  already-seen. Its sentences and grammar start from `BucketExtra`, a few a day
  outside the cap (`Policy.ExtraDailyStarts`), so the words do not crowd them
  out. An item already met in another direction starts in a new direction for free, except in a direction that rolls out
  gradually (listening to a word, a course's word or a textbook sentence), where only ten such
  items start each learner-local day, counted from the answer history.
- The items of a passed lesson that have no card are no cards in the store.
  `Handler.untestedItems` works them out from `lesson_checks` and the course each
  time, and the due queue asks them after the cards that are due. How many of the
  day's ten (`learner.UntestedPerDay`) are used comes from the answer history. A right
  first answer there is recorded with `AnswerAttempt.Untaught`, which grades it easy
  and skips the learning steps.
- A textbook sentence starts in listening once its translation card is in
  review, and only that card decides whether the sentence counts as learned. A
  course's word and an item of a drill the app brought start in listening the
  same way, once learned from their prompt.
- Answers go through `practice.Scheduler.RecordAnswer`, which is also how the
  Live review writes to the schedule. Saved role-play and Live corrections
  are stored on their own and drilled by the sentence drill.

## Behaviour to keep

What learners see is in [Features](features.md) and
[How practice is counted](rules.md). These rules are behind it:

- When the review queue cannot be loaded, the API answers HTTP 503. The app shows
  an empty queue only after a successful lookup, never after an error.
- Every number of due reviews, on Home, in the statistics, in reminders and for AI
  assistants, comes from `Handler.dueCounts`, which counts what the queue can ask,
  today's share of what passed checks left out included. A
  card of a word marked as known or of a deleted course stays stored and is not
  counted.
- The app gives up on a reply after 35 seconds, and on a question or an answer after
  15, so a dead connection never leaves it stuck. The learner can send the answer
  again.
- An answer carries an attempt ID, so one sent again after a lost response is
  recorded once.
- A round lives in the browser until the end of the day. Answers are on the server
  as they are given, so only the round's score, misses and retries depend on it.
- Shadowing sends the rating and the sentence's identifier, never the recording. An
  article whose text has changed since it was opened refuses the rating, and the
  app asks the learner to reload it.
- Reader feeds are cached in memory for 30 minutes, and Kagome adds the furigana.
- Browser speech that has not started after five seconds counts as unavailable. A
  recording that fails to load offers browser speech instead.
- The Live review lists every target word it finds, but writes one only when the
  coach asked it, the learner's own transcript line holds the answer, and the
  learner confirms it. A right answer on a card that is not due is logged as
  practice only. A suggested correction quotes one of the learner's lines and
  changes more than punctuation.
- Pronunciation feedback never shows the model the target sentence.

## Storage

- `sqlite.Open` checks the schema version and application ID before enabling WAL.
  Since version 42, the application ID is `0x4E474653` (NGFS). Earlier files
  are identified by their progress columns. Under `BEGIN IMMEDIATE`, the server
  checks the version again, snapshots existing data through a separate reader
  with `VACUUM INTO`, then commits all pending steps and the version together.
- Migrations are embedded in order from `core/sqlite/migrations/`.
  Append the next four-digit version and record its SHA-256 in
  `testdata/migrations.sha256`. The number is the resulting `PRAGMA user_version`.
  `schema_current.sql` is kept in sync. Never edit or reorder a released one.
- Queries are written in `queries.sql` and generated with `task sqlc`.

## Frontend

The frontend is a static SvelteKit app served from the binary under `/ui/`.
Its build output is committed so the Go build needs no Node.js; CI rebuilds it
and fails if the committed output differs. Interface strings are in
`frontend/src/lib/locales/` ([Translation](translation.md)). When Telegram opens
it, it loads the Mini App SDK first; in a browser it signs in with a code, a
local account or as a guest, and contacts no other host to start.

A web app manifest and a service worker (`frontend/src/service-worker/`) make it
installable. The service worker stores only the build output and the entry page,
and serves that page only when the server does not answer. It is not registered
inside Telegram.

## Toward a reusable core

The long-term plan is to move the language-independent scaffold into its own
upstream project that other language apps can build on, with nihon-go-fsrs as
the Japanese downstream. The [upstream plan](upstream.md) describes the
order of work and the English course used to test the design.

`core/learning` depends only on the standard library and `go-fsrs`. It accepts
card state, a rating and a timestamp. `core/study` holds `Progress`, which
keeps the learner, drill, item key and direction, and maps drill answers and
shadow ratings to FSRS ratings. It also holds `ItemKind`, the answer history,
the daily plan, the storage interfaces and `study.Scheduler`, which picks the
next item and records answers. A study language changes the scheduler only
through `study.Policy`: which kinds take the known, weak and next marks, how
much a weak mark weighs, which kinds introduce new items in pool order, which
directions start a few a day, which kinds the daily plan starts beside the
cap, which kinds rate themselves and when a card the learner keeps missing
rests. `practice.Scheduler` wraps it with this app's store and progress reads
and the policy an app passes in. `drill.CoursePolicy` holds the rules for any
course: listening to sentences and lesson words rolls out ten a day, a card
missed on many days rests, and the learner rates shadowed sentences, which
never rest. The English app uses it as it is.
`jpquiz.Policy` adds the Japanese ones: marks on vocabulary, kana and on'yomi
in table order, listening to words, one new grammar point a day beside the
cap, and kana never rests. Each app names its own drill
kinds: `domain` declares the Japanese ones in `domain.JapaneseDrills`, and
`domain.ItemKinds` adds the lesson word drill, which asks a course's own words
in any study language. Totals of due cards count every kind except shadowing,
so they include drills an app brings. The interface has its own pages and
names for the Japanese kinds, so `webapp` reserves them and refuses an app's
own drill under one of these names.

Course examples, dialogue lines, corrections, card suggestions and drill
sentences use `Target` for the text being learned and `Meaning` for its
translation. A sentence keeps its target text as the progress key. Course
files and stored Live reviews keep the `ja` and `zh` JSON fields. Web views,
MCP tools and SQLite map their existing field names to the domain types.

| Likely upstream (language-independent) | Stays downstream (Japanese) |
|---|---|
| FSRS cards, `ItemKind`, answer history, streaks, forecasts (`core/study`) | Kana tables, romaji, okurigana, furigana and ruby |
| `study.Scheduler` and its due, new, extra and seen buckets (`core/study`) | Verb, adjective and counter rules |
| Daily plan, can-do progress and the lesson path | Built-in words, kanji and N5 grammar content |
| Course files (JSON, CSV, TSV), lessons, series and lesson progress (`core/course`), course storage and own-word drilling | Matching course words to Japanese readings, masu stems and okurigana |
| Corrections as cards, word marks and memory-aid storage | Word-order chunking, which splits at Japanese particles |
| AI quotas, usage counting, the Gemini client (`core/ai`) and the choice of instructions by learner language | The words of each Live mission and the text of every instruction |
| Sign-in, sessions, guests, allowlist, the Telegram bot and reminders | Pronunciation scoring against kana readings |
| Access tokens, OAuth sign-in, the MCP server and the read-only progress tools | Tool wording that names Japanese drills |
| SQLite store, migrations, Data Pack loading as a mechanism, the audio manifest with its versioned clip URLs and the generic plan, render and verify steps | Pack builders (JMdict, KANJIDIC2, Tatoeba, Anki, VOICEVOX), the pack file formats, and audio item keys built from kana and readings |
| Web shell, design tokens and the i18n catalogs | Drill screens and graded reading |

The drill pickers share `drill.PoolPicker`. A pool item only needs
an `ItemKey()` method. Each drill supplies its kind and direction. The
scheduler selects a key and the picker returns its first index in the
original pool, or -1 if no item is eligible.

The web handlers reach every drill through a registry
(`core/webapp/drill.go`) of `webpart.Drill`. Each supplies its Mandarin
and English titles, availability check, question and answer handlers, the due
items a learner can be asked, a focused question for the review queue in the
item's progress direction, the review page's retry link, the round summary's
"again" link, whether this server can serve it and how much of it the learner
has learned. It also supplies how its items are named on the review page,
mistakes notebook and round summaries, which progress directions may ask for
a typed answer, which page is about an item, such as a word's, and which
direction a lesson check, or the first review after it, asks an item in.

A drill that asks the words of a course also says which progress key it asks an
entry under (`webpart.Drill.CourseKey`). The first one a server offers is where
its pages count a lesson's words: the home page, the textbook map, the course
page, the lesson path and its check, round summaries, weekly figures,
milestones, role-play and progress reports. The Japanese app offers its
vocabulary drill, which keys an entry with `domain.CourseEntryKey` and asks the
word list too. The English app offers the shared lesson word drill, which uses
`course.WordKey`, the word as the course writes it. The bootstrap response
marks the drill, so the browser opens a lesson's words in it.

The web package builds only the drills that work for any language's courses,
sentences, word order, lesson words and lesson fill-ins. The rest belong to the study language and arrive through `webapp.Params.LanguageParts`. For Japanese that is
`japanese.Parts`, whose drills own their question engines and item keys and
reach the web app through `webpart.Host`: rendering a view, recording an answer,
reading the learner's settings and textbooks, and asking the AI. The word list
is their own, from `japanese.Options`. The English app passes none and links
none of that code.

The parts also carry pages. A `webpart.Page` has a name, and the web app serves
the browser app at `/ui/<name>` and the page's data to signed-in learners at
`/ui/api/<name>`; without the page both answer 404. It also lists the other
requests it makes, such as saving a word's mark. Japanese brings the mock test,
the grammar list, the word list, a word's own page, the reading pages and the
JLPT exam plan. The home page links to each only where it exists. The English app brings one page, `passage.OwnPage`, to read the learner's own texts.

The rest of the parts is what shared pages need from the language: the word
list's levels in order, each with its name, its words and whether the home page
always shows it, which several of them count progress in (JLPT for Japanese); the
dictionary behind furigana; the day's shadowing sentences and the passages
readable now, for the home page; pronunciation scoring, which the web app
offers only when the language brings it; the names of the drills' settings and
the kana table for the browser; the word list, mission topics and kana cards
of the study log; how a spoken answer is checked in Live and in role-play, and
the ruby over a reply; which slip a wrong answer shows; what a course page needs (the match against
the word list, grammar notes and recordings); and the counts and credits for the
about page; and the scenes of role-play and Live missions, if not the built-in
ones. A drill with something to practise in each lesson says so in
`webpart.Drill.Lesson`, and the web app puts it on the lesson path and in the
lesson check, as the shared grammar, word-order and fill-in drills do. The grammar is
what `webpart.Textbook.Grammar` lists, from grammar files with `webpart.CatalogGrammar`. Where a sentence is cut
depends on the language: `webpart.Textbook.Cut` says, or `course.WordCutter` cuts at the spaces.
`webpart.Textbook.Forms` lists the ways a sentence may write a word, so that the fill-in drill finds *sent* for *send*. The English app
brings credits and scenes at work, and its binary carries no Japanese dictionary.

A language that names no words of its own for the study log gets those of the
learner's courses, read from the store for each request. Live then asks about the
lesson words and sentences practised today. A spoken answer counts for the
lesson word drill when the learner said the word itself. Its missions aim
for course words where the language gives a scene a topic in `Digest.Topics`.

`webpart.Mnemonics` asks for the memory aid of a word the learner finds hard and
keeps it. The Japanese word pages use it with what the word list says, and the
page of a lesson word, `/ui/word`, with what the course says. An app gets that
page by passing `webapp.Params.Mnemonics`.

A scene an app brings has its title and goal in every learner language in
`roleplay.Scenario.Texts`, which the bootstrap response carries to the web app.
Startup rejects one without them. The built-in scenes have theirs in
`frontend/src/lib/locales`.

`drill.PickShadow` chooses the day's shadowing sentences for every language: due
ones first, then new ones, all from one passage. A language that brings no
`Shadowing` of its own gets the page `/ui/shadow`, over the example sentences of
the lessons reached. It has no clips unless `webpart.Textbook.LineAudio` gives
them, so the browser's voice reads them. Progress there belongs to the sentence
itself, and a sentence that leaves the lessons no longer counts as due. The
Japanese reader keeps its own keys, made of the passage, its revision and the
sentence's place.

The browser saves each drill's answer mode under its kind, and the labels it
receives name every drill the server built. `webapp.Params.Drills` names the
ones a server offers, in the order the home page, statistics, drill reset,
assistant tools and review queue list them; the Japanese servers pass
`domain.JapaneseDrills`. A kind the server does not offer gets its
first drill, kana for Japanese, and a lesson's path leaves out the steps of
drills it does not offer. Shadowing has no drill, since the reader or the
shadowing page presents it.

`webapp.Params.ChoiceDrills` adds drills the app brings itself, listed after
the built-in ones. Each is a `drill.ChoiceDrill`: data only, with the texts
and the questions, so the app writes no handler and no view. The data also says
whether the drill plays its learned answers and whether they can be typed. One
pair of views, `choice_quiz` and `choice_result`, serves them all. The bootstrap response
lists every drill the server offers and carries the texts of these, as the web
app has none for them. The browser also names the offered drills from that list
when the learner leaves some out of today's review.
[Upstream](upstream.md#bring-a-drill) shows how to write one.

`course.Parse` checks a course file's book, series, volume, lessons, words,
examples and dialogue the same way for every language, then runs the
language's `course.LessonRules` on each lesson. The Japanese ones,
`jpcourse.LessonRules`, check the verb and adjective form names.
`course.Build` turns the file into a course and asks the app which item of its
word list each word is. `domain.VocabIndex` uses the same `jpcourse.VocabIndex` as the desktop editor to match spellings, readings, conjugated forms and glosses.
A word the list lacks drills as its own word. Its progress key comes from how
the language writes and reads it, so the methods that count words take a
`course.EntryKey`, which comes from the drill that asks them.

`language.Language` describes what a deployment teaches: the target
language and its English name, the learner languages, the reading aid
(furigana or IPA), the speech voice, a line to open a voice chat with, and the
words of the sample course on the courses page. Each app passes one in `webapp.Params.Language`, and the web app
does not start without it. The Japanese app passes `domain.Japanese`. The bootstrap response carries it
to the web app, which uses the voice for browser speech and for transcribing
Live speech. A message in `frontend/src/lib/locales` that names the language
writes `{language}`, and `app.t` fills it in from the target. `webapp.Params.AppName`
is the name on the pages, in the browser tab and in the web app manifest.

`Language.Tutor` holds the AI features' instructions for each learner
language: wrong-answer explanations, memory aids, the reading tutor, the Live
coach and its missions, Live review and written role-play. Startup rejects a
study language that lacks any of them for a learner language it offers. The
web package picks them by the request's locale and falls back to the first
learner language. The Japanese instructions are in
`domain/tutor_japanese.go`. The assistant tools at `/mcp` name the language
by `Language.Name`. Pronunciation scoring still transcribes in hiragana,
so it stays Japanese.

The shared views are the home page and daily plan, statistics, the mistakes
notebook (`Review.svelte`), round summaries, courses and lesson dialogues,
assistant access and settings. They mark text in the language being learned
with `app.targetLang` rather than `ja`, and so do the reading pages, which leave out
furigana and subtitle files for other languages. Drill views, ruby and pitch marks
stay Japanese.

`Language.CourseRules` holds the language's course checks, so course
import uses `jpcourse.LessonRules` only for Japanese. The web package's
`TestEnglishCourseRunsOnTheSharedCore` runs an original English course for
Mandarin speakers through course import, the sentence drill, corrections and
the review queue on the same scheduler and store.

Places where the two are still tangled, and which a split would need to loosen:

- `domain.Word` and item keys are built from `Kanji` and `Kana`.
- `domain.Catalog` holds every content type in one struct.
- The course page lists a lesson's grammar points and counts its word-order
  sentences.
- The browser app holds every drill's views, Japanese ones included.

When changing these areas, prefer moves that keep the language-independent
code free of Japanese-specific types.
