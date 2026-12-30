# nihon-go-fsrs documentation

The pages under the first four headings are published
[on the website](https://omegaatt36.github.io/nihon-go-fsrs/docs/), in English and
[Traditional Chinese](https://omegaatt36.github.io/nihon-go-fsrs/zh-TW/docs/). They are
written here: English in this folder, Traditional Chinese in [zh-TW/](zh-TW).
The pages for contributors are only here, in English.

## Start here

- [Getting started](getting-started.md): run it locally from the container
  image or from source.
- [Your first day](first-day.md): one short first session with a new account,
  with pictures and what to expect after each step.
- [Troubleshooting](troubleshooting.md): what to do about the messages in the
  app and in the server's log.

## Learning with the app

- [Features](features.md): a tour of the app, with a line on each part.
- [Daily plan](daily-plan.md): short sessions, following a textbook, and going on
  after a break.
- [Drills](drills.md): what each one asks, their settings, and the audio.
- [Reading and shadowing](reading.md): the passages, looking words up, and
  repeating sentences aloud.
- [Progress and mistakes](progress.md): stats, milestones and the mistakes
  notebook.
- [AI practice](ai.md): role-play, voice chat, pronunciation and explanations.
- [AI assistants](agents.md): let Claude, ChatGPT and coding tools read a
  learner's progress and suggest sentence cards.
- [How practice is counted](rules.md): the exact numbers behind the drills, the
  plan and the stats.

## Running a server

- [Self-hosting](self-hosting.md): Docker Compose, HTTPS, sign-in, the admin
  account, reminders, upgrades and backups.
- [Configuration](configuration.md): every flag and environment variable.
- [Security](security.md): what the server protects against, what is left to you,
  and the log lines tools like CrowdSec can act on.
- [Privacy and data flow](privacy.md): what the server stores and what leaves it.

## Adding your own content

- [Textbook courses](courses.md): import your own textbook. The format has a
  [JSON Schema](schema/course.schema.json).
- [Data Packs](data-pack.md): pack files, building a pack from open data or
  your own decks, and audio.
- [Make your own app](own-app.md): build an app for another language on the same
  scheduler, storage and pages, with a small Spanish one as the example.

## Contributing

- [CONTRIBUTING.md](../CONTRIBUTING.md): setup and the checks a pull request
  must pass.
- [Architecture](architecture.md): packages, scheduling, storage, and the line
  between the reusable core and the Japanese parts.
- [Upstream plan](upstream.md): the order in which the reusable core moves out,
  with an English downstream in mind.
- [English prototype](english-prototype.md): the second study app that tests
  that plan.
- [Translation](translation.md): interface strings, the Chinese documentation and
  adding a language.
- [Releasing](releasing.md): how versions and container images are published.
- [Website](website.md): how the introduction and these pages reach GitHub Pages.
- [Frontend design system](../frontend/DESIGN.md).

## Keeping these pages true

Tests hold parts of these pages to the code, in both languages. `go test ./cmd/...`
checks that [Configuration](configuration.md) lists every flag with its
environment variables, aliases and default, and that the setup examples set only
what the server reads. `go test ./jpcourse` imports every
JSON and CSV example in [Textbook courses](courses.md). `task example` checks that
[Make your own app](own-app.md) quotes the code of `examples/spanish`. `task site` checks that
the headings of [Troubleshooting](troubleshooting.md) still quote the interface
and the log, and that [Your first day](first-day.md) names buttons the app has. When you change behaviour that a page describes,
update the page in the same pull request, and its Chinese version as
[Translation](translation.md#documentation) describes. CI fails while a Chinese
section is behind its English one.
