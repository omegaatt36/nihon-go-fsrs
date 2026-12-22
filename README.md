# nihon-go-fsrs

A self-hosted Japanese study app for beginners. It schedules every drill with
[FSRS-6](https://github.com/open-spaced-repetition/go-fsrs), runs as a Telegram
Mini App or a plain local web app, and ships as one static Go binary with the
web frontend embedded and a single SQLite file for progress.

[Website](https://omegaatt36.github.io/nihon-go-fsrs/) ·
[繁體中文網站](https://omegaatt36.github.io/nihon-go-fsrs/zh-TW/)

## Why

Most beginners already follow a textbook. nihon-go-fsrs is built around a loop
that keeps that textbook at the centre:

1. **Your textbook.** Import your own lesson word lists, example sentences and
   dialogues as JSON, CSV or TSV. The home page then follows your current
   lesson, and each dialogue can be shadowed line by line.
2. **FSRS drills.** The lesson's words, sentences, word order and grammar are
   drilled and scheduled with FSRS, alongside kana, vocabulary, kanji and
   conjugation drills.
3. **Role-play kept to what you know.** With a Gemini API key, a short
   role-play partner keeps to the words of the lessons you have reached, and
   can replay the current lesson's dialogue with you.
4. **Corrections become cards.** A correction from role-play or voice chat can
   be saved to a mistakes notebook, and it comes back in the sentence drill.

It is also meant to be yours to run:

- **Self-hosted.** One binary or container and one SQLite file. Nothing is
  hosted for you.
- **Bring your own key.** Every AI feature is off unless you set your own
  Gemini API key, and each one has a per-learner daily cap.
- **No analytics.** The app has no analytics or tracking code.
  [Privacy and data flow](docs/privacy.md) lists what does leave the server.
- **Your content stays yours.** Textbook files, personal decks and audio are
  loaded at runtime from your own folders and never belong in this repository.

## Features

<p>
  <img src="docs/screenshots/home.png" width="200" alt="Home page with today's plan: a five-question practice and shadowing">
  <img src="docs/screenshots/drill.png" width="200" alt="Vocabulary drill showing the correct answer with furigana after a skipped question">
  <img src="docs/screenshots/summary.png" width="200" alt="Round summary that leads to the next step of today's plan">
  <img src="docs/screenshots/reading.png" width="200" alt="Graded reading passage with furigana">
</p>

These come from a fresh install with only the built-in content, taken by
`task screenshots`.

- Drills for kana, vocabulary, kanji, verb and adjective conjugation, numbers
  and counters, particles, sentence cloze, N5 grammar, and your textbook's
  sentences and word order, with multiple choice, typed and handwritten answers.
- A daily plan behind one main button. With a textbook it follows the current
  lesson and shows what that lesson already lets you do.
- A JLPT-style N5 mock test.
- Graded reading with furigana, and shadowing whose recordings never leave
  the device.
- Optional Gemini features: reading questions, pronunciation feedback,
  wrong-answer explanations, memory aids for weak words, role-play, and Live
  voice chat whose answers can be written back to the schedule.
- Recorded audio for kana, words, sentences, reading and your textbook from
  an audio folder you supply, which you can generate locally with
  [VOICEVOX Nemo](docs/data-pack.md#generating-an-audio-pack-with-voicevox-nemo);
  otherwise the browser's own Japanese voice.
- English and Traditional Chinese interface.

Out of the box it has the kana tables, about 200 beginner words, about 100 N5
kanji, 34 N5 grammar points and 12 original graded passages. An optional
[Data Pack](docs/data-pack.md) built from open data such as JMdict and Tatoeba
adds N5 to N1 vocabulary and the sentence drills.

## Quick start

Run the published container image with one local account:

```sh
docker run --rm -p 127.0.0.1:7003:7003 \
  -e LOCAL_USER_ID=1 -e DB_PATH=/data/nihon-go.db -e TZ=Asia/Tokyo \
  -v nihon-go-data:/data \
  ghcr.io/omegaatt36/nihon-go-fsrs:latest
```

Open <http://localhost:7003/ui/>. `LOCAL_USER_ID` signs in anyone who can
reach the port, so keep the port bound to `127.0.0.1`.

To build from source, or to run it with Telegram, see
[Getting started](docs/getting-started.md) and [Self-hosting](docs/self-hosting.md).

## Documentation

| Guide | What it covers |
|---|---|
| [Getting started](docs/getting-started.md) | Run it locally from the image or from source |
| [Self-hosting](docs/self-hosting.md) | Sign-in modes, Telegram, HTTPS, storage and backups |
| [Configuration](docs/configuration.md) | Every flag and environment variable |
| [Features](docs/features.md) | Drills, the daily plan, reading and the AI features |
| [Textbook courses](docs/courses.md) | The course import format, with a JSON Schema |
| [Data Packs](docs/data-pack.md) | Pack files, building open or personal packs, audio |
| [Privacy and data flow](docs/privacy.md) | What is stored and what leaves the server |
| [Architecture](docs/architecture.md) | Packages, scheduling, storage, and the planned upstream split |
| [Translation](docs/translation.md) | Weblate and interface strings |
| [Website](docs/website.md) | The introduction page on GitHub Pages |
| [Releasing](docs/releasing.md) | How versions and container images are published |

Contributions are welcome; read [CONTRIBUTING.md](CONTRIBUTING.md) first.
Security problems go through [SECURITY.md](SECURITY.md).

## License

The application source is MIT, see [LICENSE](LICENSE). Credits for bundled
content and open data are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md),
and a generated Data Pack carries its own `ATTRIBUTION.md`.
