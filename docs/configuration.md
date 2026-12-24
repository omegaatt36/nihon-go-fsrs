# Configuration

Every setting of `cmd/bot` and `cmd/web` can be given as a flag or as an
environment variable; a flag wins over the variable. Run a binary with
`--help` for the same list. `go test ./cmd/...` fails when a flag is missing
from this page or its row lacks the flag's variables, aliases or default.

The **Binary** column says which binary has the flag. The container image runs
`cmd/bot`.

For `cmd/english-web`, see the [English prototype flags](english-prototype.md#flags).
It binds to `127.0.0.1:7004` by default. One-tap sign-in requires a loopback address.

## Server and storage

| Flag | Environment | Default | Binary | Description |
|---|---|---|---|---|
| `--metrics-listen` | `METRICS_LISTEN` | | both | Separate address for [Prometheus metrics](configuration.md#prometheus-metrics). Empty disables the listener. |
| `--ui-listen` | `UI_LISTEN` | `:7003` | both | Address the web server binds to. The app is served under `/ui/`. |
| `--db-path` | `DB_PATH` | `./tmp/nihon-go.db` | both | SQLite progress database. `:memory:` gives a disposable run. |
| `--data-dir` | `NIHONGO_DATA_DIR` | | both | Folder of optional [Data Pack](data-pack.md) files, read once at start. |
| `--audio-dir` | `NIHONGO_AUDIO_DIR` | | both | Folder of mp3 clips served under `/ui/static/audio/`. Empty means audio requests return 404 and the app falls back to browser speech synthesis. |
| `--courses-dir` | `NIHONGO_COURSES_DIR` | | both | Folder of [textbook course](courses.md) files imported at every start. Off when empty. |
| `--courses-user-id` | `NIHONGO_COURSES_USER_ID` | | both | Account that owns the imported courses. Defaults to `ADMIN_USER_ID` in `cmd/bot` and `DEV_USER_ID` in `cmd/web --dev-mode`. |
| `--trust-forwarded-for` | `TRUST_FORWARDED_FOR` | `false` | both | Take the client's address from the last `X-Forwarded-For` entry, for rate limits and the [security log](security.md#the-security-log). Enable only behind exactly one reverse proxy that sets it. |
| `--trusted-proxies` | `TRUSTED_PROXIES` | | both | Comma-separated addresses and networks of your reverse proxies, such as `10.0.0.0/8,192.0.2.7`. The client is the last `X-Forwarded-For` entry that is not one of them, so it also works [behind a CDN and an ingress](self-hosting.md#behind-a-reverse-proxy). Wins over `TRUST_FORWARDED_FOR`. |

`TZ` is read as an environment variable only. It is the day boundary for
learners whose browser has not reported a time zone. When it is unset the host
zone linked from `/etc/localtime` is used, and UTC if that has no known name.

## Prometheus metrics

To collect metrics locally, start the app with `--metrics-listen=127.0.0.1:9091`.
Configure Prometheus to scrape `http://127.0.0.1:9091/metrics`.
The web listener does not serve metrics. If either listener cannot start, the process exits with an error.

The metrics listener has no authentication or TLS. Use loopback or restrict access to the scraper on a private network.
Keep this port outside the public reverse proxy. The app sends no metrics to external services.

| Metric | Labels | Meaning |
|---|---|---|
| `study_build_info` | `version` | Build version or `dev` |
| `study_http_requests_in_flight` | | Active web requests |
| `study_http_requests_total` | `method`, `route`, `status` | Completed web requests |
| `study_http_request_duration_seconds` | `method`, `route` | Request duration as a classic histogram with cumulative `le` buckets |

The route label uses the registered route pattern or `unmatched`. Unrecognized methods use `OTHER`.
Metrics exclude health checks, scrape requests, raw URLs, account IDs and study content.

## Sign-in and Telegram

| Flag | Environment | Default | Binary | Description |
|---|---|---|---|---|
| `--bot-token` | `BOT_TOKEN` | | both | Telegram bot token. In `cmd/bot` it also starts the bot; empty runs the web app alone, and learners sign in with [one-time codes](self-hosting.md#one-time-codes). In `cmd/web` it only validates Mini App sign-ins. |
| `--web-app-url` | `WEB_APP_URL` | | bot | Public HTTPS URL of the app, including `/ui/`. Required with `BOT_TOKEN`. |
| `--allowed-user-ids` | `ALLOWED_USER_IDS`, `ALLOWED_TELEGRAM_IDS`, alias `--allowed-telegram-ids` | | both | Comma-separated account IDs allowed to sign in, besides accounts the admin approved. When set, audio clips also need a signed-in session and signed-in learners may use the AI features. Empty allows anyone, including guests. |
| `--admin-user-id` | `ADMIN_USER_ID`, `ADMIN_TELEGRAM_ID`, alias `--admin-telegram-id` | | bot | Account given the admin endpoints and AI access. Empty or malformed leaves admin features off. |
| `--local-user-id` | `LOCAL_USER_ID` | | both | Signs every visitor into this account with one tap, no Telegram needed. `0` is off. Anyone who reaches the server gets in, so bind to localhost or put your own sign-in in front. Must be on `ALLOWED_USER_IDS` when that is set. |
| `--bot-locale` | `BOT_LOCALE` | `en` | bot | Bot language (`en` or `zh-TW`) for users whose Telegram language is neither, and for reminders to learners whose app language is automatic. |
| `--reminder-enabled` | `REMINDER_ENABLED` | `false` | bot | Runs the reminder loop, over browser notifications and, with `BOT_TOKEN`, Telegram. Learners still opt in from the app's settings. |
| `--verbose` | `VERBOSE` | `false` | bot | Verbose Telegram client logging. |
| `--dev-mode` | `DEV_MODE` | `false` | web | Local development: prints a sign-in code in the terminal (type `otp` for another) and gives the dev user the AI features. |
| `--dev-user-id` | `DEV_USER_ID` | | web | Account the dev sign-in code is for. |
| `--oidc-client-id` | `OIDC_CLIENT_ID` | | both | Client ID from Google or another OpenID Connect provider. Learners can then link that account and [sign in with it](self-hosting.md#sign-in-with-google). Needs `PUBLIC_URL`. Empty turns it off. |
| `--oidc-client-secret` | `OIDC_CLIENT_SECRET` | | both | Client secret that goes with it. |
| `--oidc-issuer` | `OIDC_ISSUER` | `https://accounts.google.com` | both | The provider the client belongs to. |
| `--oidc-name` | `OIDC_NAME` | | both | Provider name on the button. Defaults to Google, or the issuer's host for another provider. |
| `--join-requests-enabled` | `JOIN_REQUESTS_ENABLED` | `false` | bot | Lets people without an account [ask to join](self-hosting.md#let-people-ask-to-join) with that provider; the admin approves each. Needs `OIDC_CLIENT_ID`, `ALLOWED_USER_IDS` and an `ADMIN_USER_ID` on that list, and does not start with `LOCAL_USER_ID`. |

An account ID is a positive number. A Telegram account's ID is the Telegram
user ID. The older names with `TELEGRAM` still work; when both are set, the
first one listed is used, even if it is empty.

`cmd/bot sign-in-code` prints a one-time code for this server and exits. It
takes `--user-id`, the account to sign in to. See
[Self-hosting](self-hosting.md#one-time-codes).

## AI assistants

| Flag | Environment | Default | Binary | Description |
|---|---|---|---|---|
| `--mcp-enabled` | `MCP_ENABLED` | `false` | both | Lets signed-in learners create tokens on the **AI assistants** page, and serves `/mcp`, where an assistant holding one reads that learner's progress. Assistants cannot change progress; a learner can let one suggest sentence cards that wait for them in the mistakes notebook. Guests never get a token, and a learner taken off `ALLOWED_USER_IDS` loses access at once. Expose `/mcp` through your reverse proxy for assistants outside your network. |
| `--public-url` | `PUBLIC_URL` | | both | Address learners reach the server at, such as `https://nihongo.example.com`: HTTPS with no path, or `http://localhost` for local testing. With `--mcp-enabled`, it turns on OAuth so apps like Claude and ChatGPT can connect by signing in instead of pasting a token. Expose `/mcp`, `/oauth/` and `/.well-known/oauth-*` through your reverse proxy. Empty leaves personal tokens as the only way in. |
| `--mcp-oauth-client-hosts` | `MCP_OAUTH_CLIENT_HOSTS` | `claude.ai,chatgpt.com,openai.com` | both | Comma-separated hosts whose apps may sign in with OAuth. An app names itself with the URL of its client metadata document, and only URLs on these hosts are fetched, as are the public keys of apps that sign their token requests. `*` allows any public host; the consent page still shows the app's host. |

## AI features

All AI features are off while `GEMINI_API_KEY` is empty. Who may use them is
described in [Self-hosting](self-hosting.md#ai-features).

| Flag | Environment | Default | Binary | Description |
|---|---|---|---|---|
| `--gemini-api-key` | `GEMINI_API_KEY` | | both | Gemini API key. Empty turns every AI feature off. |
| `--gemini-text-model` | `GEMINI_TEXT_MODEL`, `GEMINI_READING_MODEL`, alias `--gemini-reading-model` | `gemini-helium` | both | Text model for reading questions, pronunciation scoring, explanations, memory aids, role-play and the Live review. |
| `--gemini-live-model` | `GEMINI_LIVE_MODEL` | `gemini-4-live` | both | Model for Live voice chat. |

Each learner has a daily quota per feature, counted per local day in SQLite,
so a restart does not reset it. A failed model call gives the use back, and `0`
turns that feature off and hides it.

Hourly limits apply on top, for each learner and for the whole server. They
have no setting, and a restart clears them:

| Feature | Per learner | Whole server |
|---|---|---|
| Reading questions | 20 | 60 |
| Pronunciation scorings | 60 | 200 |
| Wrong-answer explanations | 30 | 90 |
| Weak-word memory aids | 20 | 60 |
| Role-play replies | 60 | 180 |
| Drafts of short texts | 20 | 60 |
| Reviews of a Live conversation | 20 | 60 |
| Live voice-chat sessions | | 20 |

The server also answers two text requests and scores two recordings at a time.
A learner who asks while it is busy is told to try again shortly.

| Flag | Environment | Default | Binary | Description |
|---|---|---|---|---|
| `--gemini-daily-reading` | `GEMINI_DAILY_READING` | `30` | both | Reading questions per learner per day. |
| `--gemini-daily-pronounce` | `GEMINI_DAILY_PRONOUNCE` | `60` | both | Pronunciation scorings per learner per day. |
| `--gemini-daily-live` | `GEMINI_DAILY_LIVE` | `6` | both | Live voice-chat sessions per learner per day, up to 15 minutes each. The admin is exempt; `0` turns Live off for everyone. |
| `--gemini-daily-explain` | `GEMINI_DAILY_EXPLAIN` | `50` | both | Wrong-answer explanations per learner per day. |
| `--gemini-daily-mnemonic` | `GEMINI_DAILY_MNEMONIC` | `20` | both | Weak-word memory aids per learner per day. |
| `--gemini-daily-role-play` | `GEMINI_DAILY_ROLE_PLAY` | `120` | both | Role-play partner replies per learner per day. |
| `--gemini-daily-story` | `GEMINI_DAILY_STORY` | `20` | both | Drafts of short texts per learner per day. A text takes one, or two when the first is too hard. |

Every text request allows up to 4,096 output tokens and asks the model to think little (`thinkingLevel: low`), so short answers are not crowded out by thinking. If the text model rejects that setting, the server logs one warning and sends later requests without it until it restarts. If Gemini returns no visible text, or a JSON answer stops at the output limit, the warning includes the finish and block reasons and token counts when available. Check for `MAX_TOKENS` and a large `thoughtsTokenCount` before attributing a failed answer to the output limit.

## Offline tools

The pack builders and checkers under `cmd/` have their own flags. Run them with
`go run ./cmd/<tool> --help`, or through the `task` targets described in
[Data Packs](data-pack.md):

| Tool | Task | Purpose |
|---|---|---|
| `cmd/pack-jmdict` | `task pack-jmdict`, `task pack-open` | Open-data pack from JMdict, KANJIDIC2, Tatoeba and open JLPT lists |
| `cmd/gen-particles` | `task gen-particles` | `particles.json` from a pack's `words.json` |
| `cmd/gen-cloze` | `task gen-cloze` | `cloze.json` from a pack's `words.json` |
| `cmd/pack-anki` | `task pack-anki` | `words.json` and audio from your own Anki decks |
| `cmd/gen-kana-audio` | `task gen-kana-audio` | Kana clips from a local VOICEVOX ENGINE |
| `cmd/gen-open-audio` | `task audio-plan`, `task audio-render-nemo`, `task audio-verify` | Audio pack with `audio-manifest.json` from a local VOICEVOX Nemo engine |
| `cmd/check-reading` | `task reading-check` | Checks the configured reading feeds |
