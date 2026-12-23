# Self-hosting

nihon-go-fsrs is one process and one SQLite file. This page covers how people
sign in, running it over HTTPS with or without Telegram, where its data lives, and how
to keep that data safe. Every setting named here is listed in
[Configuration](configuration.md).

## Which binary

| Binary | Use it for |
|---|---|
| `cmd/bot` | Deployments. Runs the web app, and also the Telegram bot when `BOT_TOKEN` is set. This is the binary in the container image. |
| `cmd/web` | Local development. Runs the web app alone and adds `--dev-mode` with a terminal sign-in code. |

Both serve the app under `/ui/` on `UI_LISTEN` (default `:7003`), and
`GET /ui/health` answers for health checks. The bot uses long polling, so it
needs no inbound webhook.

## Who can sign in

| Setting | Who can sign in |
|---|---|
| `LOCAL_USER_ID=<id>` | Everyone who reaches the server, as that one account. For a personal server on localhost or behind your own sign-in. |
| None needed | Anyone with a [one-time code](#one-time-codes), as the account the code was made for. |
| `OIDC_CLIENT_ID` set | Also learners who linked their [Google account](#sign-in-with-google), or one at another provider. |
| `BOT_TOKEN` and `WEB_APP_URL` | Also Telegram users, inside the Mini App. The bot's `/otp` command gives codes too. |
| `ALLOWED_USER_IDS` set | Only those account IDs. Every way of signing in needs one of them. |
| `ALLOWED_USER_IDS` empty | Anyone. A visitor who is not signed in can continue as a temporary guest. |

A browser or installed app that signs in stays signed in until 90 days after it
last opened the app. Learners see their devices under **Settings > Signed-in
devices** and can sign each of them out there, which works at once. A session
Telegram starts lasts a day, because Telegram signs the learner in again each
time it opens the Mini App.

### One-time codes

There are no passwords. A new browser signs in with a code, which works once
and for 5 minutes, and signs in to the account that made it. A code comes from:

- **A signed-in device**: **Settings > Signed-in devices > Add a device**.
- **The server**, for the first device or when no device is left: the
  `sign-in-code` command below.
- **The Telegram bot**, when it runs: send `/otp`.

```sh
docker exec <container> /nihon-go-fsrs sign-in-code
```

The command opens the same `DB_PATH` as the server, which can keep running. The
code is for `ADMIN_USER_ID`, else `LOCAL_USER_ID`, else the only account
there is; add `--user-id=<id>` when there are several. On an empty server it is
for account 1. Each client may try 30 codes a minute.

### Sign in with Google

This is off until you give the server a client of your own at Google.

1. In the Google Cloud console, open
   [Google Auth Platform](https://console.cloud.google.com/auth/clients) and
   fill in **Branding** if it asks.
2. Create a client of the type **Web application**. Under **Authorized redirect
   URIs**, add your public address followed by `/ui/auth/callback`, for example
   `https://nihongo.example.com/ui/auth/callback`. It has to match exactly.
3. Set `PUBLIC_URL` to the public address, for example
   `https://nihongo.example.com`, and `OIDC_CLIENT_ID` and `OIDC_CLIENT_SECRET`
   to what Google gave you.

The app asks Google only for the account's identifier and email address, so
Google needs no app verification and no list of test users.

A Google account opens nothing by itself. A learner signs in another way first
and links it under **Settings > Signed-in devices**. An account nobody linked
is refused, and the allowlist still applies. The button does not appear inside
Telegram, where Google refuses to run.

Any other OpenID Connect provider works too: set `OIDC_ISSUER` to its address.

### Guests

Guest sessions last 7 days, and guest progress is purged after that. It cannot
be moved to an account. New guest sessions are rate-limited per client.

With `LOCAL_USER_ID` and a non-empty `ALLOWED_USER_IDS`, the local ID must
be on the list. When `ALLOWED_USER_IDS` is set, audio clips under
`/ui/static/audio/` are served only to signed-in sessions too.

## Running without Telegram

1. Leave `BOT_TOKEN` empty and serve the app over HTTPS. Point your reverse
   proxy at `UI_LISTEN`. Browsers keep the session only over HTTPS or on
   `localhost`.
2. Run `sign-in-code` on the server, open `/ui/` and enter the code.
3. Set `ALLOWED_USER_IDS` to the account IDs that may use it, for example
   `1`, unless you mean to offer guest access.

Another person gets an account of their own with `sign-in-code --user-id=<id>`
and any positive number that is not taken. Learners can
[install the app](features.md#on-the-home-screen) on their phones.

## Running with Telegram

1. Create a bot with [@BotFather](https://t.me/BotFather) and keep its token.
2. Serve the app over HTTPS at a public address. Telegram opens Mini Apps only
   over HTTPS. Point your reverse proxy at `UI_LISTEN`.
3. Set `BOT_TOKEN`, and `WEB_APP_URL` to the public URL of the app, including
   the `/ui/` path, for example `https://nihongo.example.com/ui/`.
4. Set `ALLOWED_USER_IDS` to the Telegram user IDs that may use it,
   comma-separated. Leave it empty only if you mean to offer guest access.
5. Optionally set `ADMIN_USER_ID` to your own ID.

The bot answers `/start` with a button that opens the Mini App, and `/otp`
with a one-time code for signing in from a browser. It refreshes its command
menu every time it starts. `BOT_LOCALE` (`en` or `zh-TW`) is its language for
users whose Telegram language is neither.

Telegram Web embeds the Mini App in an iframe. Forward the
`X-Nihongo-Embedded` request header so HTTPS sign-ins in that frame receive
a partitioned `SameSite=None` cookie. Standalone sign-ins keep `SameSite=Lax`.
If the browser blocks the cookie, open the HTTPS app URL directly and request
a fresh code. The bot confirms code consumption before the browser sends
the cookie back.

Behind a reverse proxy, set `TRUST_FORWARDED_FOR=true` so rate limits use the
client address from `X-Forwarded-For`. Enable it only when the proxy sets that
header, because a client could otherwise choose its own address.

### Admin

`ADMIN_USER_ID` turns on the admin endpoints for that one account:
reading recent Live voice-chat logs, and the reminder status and manual
trigger. The admin may also use the AI features without an allowlist and has
no daily cap on Live sessions. An empty or malformed value leaves the admin
features off and is only logged.

### Reminders

`REMINDER_ENABLED=true` starts the daily reminder loop, with or without the
Telegram bot. Browser notifications need HTTPS and nothing else to set up: the
server makes its own key on first start and keeps it in the database, so a
restored backup keeps every device subscribed. It has to reach the browser
makers' push services on the internet. A learner gets a
reminder only after turning reminders on in the app's settings, and only if
the allowlist admits them.

## AI features

Set `GEMINI_API_KEY` to turn them on. They are offered to the admin, and to
signed-in learners when `ALLOWED_USER_IDS` is set; guests never get them.
`cmd/web --dev-mode` offers them to the dev user. On a personal server with
`LOCAL_USER_ID`, put that same ID in `ALLOWED_USER_IDS` (or
`ADMIN_USER_ID`) to get them. Each feature has a
per-learner daily quota, and `0` turns a feature off. See
[Features](features.md#ai-features) and [Privacy and data flow](privacy.md).

## Storage

| What | Where | Notes |
|---|---|---|
| Progress database | `DB_PATH` (default `./tmp/nihon-go.db`) | SQLite in WAL mode. Migrations run at start; keep the file on a persistent volume. |
| Data Pack | `NIHONGO_DATA_DIR` | Read-only JSON files, read once at start. See [Data Packs](data-pack.md). |
| Audio clips | `NIHONGO_AUDIO_DIR` | Read from disk on each request; never embedded. |
| Textbook files | `NIHONGO_COURSES_DIR` | Imported for one owner at every start. See [Textbook courses](courses.md). |

The database holds learners' FSRS progress, answers, preferences, imported
courses, saved corrections, AI usage counters and Live voice-chat transcripts.
Treat it as personal data.

### Backups

Because the database runs in WAL mode, copying the `.db` file alone while the
app runs can miss recent writes. Either stop the app and copy the `.db`,
`-wal` and `-shm` files together, or take an online copy with the `sqlite3`
CLI:

```sh
sqlite3 /data/nihon-go.db ".backup '/backup/nihon-go-$(date +%F).db'"
```

## Container example

```sh
docker run -d --name nihon-go \
  -p 127.0.0.1:7003:7003 \
  -e BOT_TOKEN=... \
  -e WEB_APP_URL=https://nihongo.example.com/ui/ \
  -e ALLOWED_USER_IDS=123456789 \
  -e ADMIN_USER_ID=123456789 \
  -e TRUST_FORWARDED_FOR=true \
  -e DB_PATH=/data/nihon-go.db \
  -e NIHONGO_DATA_DIR=/pack -e NIHONGO_AUDIO_DIR=/audio \
  -e TZ=Asia/Tokyo \
  -v nihon-go-data:/data -v /srv/open-pack:/pack:ro -v /srv/audio:/audio:ro \
  ghcr.io/omegaatt36/nihon-go-fsrs:v0.1.3
```

Pin a release tag rather than `latest` on a server, so an upgrade is a choice.
Put a TLS-terminating reverse proxy in front of port 7003.
