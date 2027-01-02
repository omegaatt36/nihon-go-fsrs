# Upstream extraction plan

The goal is to let a second study app reuse the server and supply its own
drills and content. The first test case is an English course for Mandarin
speakers. The Japanese app remains the reference implementation.

## Existing boundary

[Architecture](architecture.md#toward-a-reusable-core) describes the current
packages and the parts that depend on Japanese.

`core/learning` already owns the FSRS memory model. It depends only on
the standard library and `go-fsrs`. A card takes a rating and a time to
calculate its next state. The package also calculates recall probability
and retention bands.

`study.Progress` keeps the learner, item key, drill kind and direction, and
converts drill answers and shadowing ratings to FSRS ratings.
`study.Scheduler` selects the next item, applies daily limits and records
answers. Each study language gives it a `study.Policy`; the Japanese one
lives in `internal/service/jpquiz`.

The shared core grows under `core/` in this repository, as GPUI grew inside the
Zed repository. Its packages are public and may import only the standard
library, `go-fsrs` and each other, and `core/sqlite` also its driver,
`modernc.org/sqlite`; `core/doc_test.go` enforces this. A package moves there
once nothing in it depends on Japanese or on this app. So far these are
`core/learning` (FSRS cards), `core/study` (progress, answer history, the daily
plan, the scheduler and the progress store interface), `core/drill` (choice,
sentence and lesson word drills, and scheduling rules for courses),
`core/practice` (the scheduler with everything the pages need, and the study
log for AI tutors), `core/progress` (where a learner stands), `core/learner`
(corrections, lesson checks, milestones, reminder times and other records),
`core/course` (course files, lessons, series, lesson progress and the course
store interface), `core/courseimport` (a folder of course files read at
start-up), `core/language` (what an app teaches, and what the AI features are
told about it), `core/roleplay` (scenes to act out with an AI partner),
`core/sqlite` (one SQLite store for all of these), `core/mcp` (the MCP server),
`core/accesstoken` and `core/oauth` (how AI assistants connect to it),
`core/webapp` (the web app, with its built interface), `core/webpart` (what a
language and the web app need from each other), `core/observability` (metrics),
`core/access` (who may use the server, and requests to join), `core/ai` (Gemini
requests and their limits), `core/live` (transcripts and reviews of voice
conversations), `core/otp` (sign-in codes), `core/oidc` (sign-in with an OpenID
Connect provider), `core/reminder` (the daily reminder), `core/remindertext`
(what it says), `core/push` and
`core/webpush` (browser notifications), `core/publicnet` (requests to public
addresses only), `core/ratelimit` (request limits) and `core/coordinator`
(server lifecycle).

## Storage contracts

A second app opens the store in `core/sqlite`, which has every contract below,
or writes its own. With the nine methods of `study.SchedulerStore`, the
scheduler can choose items and record answers. `core/second_app_test.go` is
such an app. The rest is optional: the scheduler uses a contract when the store
implements it, and an app adds one when it needs what it gives.

| Contract | Needed for |
|---|---|
| `CardStore`, `QueueReader`, `NewItemStore` | Always, as `SchedulerStore`: cards, the review queue and the daily limit on new items |
| `AnswerRecorder` | Answers that can be sent again safely after a lost response |
| `AnswerHistory` | Answer counts by day, and directions that start a few items a day |
| `MarkReader` | A policy with known, weak and next marks |
| `RestStore` | A policy with a `RestRule`: cards missed on many days take a break |
| `MarkStore`, `DailyPlanStore` | Pages where learners change marks and their daily plan |
| `ProgressReports` | Pages with summaries, streaks, forecasts and item details |

`practice.Store` puts these together for the pages of a study app and adds what
they need besides, such as resetting a drill and purging guests.

For answers without request IDs, the scheduler can use the basic
`CardStore` methods of an alternate repository. These methods do not guarantee history.
An early correct answer counts as activity and leaves the schedule unchanged.

For requests with IDs, the scheduler requires `study.AnswerRecorder`.
Without it, a configured store returns an `errors.ErrUnsupported` error before
any write. The SQLite store implements this contract. It commits the answer
history, any card change and the receipt together. If the transaction fails,
the client can retry. The same learner can repeat an identical request safely.
Reusing the ID with different answer data returns `study.ErrAnswerConflict`.
The web app reports HTTP 409 for that conflict. A missing ID disables receipts.

SQLite checks the previous card inside the write transaction, even for extra practice.
If another answer changed the card, SQLite rolls back and returns `study.ErrStaleProgress`.
The scheduler reads the card again and recalculates the answer.
It makes up to five attempts and keeps the answer time at or after the last scheduled review.

The English flow in step 7 runs on the same storage contract. Its tests send an
answer again after a lost response and check that it is recorded once, and let a
saved correction fall due and come back through the review queue.

## Order of work

Keep each change small enough to review separately. Preserve stored progress,
course files and public API fields throughout the work.

1. **Translated text.** Use `Target` and `Meaning` for sentences, corrections,
   suggestions and dialogue lines. Map the existing `ja` and `zh` fields at
   the file and storage boundaries. Keep each sentence's original progress key.
2. **Drill selection.** Share the conversion from a drill's item pool to keys.
   Keep the original pool order and return the first matching index.
3. **Drill registry and content.** Let each drill supply its kind, directions,
   question generator, answer check and labels. Start with sentence and cloze
   drills. Keep Japanese word splitting in the word-order drill. Let the kana
   drill specify its teaching order. Give each drill access to its own content
   so the scheduler only needs item keys.
4. **Course import.** Separate validation of the series, volumes, lessons,
   examples and dialogues from validation of readings and conjugation forms.
   Keep the Japanese JSON, CSV and TSV formats compatible. The format and the
   course model are in `core/course`; the Japanese checks, word matching and
   progress keys stay in `internal/domain`.
5. **Language settings.** Supply the target language, supported learner
   languages, reading format, speech voice and prompt language at startup.
   A course for English learners could use IPA where Japanese uses furigana.
   The prompt language is the set of AI instructions the study language
   supplies for each learner language.
6. **Web interface.** Share the home page, daily plan, statistics, mistakes
   notebook, courses, assistant access and account settings. Keep drill views
   and reading aids specific to each language.
7. **Second-language test.** Use original English examples in tests. Import
   a lesson, answer a question, save a correction and review it when due.
   Check that the same scheduling and storage code works for both languages.
8. **Separate module.** Move the shared packages to their own repository
   only after the second-language test works without changes to those packages.

The [English prototype](english-prototype.md) (`cmd/english-web`) runs the
second language as an app, not only a test. It offers three built-in drills
through `webapp.Params.Drills` and one of its own through
`webapp.Params.ChoiceDrills`. Its list of what is missing is the work left
before step 8.

## Bring a drill

An app adds a multiple-choice drill as data, without a handler or a view:

```go
var capitals = drill.ChoiceDrill{
	Kind:    "capital",
	Title:   "首都",
	TitleEN: "Capitals",
	Hint:    "選出這個國家的首都。",
	HintEN:  "Choose the country's capital.",
	Badge:   "都",
	Items: []drill.ChoiceItem{
		{Key: "fr", Prompt: "法國", Answer: "Paris", Reading: "ˈpær.ɪs", Wrong: []string{"Lyon", "Nice", "Lille"}},
	},
}
```

Pass it in `webapp.Params.ChoiceDrills`. The server asks the questions, grades
and schedules the answers, and the drill joins the home page, today's review,
the mistakes notebook, the statistics and the progress reset. A question met
for the first time shows its answer before it is asked, and the answer is read
aloud in the study language's voice.

- `Kind` and each item's `Key` name the learners' progress. Keep them the same
  once anyone has answered.
- Each item needs three wrong options or more. A question shows three of them.
- `ListenHint` and `ListenHintEN` turn on listening. Once an item is learned,
  about one question in three plays its answer and asks which prompt it belongs
  to, among the prompts of three other items. Leave both empty when the answers
  sound too much alike.
- `Typed` lets the learner choose to type the answer. Capital letters, extra
  spaces and curly apostrophes do not count as mistakes.
- The server does not start when a drill is incomplete or its kind is already
  taken, and says which part is missing.

The learner turns listening off or typing on in the drill's settings. Such a
drill has the same questions for every learner. One that needs more than this,
such as questions built from a word list, is written against
`core/webpart`: build a `webpart.Drill` over the `webpart.Host` it is
given and return it from the function in `webapp.Params.LanguageParts`.
`internal/app/japanese` does this for the Japanese drills. A drill that asks the
words of a learner's courses sets `CourseKey`, and the course pages then count
those words in it instead of in the shared lesson word drill. The drill's view
still has to be added to the browser app in `frontend/`.

## Before publishing core

Step 8 waits until a second app runs without changes to the shared packages.
These checks pass today:

- `core/doc_test.go` keeps `core/` free of this app: its packages import only
  the standard library, `go-fsrs` and each other, plus the SQLite driver in
  `core/sqlite`. Only the tests of `core/webapp` also use the Japanese app, to
  run the pages with a full set of drills.
- `core/second_app_test.go` builds a small app that is neither Japanese nor
  this app, using only the public core packages. It keeps its own cards
  behind `CardStore` and `QueueReader` and runs new cards, a miss that comes
  back soon, a longer gap after a right answer and a due-order queue. It also
  lets `study.Scheduler` pick its questions, with new cards held to its daily
  plan and a missed card back in the review queue, asks a choice drill it
  brings, reports the day and the most-missed items, and imports a course file
  with its own progress keys.
- The English prototype runs on the same scheduler, storage and web
  interface, including a retry after a lost response and a correction that
  falls due (step 7). It offers no Japanese reading.

Nothing a second app needs is left in `internal/`. [Make your own app](own-app.md)
shows how, and `examples/spanish` is such an app in a module of its own, which CI
builds and tests. Publishing `core/` now would
give it FSRS cards, the storage contracts and a SQLite store for them, the
scheduler with its daily limits and answer receipts, the study log for AI
tutors, course files and their import, the drills over them, study languages,
role-play scenes, progress reports, learner records, AI requests with their
limits, daily reminders, access for learners and AI assistants, and the web app
with its interface. What is left before that:

- The flags and wiring of a server are still in `cmd/internal/hosting`, so a
  second app writes its own.
- The interface has its own pages and names for the Japanese drill kinds, so an
  app cannot use one of these names for a drill of its own.
- How `core/` is versioned is not decided. Splitting the module stays a separate
  decision.

## Constraints

Keep the server self-hosted and free of analytics. Use the standard library
where possible. Keep private course files and audio outside the repository.
Use synthetic test data and check the licences of any distributed content.
