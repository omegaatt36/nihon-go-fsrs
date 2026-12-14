# Third-Party Notices

nihon-go-fsrs ships only original source code, built-in beginner vocabulary
(`internal/domain/starter_words.go`), graded N5 reading passages
(`internal/service/reading/graded.go`), and open-source software dependencies.
No third-party decks, copyrighted textbooks, or pre-generated audio clips are
redistributed in this repository.

## Content & Dictionary Data

- **Kagome IPA Dictionary (`github.com/ikawaha/kagome-dict/ipa`)**
  Embedded morphological dictionary derived from MeCab-IPADIC (ICOT / NAIST IPA
  Dictionary License), redistributed as part of Go dependencies to tokenize
  reading passages and particle drills on the server.
- **Global Voices 日本語 (`https://jp.globalvoices.org/`)**
  Live RSS feed fetched at runtime in the reading tab. Articles remain the
  property of Global Voices and their respective authors/translators, licensed
  under [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/). The reader
  preserves source links, author/translator credits, and license attribution.
- **VOICEVOX Audio (optional user-generated clips)**
  If you run `task gen-kana-audio` locally to synthesize 五十音 `.mp3` clips with
  VOICEVOX ENGINE, you are responsible for complying with VOICEVOX and the chosen
  character library's terms of use—including displaying voice credit (for the
  default style `--speaker=2`, e.g., `VOICEVOX:四国めたん`) if you distribute or
  publicly host generated audio.

## Core Go Dependencies (see `go.mod`)

- `github.com/open-spaced-repetition/go-fsrs/v4` — MIT License
- `github.com/ikawaha/kagome/v2` & `github.com/ikawaha/kagome-dict/ipa` — MIT / IPA Dictionary License
- `github.com/longbridgeapp/opencc` — Apache-2.0 License
- `github.com/urfave/cli/v3` — MIT License
- `gopkg.in/telebot.v4` — MIT License
- `modernc.org/sqlite` — BSD-3-Clause License

## Frontend Build Tooling (see `frontend/package.json`)

- `svelte`, `@sveltejs/kit`, `@sveltejs/adapter-static`, `@sveltejs/vite-plugin-svelte`, `svelte-check` — MIT License
- `vite` — MIT License
- `typescript` / `@typescript/native` — Apache-2.0 License
