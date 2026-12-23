# nihon-go-fsrs

A self-hosted Japanese study app for beginners. It schedules every drill with
[FSRS-6](https://github.com/open-spaced-repetition/go-fsrs), runs in a browser
or installed on a phone, with Telegram as an option, and ships as one static Go
binary with the web frontend embedded and a single SQLite file for progress.

**[Website and documentation](https://omegaatt36.github.io/nihon-go-fsrs/)** ·
**[繁體中文網站與文件](https://omegaatt36.github.io/nihon-go-fsrs/zh-TW/)**

<p>
  <img src="docs/screenshots/home.png" width="200" alt="Home page with today's plan: a five-question practice and shadowing">
  <img src="docs/screenshots/drill.png" width="200" alt="Vocabulary drill showing the correct answer with furigana after a skipped question">
  <img src="docs/screenshots/summary.png" width="200" alt="Round summary that leads to the next step of today's plan">
  <img src="docs/screenshots/reading.png" width="200" alt="Graded reading passage with furigana">
</p>

- **Follows your textbook.** Import your own lessons as JSON, CSV or TSV, and the
  home page and the drills keep to the lesson you are on.
- **Asks just before you forget.** Every word, sentence, kanji and grammar point is
  an FSRS card of its own.
- **Works before you add anything.** Kana, about 200 beginner words, about 100 N5
  kanji and 12 graded passages are built in. A Data Pack built from open data adds
  N5 to N1 vocabulary and more drills.
- **AI only with your own key.** Role-play, voice chat and explanations need your
  Gemini API key and have daily caps.
- **Yours to run.** One binary or container and one SQLite file, with no analytics.
  Textbooks, decks and audio stay in your own folders and never belong in this
  repository.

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

To build it from source, see
[Getting started](https://omegaatt36.github.io/nihon-go-fsrs/docs/getting-started/).
For signing in from a phone, reminders, HTTPS, Telegram and backups, see
[Self-hosting](https://omegaatt36.github.io/nihon-go-fsrs/docs/self-hosting/).

## Documentation

Everything about running and using the app is
[on the website](https://omegaatt36.github.io/nihon-go-fsrs/docs/), in English and
[Traditional Chinese](https://omegaatt36.github.io/nihon-go-fsrs/zh-TW/docs/).
The pages are written in [docs/](docs/README.md), next to the ones for
contributors, such as the [architecture](docs/architecture.md).

Contributions are welcome; read [CONTRIBUTING.md](CONTRIBUTING.md) first.
Security problems go through [SECURITY.md](SECURITY.md).

## License

The application source is MIT, see [LICENSE](LICENSE). Credits for bundled
content and open data are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md),
and a generated Data Pack carries its own `ATTRIBUTION.md`.
