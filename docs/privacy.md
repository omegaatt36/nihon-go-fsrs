# Privacy and data flow

nihon-go-fsrs has no analytics, telemetry or tracking code. This page lists
what the server stores and every connection that leaves it or the learner's
browser, so whoever runs a server can tell learners what happens to their
data.

## What the server stores

Everything is in the one SQLite file at `DB_PATH`:

- each learner's FSRS cards, answers and daily activity, and for 90 days the
  wrong answers they gave, which the mistakes notebook uses to coach recurring mistakes;
- for each kanji guessed in the on'yomi drill, whether the first guess was right and
  whether the rule had been taught;
- app settings and preferences, the daily new-card limit, time zone and reminder settings;
- imported textbook courses, end-of-lesson check results and saved role-play and voice-chat corrections;
- texts a learner pasted or imported to read or had the AI write, until they delete them;
- weak or known word marks and saved memory aids;
- AI usage counters per day;
- for each signed-in device, a hash of its session cookie, the browser and
  system it named (such as "Chrome · Android"), and when it signed in and last
  opened the app;
- for each Google or other outside account a learner linked, its identifier and
  email address there, until the learner removes the link;
- for each person who [asked to join](self-hosting.md#let-people-ask-to-join),
  their identifier and email address at the provider and when they asked, for 14
  days or until the admin decides, and for 30 days after the admin declined;
- for each account the admin approved, limited or suspended, those decisions;
- for a year, what the admin decided and when, with the account or the email
  address it was about;
- for each device with notifications on, the address and keys its browser gave
  for them, until they are turned off or the device signs out;
- hashes of the tokens AI assistants use, with their names, scope, the app's
  host and when they were created and last used;
- sentence cards an AI assistant suggested, with the assistant's name, until
  the learner adds or dismisses them;
- Live voice-chat sessions: the instruction the coach ran with and the text
  transcript the browser reports. The admin account can read recent ones.

Everything a guest stores is deleted 7 days after their last answer. Sessions
are kept in the database only as long as they are valid. Sign-in codes are kept there as
hashes, at most one for each learner, until they are used or replaced.

The log on standard output has one line for each failed sign-in, exceeded limit
and request to join, with the client's IP address but no name, email address,
account or code. How long those lines are kept is up to whatever collects them.
See [Security](security.md#the-security-log).

## What leaves the server or the browser

| Connection | When | What is sent |
|---|---|---|
| `telegram.org` | Telegram opens the app | The browser loads Telegram's Mini App script. Opened in a browser, the app never contacts Telegram. |
| Telegram Bot API | `BOT_TOKEN` is set | Bot replies, sign-in codes and reminders to learners who use the bot. |
| Google, or the provider in `OIDC_ISSUER` | `OIDC_CLIENT_ID` is set and someone links that account, signs in with it or asks to join with it | The browser opens the provider's sign-in page, so the provider learns that the person uses this server. The server receives the account's identifier and email address, and no access to anything else in it. |
| The browser maker's push service, such as Google, Apple or Mozilla | A learner turned on notifications on a device | The reminder, encrypted so that only that browser can read it, and the server's public address. The service sees when a notification is sent and to which device. |
| Reading feeds | A learner opens a feed | The server fetches Global Voices 日本語 and any feeds in `reading-sources.json`. No learner data is sent. |
| Gemini API (Google) | `GEMINI_API_KEY` is set and a learner uses an AI feature | The text of that request: a reading question and its sentence, a missed drill answer, a weak word, up to 300 mastered words for a story, role-play lines (with the lesson's dialogue for the dialogue scene), or a Live transcript for review. A pronunciation check sends the recorded audio. |
| Gemini Live (Google) | A learner starts Live voice chat | The browser streams microphone audio straight to Google with a short-lived token minted by the server; the API key never reaches the browser. |
| AI assistants | A learner connects one on the **AI assistants** page | What the assistant asks for through `/mcp`: due counts, streak, daily answer counts, textbook and lesson titles with word counts, and the learner's weakest items. An assistant allowed to suggest cards also sends the sentences it suggests. The company behind the assistant receives it under its own terms. When an app signs in, the server also fetches its client metadata document, and the public keys of an app that signs its requests, from the app's host. |
| Browser speech synthesis | A clip is missing | Handled by the browser and the operating system. Some browsers use an online voice service. |

Shadowing recordings stay in the browser and are discarded when the learner
leaves the sentence. Only the self-rating and the sentence identifier are sent
to the server.

Google's terms for the Gemini API apply to what is sent there, including
whether it may be used to improve their models. That depends on the account
and plan behind your API key, so check it before turning the AI features on
for other people.

## Content in this repository

The repository holds only original content and code, and lists the open data a
pack may use in [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md). Textbook
files, personal decks and audio are loaded at runtime from folders you own.
