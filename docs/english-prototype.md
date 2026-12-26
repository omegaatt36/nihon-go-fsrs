# English prototype

`cmd/english-web` is a second study app built from the same packages: English
for Mandarin speakers in Taiwan. It exists to test the
[upstream plan](upstream.md). It is not a finished product, and nothing in it
is Japanese except what the shared web interface still shows.

## Run it

```sh
task run-english
```

This builds the frontend and runs `go run ./cmd/english-web --local-user-id=1`.

Open <http://localhost:7004/ui/> and tap the sign-in button. With
`--local-user-id` or `--dev-mode`, the app gives that account an original
two-lesson sample course at every start, replacing the earlier copy.

One-tap sign-in requires a loopback address. Do not forward this port to a
public network.
The English app uses the `english_session` cookie. You can stay signed in
to both apps on localhost.
The database defaults to `./tmp/english.db`, apart from the Japanese app's.

## What it has

- The study language `englishForMandarin`: English target text, Mandarin
  explanations, IPA readings, the `en-US` speech voice and English tutor
  instructions for every AI feature.
- Two drills over the learner's courses. The lesson word drill shows a
  word's Mandarin meaning and asks for the English word among four from the
  same course, then shows its IPA and reads it aloud. It also plays the words
  the learner has learned and asks what they mean, and its settings let the
  learner spell the word instead of choosing it. The sentence drill does
  the same for example sentences, plays the learned ones for their meaning, and
  turns saved corrections into sentence cards that come back through the review
  queue.
- A drill the app brings itself, `cmd/english-web/irregular_past.go`: the past
  tense of 24 common irregular verbs, with the forms beginners mix them up with
  as the wrong options. It also plays the learned forms and takes typed ones.
  The shared packages know nothing about it.
- Course import with no Japanese course checks, from the sample, the courses
  page or `--courses-dir`.
- The shared home page, daily plan, statistics, mistakes notebook, courses and
  lesson pages, listing only these three drills. A lesson's path starts with
  its words in the lesson word drill, and every page counts words learned
  there: a lesson's progress, its end-of-lesson check, the textbook map, round
  summaries, weekly figures and milestones.
- Two AI features with `--gemini-api-key`: an explanation of a wrong sentence
  answer and role-play with an English-speaking partner, hints and
  corrections in Mandarin. A scene that keeps to a course gives the partner
  its lesson's words. Both features are open to the one-tap local account and,
  in dev mode, the dev account. The model's answers use the same fields as the
  Japanese app's, none of them named after a language.
- Tests that run the English flow on the shared storage contract: an answer
  sent again after a lost response is recorded once, and a saved correction
  comes back through the review queue when it falls due.

## What it does not have yet

- The other AI features. Memory aids work on Japanese word cards, the reading
  tutor on the Japanese passages, pronunciation scoring on Japanese speech,
  and Live grades Japanese words, so these stay off. Role-play scenes are
  shared with the Japanese app, and one of them is set at a Japanese language
  school.
- English reading and an English word list. The Japanese app brings its own pages
  for both, so this one has neither, and its daily plan has no shadowing step.
- Sign-in through Telegram, the bot, data packs, audio and assistant access.

## Flags

| Flag | Environment | Default | Description |
|---|---|---|---|
| `--metrics-listen` | `METRICS_LISTEN` | | Separate address for [Prometheus metrics](configuration.md#prometheus-metrics). Empty disables the listener. |
| `--ui-listen` | `UI_LISTEN` | `127.0.0.1:7004` | Address the web server binds to. |
| `--dev-mode` | `DEV_MODE` | `false` | Prints a sign-in code in the terminal and gives the dev account the sample course. |
| `--dev-user-id` | `DEV_USER_ID` | `0` | Account the dev sign-in code signs in to. |
| `--local-user-id` | `LOCAL_USER_ID` | `0` | Signs every visitor into this account with one tap and gives it the sample course. Use a loopback IP address or `localhost`. |
| `--gemini-api-key` | `GEMINI_API_KEY` | | Gemini API key. Empty turns the AI features off. |
| `--gemini-text-model` | `GEMINI_TEXT_MODEL` | `gemini-helium` | Text model for answer explanations and role-play. |
| `--gemini-daily-explain` | `GEMINI_DAILY_EXPLAIN` | `50` | Wrong-answer explanations per learner per day. |
| `--gemini-daily-role-play` | `GEMINI_DAILY_ROLE_PLAY` | `120` | Role-play partner replies per learner per day. |
| `--courses-dir` | `NIHONGO_COURSES_DIR` | | Directory of English course files to import at startup. |
| `--courses-user-id` | `NIHONGO_COURSES_USER_ID` | `0` | A positive ID overrides the default owner. Otherwise, the local account takes priority over the dev account, including dev account 0. |
| `--db-path` | `DB_PATH` | `./tmp/english.db` | Path to the SQLite progress database (`:memory:` for a disposable run). |
