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
generated data pack), an English course for work written for this project
(`cmd/english-web/courses/work-english.json`; only its IPA comes from the
dictionary below), an English-Chinese dictionary made from open data
(`cmd/english-web/dictionary`, from the three sources below), and open-source software dependencies.
No third-party decks, copyrighted textbooks, or pre-generated audio clips are
redistributed in this repository.

## Content & Dictionary Data

- **Kagome IPA Dictionary (`github.com/ikawaha/kagome-dict/ipa`)**
  Embedded morphological dictionary derived from MeCab-IPADIC (ICOT / NAIST IPA
  Dictionary License), redistributed as part of Go dependencies to tokenize
  reading passages and particle drills on the server.
- **CMU Pronouncing Dictionary (`https://github.com/cmusphinx/cmudict`)**
  The IPA in `cmd/english-web/courses/work-english.json` and
  `cmd/english-web/dictionary/words.tsv` is converted from it.
  BSD-2-Clause License:

  > Copyright (C) 1993-2015 Carnegie Mellon University. All rights reserved.
  >
  > Redistribution and use in source and binary forms, with or without
  > modification, are permitted provided that the following conditions
  > are met:
  >
  > 1. Redistributions of source code must retain the above copyright
  >    notice, this list of conditions and the following disclaimer.
  >    The contents of this file are deemed to be source code.
  >
  > 2. Redistributions in binary form must reproduce the above copyright
  >    notice, this list of conditions and the following disclaimer in
  >    the documentation and/or other materials provided with the
  >    distribution.
  >
  > THIS SOFTWARE IS PROVIDED BY CARNEGIE MELLON UNIVERSITY ``AS IS'' AND
  > ANY EXPRESSED OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO,
  > THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR
  > PURPOSE ARE DISCLAIMED.  IN NO EVENT SHALL CARNEGIE MELLON UNIVERSITY
  > NOR ITS EMPLOYEES BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
  > SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
  > LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
  > DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
  > THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
  > (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
  > OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

- **Chinese Open Wordnet 1.1 (`https://github.com/bond-lab/cow`) and Princeton WordNet 3.0 (`https://wordnet.princeton.edu/`)**
  The Chinese meanings in `cmd/english-web/dictionary/words.tsv` come from the
  first, matched to English words through the second, converted to Traditional
  Chinese with Taiwan wording and shortened. The irregular forms in
  `irregular.tsv` next to it come from the second. Both allow use, changes and
  copies with their notice:

  > Copyright: 2013, 2014 Francis Bond, Shan Wang
  >            2015-2022 Francis Bond, Luís Morgado da Costa
  >            2023-2026 Francis Bond
  >
  > Chinese Open WordNet
  >
  > This software and database is being provided to you, the LICENSEE
  > under the following license.  By obtaining, using and/or copying this
  > software and database, you agree that you have read, understood, and
  > will comply with these terms and conditions:
  >
  >   Permission to use, copy, modify and distribute this software and
  >   database and its documentation for any purpose and without fee or
  >   royalty is hereby granted, provided that you agree to comply with
  >   the following copyright notice and statements, including the
  >   disclaimer, and that the same appear on ALL copies of the software,
  >   database and documentation, including modifications that you make
  >   for internal use or for distribution.
  >
  > Chinese Open Wordnet Copyright 2013,2014 by Francis Bond and Shan
  > Wang; 2015-2022 by Francis Bond and Luís Morgado da Costa; 2023-2026
  > by Francis Bond.  All rights reserved.
  >
  > THIS SOFTWARE AND DATABASE IS PROVIDED "AS IS" AND WE MAKE NO
  > REPRESENTATIONS OR WARRANTIES, EXPRESS OR IMPLIED.  BY WAY OF EXAMPLE,
  > BUT NOT LIMITATION, WE MAKE NO REPRESENTATIONS OR WARRANTIES OF
  > MERCHANTABILITY OR FITNESS FOR ANY PARTICULAR PURPOSE OR THAT THE USE
  > OF THE LICENSED SOFTWARE, DATABASE OR DOCUMENTATION WILL NOT INFRINGE
  > ANY THIRD PARTY PATENTS, COPYRIGHTS, TRADEMARKS OR OTHER RIGHTS.
  >
  > Title to copyright in this software, database and any associated
  > documentation shall at all times remain with the copyright holders and
  > LICENSEE agrees to preserve same.

  > WordNet Release 3.0
  >
  > This software and database is being provided to you, the LICENSEE, by
  > Princeton University under the following license.  By obtaining, using
  > and/or copying this software and database, you agree that you have
  > read, understood, and will comply with these terms and conditions.:
  >
  > Permission to use, copy, modify and distribute this software and
  > database and its documentation for any purpose and without fee or
  > royalty is hereby granted, provided that you agree to comply with
  > the following copyright notice and statements, including the disclaimer,
  > and that the same appear on ALL copies of the software, database and
  > documentation, including modifications that you make for internal
  > use or for distribution.
  >
  > WordNet 3.0 Copyright 2006 by Princeton University.  All rights reserved.
  >
  > THIS SOFTWARE AND DATABASE IS PROVIDED "AS IS" AND PRINCETON
  > UNIVERSITY MAKES NO REPRESENTATIONS OR WARRANTIES, EXPRESS OR
  > IMPLIED.  BY WAY OF EXAMPLE, BUT NOT LIMITATION, PRINCETON
  > UNIVERSITY MAKES NO REPRESENTATIONS OR WARRANTIES OF MERCHANT-
  > ABILITY OR FITNESS FOR ANY PARTICULAR PURPOSE OR THAT THE USE
  > OF THE LICENSED SOFTWARE, DATABASE OR DOCUMENTATION WILL NOT
  > INFRINGE ANY THIRD PARTY PATENTS, COPYRIGHTS, TRADEMARKS OR
  > OTHER RIGHTS.
  >
  > The name of Princeton University or Princeton may not be used in
  > advertising or publicity pertaining to distribution of the software
  > and/or database.  Title to copyright in this software, database and
  > any associated documentation shall at all times remain with
  > Princeton University and LICENSEE agrees to preserve same.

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
