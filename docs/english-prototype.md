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
- One drill, the sentence drill over the learner's courses. Saved
  corrections become sentence cards and come back through the review queue.
- Course import with no Japanese course checks, from the sample, the courses
  page or `--courses-dir`.
- The shared home page, daily plan, statistics, mistakes notebook, courses and
  lesson pages, listing only the sentence drill.
- Tests that run the English flow on the shared storage contract: an answer
  sent again after a lost response is recorded once, and a saved correction
  comes back through the review queue when it falls due.

## What it does not have yet

- AI features. The tutor instructions are written, but the prototype takes no
  Gemini key, and the role-play and Live review answer shapes still use the
  Japanese app's field names.
- A vocabulary drill. The word drill is built around Japanese spellings and
  readings, so English words are listed in their lessons but not drilled.
- English reading. The built-in passages and feeds are Japanese, so the app
  offers no reading page and its daily plan has no shadowing step.
- Sign-in through Telegram, the bot, data packs, audio and assistant access.

## Flags

| Flag | Environment | Default | Description |
|---|---|---|---|
| `--metrics-listen` | `METRICS_LISTEN` | | Separate address for [Prometheus metrics](configuration.md#prometheus-metrics). Empty disables the listener. |
| `--ui-listen` | `UI_LISTEN` | `127.0.0.1:7004` | Address the web server binds to. |
| `--dev-mode` | `DEV_MODE` | `false` | Prints a sign-in code in the terminal and gives the dev account the sample course. |
| `--dev-user-id` | `DEV_USER_ID` | `0` | Account the dev sign-in code signs in to. |
| `--local-user-id` | `LOCAL_USER_ID` | `0` | Signs every visitor into this account with one tap and gives it the sample course. Use a loopback IP address or `localhost`. |
| `--courses-dir` | `NIHONGO_COURSES_DIR` | | Directory of English course files to import at startup. |
| `--courses-user-id` | `NIHONGO_COURSES_USER_ID` | `0` | A positive ID overrides the default owner. Otherwise, the local account takes priority over the dev account, including dev account 0. |
| `--db-path` | `DB_PATH` | `./tmp/english.db` | Path to the SQLite progress database (`:memory:` for a disposable run). |
