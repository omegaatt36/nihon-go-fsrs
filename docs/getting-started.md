# Getting started

This page runs nihon-go-fsrs on your own computer with one local account. For a
server that other people reach, continue with [Self-hosting](self-hosting.md).

## Run the container image

Each published release has a multi-platform image (`linux/amd64` and
`linux/arm64`) at `ghcr.io/omegaatt36/nihon-go-fsrs`. It holds the `cmd/bot`
binary, which runs the web app alone when no Telegram bot token is set.

```sh
docker run --rm -p 127.0.0.1:7003:7003 \
  -e LOCAL_USER_ID=1 -e DB_PATH=/data/nihon-go.db -e TZ=Asia/Tokyo \
  -v nihon-go-data:/data \
  ghcr.io/omegaatt36/nihon-go-fsrs:latest
```

Open <http://localhost:7003/ui/> and start learning. [Your first day](first-day.md)
walks through the first session.

- `DB_PATH` puts the progress database on the volume. The default,
  `./tmp/nihon-go.db`, is inside the container and is lost with it.
- `LOCAL_USER_ID` signs **anyone who can reach the port** into that account.
  Keep the port bound to `127.0.0.1`, or put your own sign-in in front.
- Use `localhost`, not a LAN address. The session cookie is marked `Secure`,
  which browsers accept only over HTTPS or on localhost.
- `TZ` sets the day boundary for learners whose browser has not reported a
  time zone yet. Each learner's own zone is picked up at sign-in.

To add a [Data Pack](data-pack.md), audio clips or [textbook files](courses.md),
mount those folders too and point `NIHONGO_DATA_DIR`, `NIHONGO_AUDIO_DIR` and
`NIHONGO_COURSES_DIR` at them.

## Build from source

You need Go (the version in `go.mod`), Node.js 22 or later with npm (CI uses
26), and [go-task](https://taskfile.dev/). Node.js is needed only to build the
frontend; the binaries embed it.

```sh
task build    # builds the frontend, then build/web and build/bot
mkdir -p tmp
BOT_TOKEN= TZ=Asia/Tokyo ./build/bot \
  --local-user-id=1 --ui-listen=127.0.0.1:7003 --db-path=./tmp/nihon-go.db
```

Then open <http://localhost:7003/ui/>.

## Development server

For working on the code, `task run-web` builds the frontend and starts
`cmd/web` in dev mode on port 7003. It prints a one-time sign-in code in the
terminal; type `otp` there for another one. No Telegram bot is needed.

```sh
task run-web
task run-web -- --data-dir=./tmp/open-pack   # with a Data Pack
task run-web-clean                           # start again with an empty database
```

[CONTRIBUTING.md](../CONTRIBUTING.md) lists the checks a pull request has to pass.

## What you get out of the box

With no extra files the app serves:

- the kana tables, with handwriting practice and browser speech synthesis;
- about 350 beginner words and about 100 N5 kanji written for this project;
- verb and adjective conjugation over those words, and numbers and counters;
- 34 N5 grammar points (they need a Data Pack's example sentences to be drilled);
- 12 original graded reading passages, and the Global Voices 日本語 feed;
- a JLPT-style mock test built from what is loaded;
- your own textbook courses, once you import them.

Particle and sentence cloze drills, the N1 to N4 vocabulary and the grammar
examples come from a Data Pack. [Data Packs](data-pack.md) shows how to build
one from open data with `task pack-open`.

## Next steps

- [Import a textbook](courses.md) so the home page follows your lesson.
- [Turn on AI features](features.md#ai-features) with your own Gemini API key.
- [Put it on a server](self-hosting.md) to use it on your phone, or with others.
- [Look up a message](troubleshooting.md) when something does not work.
