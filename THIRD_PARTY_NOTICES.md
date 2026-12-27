# Third-Party Notices

nihon-go-fsrs ships only original source code, built-in beginner vocabulary
(`internal/domain/starter_words.go`), built-in beginner kanji
(`internal/domain/starter_kanji.go`), on'yomi rules with the Japanese, Mandarin
and Taiwanese readings they are asked with, written for this project and only
checked against dictionaries (`internal/domain/onyomi.go`,
`internal/domain/onyomi_kanji.go`), graded N5 reading passages
(`internal/service/reading/graded.go`), N5 grammar explanations written for
this project without a textbook or website as reference
(`internal/domain/starter_grammar.go`; their example sentences come only from a
generated data pack), and open-source software dependencies.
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
- **Optional Open Data Pack Sources (`cmd/pack-jmdict` / `task pack-open`, downloaded at user runtime only)**
  Generated data packs under `--data-dir` remain separate from the MIT-licensed
  application code and emit a local `ATTRIBUTION.md` file covering their
  upstream open-data licenses:
  - **EDRDG JMdict** (`JMdict_e.gz`) — [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) (Electronic Dictionary Research and Development Group)
  - **EDRDG KANJIDIC2** (`kanjidic2.xml.gz`, for `kanji.json`) — [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) ([KANJIDIC Project](https://www.edrdg.org/wiki/index.php/KANJIDIC_Project)); only the character, Japanese readings, English meanings, stroke count and JLPT level are used, not fields from other contributors such as SKIP codes
  - **Tatoeba Corpus & Links** (`jpn_sentences.tsv.bz2`, `eng_sentences.tsv.bz2`, `cmn_sentences.tsv.bz2`, `links.tar.bz2`, and the `*_sentences_detailed.tsv.bz2` exports for the grammar examples) — [CC BY 2.0 FR](https://creativecommons.org/licenses/by/2.0/fr/). `grammar-examples.json` records each grammar example's Tatoeba sentence number, contributor and licence, and those of its English and Chinese translations, and `ATTRIBUTION.md` lists them, so any sentence can be credited or removed on its own
  - **open-anki-jlpt-decks** (`n5.csv`–`n1.csv`) — MIT repository packaging Jonathan Waller's [tanos.co.uk/jlpt](https://www.tanos.co.uk/jlpt/) lists (**CC-BY**)

## Color Palette

- **Flexoki (`https://stephango.com/flexoki`)** — MIT License, Copyright (c) 2023
  Steph Ango. The app, its sign-in page and the website use its color values.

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
