# English prototype

`cmd/english-web` is a second study app built from the same packages: English
for Mandarin speakers in Taiwan. It tests the [upstream plan](upstream.md) by
running it. It is not a finished product.

## Run it

```sh
task run-english
```

This builds the frontend and runs `go run ./cmd/english-web --local-user-id=1`.

Open <http://localhost:7004/ui/> and tap the sign-in button. With
`--local-user-id` or `--dev-mode`, that account gets the
[Work English](#work-english) course.

One-tap sign-in requires a loopback address. Do not forward this port to a
public network. To study on a phone, [host it](#host-it) instead.
The English app uses the `english_session` cookie. You can stay signed in
to both apps on localhost.
The database defaults to `./tmp/english.db`, apart from the Japanese app's.

## Host it

The container image holds the English app next to the Japanese one, as
`/english-web`. It signs learners in the way the Japanese app does: with a
one-time code, or with Google once an account is linked. This runs it with
Docker Compose, beside or without the Japanese app:

```yaml
services:
  english:
    image: ghcr.io/omegaatt36/nihon-go-fsrs:${NIHON_GO_VERSION:-latest}
    command: /english-web
    restart: unless-stopped
    ports:
      - "127.0.0.1:7004:7003"
    environment:
      UI_LISTEN: ":7003"
      DB_PATH: /data/english.db
      ALLOWED_USER_IDS: "1"
      ADMIN_USER_ID: "1"
      PUBLIC_URL: https://english.example.com
      REMINDER_ENABLED: "true"
      TRUST_FORWARDED_FOR: "true"
      TZ: Asia/Taipei
    volumes:
      - ./english-data:/data
```

1. Keep `/data` in a folder of its own. The two apps must never open the same
   database.
2. Give it a host name of its own, such as `english.example.com`, behind a reverse
   proxy with HTTPS, as [Self-hosting](self-hosting.md#start-it-and-sign-in)
   describes for the Japanese app.
3. Run `docker compose exec english /english-web sign-in-code`, open
   `https://english.example.com/ui/` and enter the code.

`ALLOWED_USER_IDS` left empty lets anyone in as a guest. The admin gets the
[Work English](#work-english) course.

[Sign in with Google](self-hosting.md#sign-in-with-google) needs a redirect URI for
this host name too. `REMINDER_ENABLED` turns on the [daily reminder](#reminders).
`MCP_ENABLED` lets learners connect [AI assistants](agents.md), which need the paths
named there on this host name too. [Backups](self-hosting.md#backups) and
[upgrades](self-hosting.md#upgrading) work as for the Japanese app.

## Reminders

With `--reminder-enabled`, learners can ask for one reminder a day on the days a drill
has something due, as in the Japanese app: open **Reminders** from Home, turn on the
notifications of this device, then choose a time. They arrive as browser notifications,
in Traditional Chinese unless the learner picked English. Browsers allow them only over
HTTPS or on localhost, and an iPhone or iPad only from the app on its home screen
([if none arrives](troubleshooting.md#reminders-and-notifications)). There is no Telegram
bot.

## Work English

`cmd/english-web/courses/work-english.json` is a course for Mandarin speakers in
Taiwan who use English at work: 20 lessons, from daily updates and scheduling to
incidents, customers and interviews. Each has 20 words and phrases, 12 sentences
and a short conversation. At five new words a day it lasts about 80 days.

- It was written for this project, without a textbook or word list as its source, and
  has the licence of the rest of the code. It is the one course file the repository
  may hold; [others stay out](courses.md).
- The IPA is American and comes from the
  [CMU Pronouncing Dictionary](https://github.com/cmusphinx/cmudict), with a few entries
  corrected by hand.
- `work-english-grammar.json` next to it has 40 grammar points, two a lesson, each with a
  title, a pattern and a note in Mandarin, and what to leave out of which of the lesson's
  sentences. It uses the format of [grammar rules](data-pack.md#grammar-rules), so the
  points can be rewritten or replaced without touching the code. A test checks that every
  point finds its sentences and has enough wrong options. Keep a point's `key` while it
  teaches the same thing, because progress belongs to it.
- Two words never share a Chinese meaning, because a question that shows the meaning
  would have two right answers. A test checks that, and that nothing repeats.
- The account that owns the course gets a corrected copy at the next start and keeps its
  place and progress. Progress belongs to the English word, so changing a word's
  spelling starts it afresh. Someone who deletes the course and has another one does not
  get it back.

## Read your own English

Under **English reading** on the home page, paste an email, an article or notes. The app
cuts the text into sentences, joining lines that were only wrapped, and keeps it in the
learner's account: up to 50 texts of 20,000 characters. Nobody else sees them.

Tap a sentence to look up its words, hear it, repeat it aloud, or ask the
[reading tutor](#what-it-has) about it. A word from a course keeps the meaning the course gives it. Any
other word, or a phrase such as *carry out*, comes from a dictionary built into the
app, and no text leaves the server for it. Words such as *the* and *of*, and names, are
left out.

To practise a word, choose it under the sentence:

- A word of a course only moves ahead of the other new words.
- Any other word is saved with its meaning, up to 60 characters. The form starts with the
  dictionary's, and the learner can change it to what fits the sentence.

Chosen words come before the lesson's new words in the daily plan and the lesson word
drill, within the daily limit, and come back through the review queue. **My words** on the
reading page lists the saved ones, up to 1,000, to change or remove. Removing one stops its
questions and keeps its history.

Saved words are stored as one more course of the learner, titled `我的生字 (My words)`, which the
textbook pages leave out. An app without this feature, such as v0.2.2, shows it as a
textbook instead, so going back to it loses nothing.

The dictionary is open data, in `cmd/english-web/dictionary`:

- The Chinese comes from the [Chinese Open Wordnet](https://github.com/bond-lab/cow) 1.1,
  which explains the word senses of Princeton WordNet 3.0. OpenCC turned it into Traditional
  Chinese with Taiwan wording.
- The IPA comes from the CMU Pronouncing Dictionary, one pronunciation a word.
- It has about 58,000 words and phrases, 43,000 of them with Chinese. Common words such
  as *database* lack it, and some have an odd first meaning, because the source
  lists translations without saying which is usual.
- `LICENSE` next to it holds the licences of the three sources, which allow changes and
  copies with their notice.

`go run ./cmd/gen-english-dictionary` writes the files again from the WordNet database
files, `cow-1.1.xml` and `cmudict.dict`; `-h` lists the paths it needs.

## What it has

- The study language `englishForMandarin`: English target text, Mandarin
  explanations, IPA readings, the `en-US` speech voice and English tutor
  instructions for every AI feature.
- Five drills over the learner's courses. The lesson word drill shows a
  word's Mandarin meaning and asks for the English word among four from the
  same course, then shows its IPA and reads it aloud. It also plays the words
  the learner has learned and asks what they mean, and its settings let the
  learner spell the word instead of choosing it. The sentence drill does
  the same for example sentences, plays the learned ones for their meaning, and
  turns saved corrections into sentence cards that come back through the review
  queue. The word order drill shows a translation and the pieces of its sentence to put
  back in order. Each word is a piece, except that a phrase of the course, such as
  *wrap up*, stays whole and an article or a word such as *my* stays with the next word.
  A sentence of fewer than 3 or more than 8 pieces is left out. The fill-in drill
  leaves a course word out of a sentence of its own lesson or an earlier one, shows the
  translation and asks for the word among four. It knows the word with *-s*, *-ed*,
  *-ing* and its irregular past, in `cmd/english-web/forms.go`, and then every option has
  that form, spelled as the course spells it. An option never means something the
  translation says. 320 of the 400 words can be asked; no sentence up to their lesson
  uses the others. The grammar drill leaves the words that show a grammar point out of a
  sentence of its lesson, and explains the pattern after the answer. Only the Work
  English course has such points.
- A drill the app brings itself, `cmd/english-web/irregular_past.go`: the past
  tense of 24 common irregular verbs, with the forms beginners mix them up with
  as the wrong options. It also plays the learned forms and takes typed ones.
  The shared packages know nothing about it.
- Course import with no Japanese course checks, from the built-in one, the courses
  page or `--courses-dir`.
- Shadowing. The daily plan asks for three sentences of the lessons reached. The
  device's own voice reads each one, the learner records themselves and rates how it
  went, and a hard one comes back sooner. Recordings stay on the device.
- The shared home page, daily plan, statistics, mistakes notebook, courses and
  lesson pages, listing only these six drills. A lesson's path starts with
  its words in the lesson word drill, and every page counts words learned
  there: a lesson's progress, its end-of-lesson check, the textbook map, round
  summaries, weekly figures and milestones. Then comes one new grammar point a day, beside
  the daily limit. Word order and the fill-in drill are optional
  steps of the path. The check asks one question of each of these three.
- Five AI features with `--gemini-api-key`: a tutor who explains a sentence of a text the
  learner saved, an explanation of a wrong sentence answer, a memory aid on the page of a course word missed at least twice, which the
  mistakes notebook links to, role-play with an English-speaking partner, hints and
  corrections in Mandarin, and a [voice chat](ai.md#voice-chat) with a coach who asks
  about today's course words and sentences. After a voice chat, the words answered
  out loud can count as answers of the lesson word drill. Both have six scenes at work, such as a
  daily team meeting, besides the everyday ones of the Japanese app. In voice chat, a scene
  at work suggests a pattern and words of the course. Role-play also has a scene with the
  course words the learner keeps missing. A scene that keeps to a course
  gives the partner its lesson's words. They are open to the one-tap local account, the
  dev account in dev mode, and signed-in accounts on `ALLOWED_USER_IDS`. The model's answers use the same fields as the
  Japanese app's, none of them named after a language.
- Sign-in with one-time codes and Google, signed-in devices, the admin page and daily
  reminders, all from the same settings as the Japanese app.
- [AI assistants](agents.md) such as ChatGPT can read a learner's progress, if the
  operator turns that on, and suggest English sentences to practise. They see the
  course words with their meanings, and the app under its own name.
- Its own name, `english-fsrs`, on the pages, in the browser tab and under its icon on a
  phone. Pages shared with the Japanese app say which language they teach.
- Tests that run the English flow on the shared storage contract: an answer
  sent again after a lost response is recorded once, and a saved correction
  comes back through the review queue when it falls due.

## What it does not have yet

- Pronunciation scoring, which works on Japanese speech, so it stays off.
- Graded texts, news and a word list outside courses. The Japanese app brings its own
  pages for these.
- Telegram, data packs and audio.

## Flags

| Flag | Environment | Default | Description |
|---|---|---|---|
| `--metrics-listen` | `METRICS_LISTEN` | | Separate address for [Prometheus metrics](configuration.md#prometheus-metrics). Empty disables the listener. |
| `--ui-listen` | `UI_LISTEN` | `127.0.0.1:7004` | Address the web server binds to. |
| `--db-path` | `DB_PATH` | `./tmp/english.db` | Path to the SQLite progress database (`:memory:` for a disposable run). Never the Japanese app's. |
| `--allowed-user-ids` | `ALLOWED_USER_IDS`, `ALLOWED_TELEGRAM_IDS`, alias `--allowed-telegram-ids` | | Comma-separated account IDs that may sign in and use the AI features. Empty allows only the local and dev accounts when `LOCAL_USER_ID` is set, and otherwise anyone, including guests. |
| `--admin-user-id` | `ADMIN_USER_ID`, `ADMIN_TELEGRAM_ID`, alias `--admin-telegram-id` | | Account given the admin page and AI access. |
| `--reminder-enabled` | `REMINDER_ENABLED` | `false` | Runs the [daily reminder](#reminders). Learners still opt in from Home. |
| `--public-url` | `PUBLIC_URL` | | Address learners reach the app at, such as `https://english.example.com`. Google sign-in needs it, AI apps such as ChatGPT sign in through it when `MCP_ENABLED` is set, and push services get it as the sender's contact. |
| `--mcp-enabled` | `MCP_ENABLED` | `false` | Lets signed-in learners connect [AI assistants](agents.md) that read their progress. |
| `--mcp-oauth-client-hosts` | `MCP_OAUTH_CLIENT_HOSTS` | `claude.ai,chatgpt.com,openai.com` | Comma-separated hosts whose AI apps may sign in. |
| `--oidc-client-id` | `OIDC_CLIENT_ID` | | Client ID from Google or another OpenID Connect provider. Empty turns that sign-in off. |
| `--oidc-client-secret` | `OIDC_CLIENT_SECRET` | | Client secret that goes with it. |
| `--oidc-issuer` | `OIDC_ISSUER` | `https://accounts.google.com` | The provider the client belongs to. |
| `--oidc-name` | `OIDC_NAME` | | Provider name on the button. |
| `--trust-forwarded-for` | `TRUST_FORWARDED_FOR` | `false` | Take the client's address from the last `X-Forwarded-For` entry. Only behind exactly one reverse proxy that sets it. |
| `--trusted-proxies` | `TRUSTED_PROXIES` | | Comma-separated addresses and networks of your [reverse proxies](self-hosting.md#behind-a-reverse-proxy). |
| `--dev-mode` | `DEV_MODE` | `false` | Prints a sign-in code in the terminal and gives the dev account the Work English course. |
| `--dev-user-id` | `DEV_USER_ID` | `0` | Account the dev sign-in code signs in to. |
| `--local-user-id` | `LOCAL_USER_ID` | `0` | Signs every visitor into this account with one tap and gives it the Work English course. Use a loopback IP address or `localhost`. |
| `--gemini-api-key` | `GEMINI_API_KEY` | | Gemini API key. Empty turns the AI features off. |
| `--gemini-text-model` | `GEMINI_TEXT_MODEL` | `gemini-helium` | Text model for answer explanations, memory aids, the reading tutor, role-play and the review of a voice chat. |
| `--gemini-live-model` | `GEMINI_LIVE_MODEL` | `gemini-4-live` | Model for voice chat. |
| `--gemini-daily-explain` | `GEMINI_DAILY_EXPLAIN` | `50` | Wrong-answer explanations per learner per day. |
| `--gemini-daily-mnemonic` | `GEMINI_DAILY_MNEMONIC` | `20` | Memory aids for missed words per learner per day. |
| `--gemini-daily-reading` | `GEMINI_DAILY_READING` | `30` | Reading tutor answers per learner per day. |
| `--gemini-daily-role-play` | `GEMINI_DAILY_ROLE_PLAY` | `120` | Role-play partner replies per learner per day. |
| `--gemini-daily-live` | `GEMINI_DAILY_LIVE` | `6` | Voice chats per learner per day, up to 15 minutes each. The admin is exempt; `0` turns them off for everyone. |
| `--courses-dir` | `NIHONGO_COURSES_DIR` | | Directory of English course files to import at startup. |
| `--courses-user-id` | `NIHONGO_COURSES_USER_ID` | `0` | A positive ID overrides the default owner. Otherwise, the local account comes before the dev account, including dev account 0, and the dev account before the admin. |
