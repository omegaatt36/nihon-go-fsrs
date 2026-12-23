# Troubleshooting

Each heading is what you see, either in the app or in the server's log. If your
problem is not here, [open an issue](https://github.com/omegaatt36/nihon-go-fsrs/issues)
with your version and the log lines around it.

To read the log, run this in the folder with your `compose.yaml`:

```sh
docker compose logs --tail=50
```

## Opening the app and signing in

### 404 page not found

The app lives under `/ui/`, and the bare domain has no page. Open
`https://nihongo.example.com/ui/` with your own domain.

If that address does not answer either, ask the server directly:

```sh
curl -i http://127.0.0.1:7003/ui/health
```

A `200` means the app runs and the [reverse proxy](self-hosting.md#start-it-and-sign-in)
does not reach it. No answer means [the server did not start](#the-server-does-not-start).

### No session cookie was received

You opened the app over plain HTTP, at an address other than `localhost`, and
the browser refused to keep the sign-in. Open the HTTPS address instead. The
code you typed is used up, so get a new one.

If you are on HTTPS already, the browser blocks cookies for this site. Allow
them and try again.

### Invalid or expired sign-in code

A code works once, for 5 minutes, and a new code cancels the one before it. Get
another with any of [these ways](self-hosting.md#one-time-codes) and type the
newest one.

If a fresh code from `sign-in-code` fails too, the command and the server use
different databases. Run it with `docker compose exec`, inside the container
that serves the app, so both read the same `DB_PATH`.

### account 2 may not sign in

`sign-in-code` says this when the account is neither in `ALLOWED_USER_IDS` nor
approved on the admin page, or when the admin suspended it. To let it in, add
the number to the list, separated by commas, and run `docker compose up -d`
before you ask for the code again.

### Too many requests

One client may try 30 codes a minute, so wait a minute. If people who tried
nothing see this too, the server takes everyone behind your proxy for
one client. Tell it [which proxy is yours](self-hosting.md#behind-a-reverse-proxy).

### redirect_uri_mismatch

Google shows this when the address the app sends is not on your client's list.
Under **Authorized redirect URIs**, add your `PUBLIC_URL` followed by
`/ui/auth/callback`, with the same `https://` and domain and no slash at the end.

### Unknown device

A device in **Settings > Signed-in devices** has this name when it signed in
before v0.1.18, which was the first version to note what a device is, or when
its browser does not say. The dates beside it help you recognise it.

If you are not sure that it is yours, sign it out there. Your own device gets
its name the next time you sign in on it.

## Reminders and notifications

### Check that notifications work

1. On the phone or computer that should get them, open **Reminders** from Home.
2. Under **Notifications on this device**, select **Turn on notifications** and
   allow them when the browser asks.
3. Select **Send a test notification**. It should appear in a moment.
4. Turn on **Receive daily reminder** above it, choose a time and save.

Each device is turned on by itself. The test only goes to the device you are on.

### There is no Reminders link or no notification button

The server needs `REMINDER_ENABLED=true`. With a `BOT_TOKEN` and without that
setting, the page is there but no reminder is ever sent.

Inside Telegram there is no notification button, because the reminder arrives as
a message there.

### This browser cannot show notifications

On an iPhone or iPad, only an app on the Home Screen can show them.
[Add it](features.md#on-the-home-screen), open it from its icon and turn
notifications on there. On other devices, open the app over HTTPS in a current
browser, outside a private window.

### Notifications are blocked

You, or the browser, once answered no. Allow notifications for this site in the
browser's site settings and, on a phone, for the browser or the installed app
in the system settings. Then turn them on in the app again.

### The test notification could not be sent

Turn notifications off and on again, which registers the device anew. If it
still fails, look for `test notification failed` in the log: its `error` says
why. The server has to reach the browser maker's push service on the internet,
so a firewall that blocks outgoing connections causes this.

### The test was sent but nothing appears

The push service accepted it, so the device is holding it back. Check for a
focus or do-not-disturb mode, a battery saver, and whether notifications are
allowed for this browser in the system settings.

### The test arrives but the daily reminder does not

- **Receive daily reminder** is off, or was not saved.
- The time has not come yet in the time zone set on that page.
- Nothing is due. Then no reminder is sent that day.

The admin can see each account's state on the admin page and send its reminder
by hand.

## Studying

### No recording for this line and no voice on this device to read it

There is no clip for the line, so the app asked the browser to read it, and the
device has no Japanese voice. Install one in the system's language or
text-to-speech settings, then reopen the browser. An
[audio folder](data-pack.md#audio-folder) gives everyone the same recordings.

If you have an audio folder and still see this, search the log for `audio`. The
lines there name a folder the server cannot open, or the clips that are missing.

### The data pack has no sentences for this point yet

The grammar points come with the app, but their example sentences come from a
[Data Pack](data-pack.md#building-an-open-data-pack). Without one you can read
the points and not practise them.

### Textbook files on the server do not show up

Files in `NIHONGO_COURSES_DIR` are imported when the server starts, for one
account. The log says what happened:

| Log line | What to do |
|---|---|
| `course import skipped` | Set `NIHONGO_COURSES_USER_ID` or `ADMIN_USER_ID` to the account that owns the books. |
| `course import failed` | The folder cannot be read. In a container, check that it is under `volumes`. |
| `course file skipped` | Correct what `reason` names. The [file formats](courses.md#file-formats) show what is expected. |
| `imported courses` | It worked, for the account in `user_id`. Sign in with that one. |

No such line means that `NIHONGO_COURSES_DIR` is not set. After a change, run
`docker compose up -d --force-recreate` to import again.

### There are no AI features

They appear only when all of these are true:

- The server has a `GEMINI_API_KEY`.
- You are signed in, not a guest.
- Your account is the admin, or is in `ALLOWED_USER_IDS`, or was approved and
  given AI on the admin page.
- The admin has not turned AI off for your account.

A server with only `LOCAL_USER_ID` needs that number in `ADMIN_USER_ID` or
`ALLOWED_USER_IDS` too.

### Could not access microphone

Browsers give the microphone only to pages on HTTPS or `localhost`. There, allow
it in the browser's site settings, and in the system settings on a phone.

## The server

### The server does not start

`docker compose ps` shows it restarting. The last line of the log says why:

| Log line starts with | What to do |
|---|---|
| `WEB_APP_URL is required` | Set `WEB_APP_URL` to the public address with `/ui/`, or remove `BOT_TOKEN` if you do not use Telegram. |
| `join requests need` | Set what the line names. [All three settings](self-hosting.md#let-people-ask-to-join) go together. |
| `load data pack` | The folder in `NIHONGO_DATA_DIR` is missing or a file in it is wrong. In a container, check that it is under `volumes`. |
| `open progress database` | The folder of `DB_PATH` cannot be created or written to. Check who owns `data/`. |

### There is no Admin link

Only the account in `ADMIN_USER_ID` sees it, so you may be signed in with
another one. Run `sign-in-code` for the admin's account. If the log says
`ignoring invalid ADMIN_USER_ID`, the setting holds something other than a
number.
