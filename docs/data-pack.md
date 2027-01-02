# Data Packs

A Data Pack is a folder of optional JSON files that adds vocabulary, kanji,
sentence drills, grammar examples and reading feeds at start-up. Audio clips
live in a second folder. Neither is part of the binary or of this repository,
so you can run on open data, on your own decks, or on nothing at all.

```sh
./build/bot --data-dir=./tmp/open-pack --audio-dir=./tmp/audio ...
# or NIHONGO_DATA_DIR and NIHONGO_AUDIO_DIR
```

Each file is optional. A missing file is skipped, and the drills that need it
are left out of the app. A file that does not parse stops the start-up with
an error that names it. The app's **About and data sources** page lists the
files it loaded and shows the pack's `ATTRIBUTION.md`, so keep that file next
to any pack you serve.

## Pack files

Files without JSON tags use Go field names as keys. `Level` is one of `N5`
to `N1`.

| File | Shape | Purpose |
|---|---|---|
| `words.json` | Array of words: `Kanji`, `Kana`, `Romaji`, `Simple`, `SimpleEN`, `English`, `ExampleJP`, `ExampleEN`, `Audio`, `Level`, `Alts`, `Pitch`, `FalseFriend`, `FalseFriendEN` | Vocabulary, merged with the built-in words. On the same `Kanji` and `Kana`, the pack wins. |
| `kanji.json` | Array of kanji: `Char`, `On`, `Kun`, `Meaning`, `MeaningEN`, `Strokes`, `Level`, and optional `Pinyin` (tone marks or tone numbers) | Kanji drill pool, ahead of the built-in kanji. An entry without a gloss, level or pinyin keeps the built-in one. |
| `particles.json` | Array: `Key`, `Level`, `Prefix`, `Answer`, `Suffix`, `Translation` | Particle drill. `Key` is the source word's `Kanji` and `Kana` joined by a tab. |
| `cloze.json` | Array: `Key`, `Level`, `Prefix`, `Answer`, `Suffix`, `KanjiBlank`, `Translation` | Sentence cloze drill. `KanjiBlank` says whether `Answer` is the kanji spelling. |
| `kana-audio.json` | Object from hiragana to an mp3 file name, such as `{"あ": "a.mp3"}` | Kana clips, read from `kana/` in the audio folder |
| `grammar-examples.json` | Array of `{ "key", "examples": [...] }` | Example sentences for the built-in N5 grammar points. Each sentence has `ja`, `en`, `zh`, `source`, `license`, `id`, `author` and the translations' `en_id`, `en_author`, `zh_id`, `zh_author`, so it can be credited or removed. |
| `grammar/*.json` | `{ "book", "points": [...] }` | Grammar rules for an imported textbook. See [below](#grammar-rules). |
| `reading-sources.json` | Array: `ID`, `Name`, `URL`, `FeedURL`, `License`, `Notice`, `AutoRuby` | Extra RSS feeds for the reader. Both URLs must be `https://`. The built-in `n5` and `globalvoices` IDs cannot be reused. |
| `ATTRIBUTION.md` | Markdown, up to 64 KiB | Credits shown on the About page |

### Words

```json
[
  {
    "Kanji": "歩く", "Kana": "あるく", "Romaji": "aruku",
    "Simple": "[v5] 走路", "English": "to walk",
    "ExampleJP": "駅[えき]まで 歩[ある]く。", "ExampleEN": "走路到車站。",
    "Audio": "", "Level": "N5", "Pitch": [2]
  }
]
```

- `Simple` is the short gloss shown in drills. A part-of-speech tag in square
  brackets at its start decides the conjugation drills: verbs with `v1`, `v5`,
  `vk`, `vs-i`, `動1`, `動2`, `自動` or `他動`; い-adjectives with `i-adj` or
  `イ形`; な-adjectives with `na-adj` or `ナ形`. An `English` gloss starting
  with `to ` also marks a verb.
- `SimpleEN` is optional: an English `Simple` for a pack whose `Simple` is in
  another language. The English interface shows it in place of `Simple`, which
  alone still decides the conjugation drills.
- `ExampleJP` writes furigana as `漢字[かんじ]`, and `ExampleEN` is its
  translation, in whatever language the pack uses.
- `Audio` is an mp3 file name in the audio folder.
- `Alts` lists other accepted spellings of `Kanji`. `Pitch` lists accent
  numbers: `0` is flat, `n` falls after the n-th mora.
- `FalseFriend` is optional: a note, in the pack's language, that `Kanji`
  means something else in Chinese, such as `"中文的「手紙」是衛生紙；日文的手紙是信。"`.
  `FalseFriendEN` is the same note in English. The app has notes for about
  twenty common N5 and N4 false friends and fills them in for any word that
  leaves both fields empty.
- Kanji `Kun` readings use KANJIDIC2 notation: `た.べる` shows as `た（べる）`.

### Grammar rules

A file in `grammar/` holds rules for one textbook. Its `book` must match the
imported course's title, spaces ignored, or the rules stay unused. Such rules
are usually written against your own textbook, so keep them with your course
files and out of this repository.

```json
{
  "book": "My Japanese Notes",
  "points": [
    {
      "key": "notes-topic-wa",
      "lesson": 1,
      "title": "Topic は",
      "pattern": "N は N です",
      "note": "は marks what the sentence is about.",
      "blanks": ["^[^。]+?(は)"],
      "options": ["は", "が", "を", "に", "で"],
      "alike": [["は", "が"]]
    }
  ]
}
```

- `key` is the progress key; never change it once learners have used it.
- `blanks` are regular expressions. In a course example sentence, the first
  match's first group becomes the blank.
- `options` are the answers a blank chooses among, the right one included. A blank
  needs at least three wrong ones outside its `alike` group, or it is never asked.
- `option_sets` is for a point that blanks a different word in each sentence, such as
  `[["working", "work", "worked", "works"], ["testing", "test", "tested", "tests"]]`.
  A blank chooses among the set that holds it, and among `options` when none does.
  A point needs at least one of the two.
- `alike` groups forms a translation cannot tell apart; one is never used as a
  wrong option for another in the same group.
- A field with any other name is an error, and the server does not start with such
  a file. [Check the pack](#checking-a-pack) before you serve it.

### Checking a pack

This command loads a pack the way the server does, without starting it:

```sh
go run ./cmd/check-reading --data-dir=./tmp/open-pack
```

If it stops with `load data pack:`, the server would refuse the pack too, and the
rest of the line names the file and the reason. Without that line, the server
accepts the pack's JSON files. The command then fetches the reading feeds, so a
later message is about a feed. It does not look at the audio folder.

The [course editor](../tools/course-editor/README.md) cannot check a whole pack. Its
`--check --dir` is for a folder of course files with their grammar rules. It takes
the other JSON files of a pack for courses, so it reports errors even in a sound one.

## Audio folder

`--audio-dir` is served under `/ui/static/audio/`. Only `.mp3` files are
served; every other file in the folder, including `audio-manifest.json`,
returns 404. Without the folder no line has a clip, so the app uses browser
speech synthesis where it can. A clip that the manifest lists but the folder
lacks returns 404, and the line offers browser speech instead. Browser speech
reads a lone は or へ as the syllable (ha, he), not as the particle.

The folder works in one of two ways, and both can be used together:

- **Audio pack.** When the folder holds `audio-manifest.json`, the app looks up
  clips for kana, words, example sentences, graded reading sentences, counters,
  grammar examples and textbook words. Clips sit in `kana/`, `words/`,
  `examples/`, `reading/`, `counters/` and `grammar/` under file names derived
  from the text, and their URLs end in `?v=` and the first 8 hex digits of the
  clip's SHA-256, so browsers fetch a clip again only when its bytes change. A
  sentence clip whose recorded `text_sha256` no longer matches the sentence is
  ignored rather than played. `gen-open-audio` (below) writes this layout.
- **Named clips.** A word's `Audio` field in `words.json` and the file names in
  `kana-audio.json` (read from `kana/`) still work. When a manifest is present,
  a named clip that is missing from the folder falls back to the manifest.

A textbook word uses a pack word's clip only when both have the same spoken
kana, so a ます form never plays its dictionary form. When the folder holds
`ATTRIBUTION.audio.md`, the About page shows it with the clip count; the app
shows a notice there if a manifest has no attribution file. At start-up the app
checks the clips the pack names and logs any that are missing.

## Building an open-data pack

`task pack-open` downloads JMdict, KANJIDIC2, Tatoeba and the open JLPT word
lists, and writes `words.json`, `kanji.json`, `particles.json`, `cloze.json`,
`grammar-examples.json` and `ATTRIBUTION.md` into `./tmp/open-pack`.

```sh
task pack-open                    # English glosses
task pack-open -- --lang=zh-TW    # Traditional Chinese glosses where available
task run-web -- --data-dir=./tmp/open-pack
```

The generated data keeps its upstream licences (CC BY-SA 4.0 for JMdict and
KANJIDIC2, CC BY 2.0 FR for Tatoeba, CC BY for the JLPT lists), separate from
the MIT application code, and `ATTRIBUTION.md` credits them. Downloads are
cached in `./tmp/jmdict-cache`. KANJIDIC2 still uses the four-level JLPT lists
from before 2010, so its old level 2 maps to N2 and no kanji is tagged N3.

The **Open data pack** GitHub Actions workflow builds this pack in both
languages every Monday, and on demand, and checks it with
`TestOpenDataPackSmoke`. The pack is never committed or published. To check a
pack you built (the path must be absolute):

```sh
NIHONGO_SMOKE_DATA_DIR="$PWD/tmp/open-pack" \
  go test ./core/webapp -run '^TestOpenDataPackSmoke$' -count=1 -v
```

`NIHONGO_SMOKE_MIN_WORDS`, `_KANJI`, `_PARTICLES`, `_CLOZE` and `_GRAMMAR`
lower the expected counts for a smaller pack.

## Building a pack from your own Anki decks

These tools are for decks you own. Their output is yours to keep private.

```sh
# Words and de-duplicated mp3 clips from .apkg decks
task pack-anki -- --data-dir=./tmp/data-pack --audio-dir=./tmp/audio /path/to/*.apkg
# Particle and sentence cloze items mined from words.json
task gen-particles -- --data-dir=./tmp/data-pack
task gen-cloze -- --data-dir=./tmp/data-pack
task run-web -- --data-dir=./tmp/data-pack --audio-dir=./tmp/audio
```

`cmd/pack-anki` converts glosses to Traditional Chinese with OpenCC and names
clips by their content, so each clip is stored once.

## Generating an audio pack with VOICEVOX Nemo

`cmd/gen-open-audio` builds the manifest layout above from the built-in content,
an optional Data Pack and, if you choose, your own textbook files. It runs in
three steps and needs ffmpeg and ffprobe. `render` also needs a
[VOICEVOX Nemo](https://voicevox.hiroshiba.jp/nemo/) engine that you start
yourself; it expects one at `http://127.0.0.1:50121` and uses style 10005
unless told otherwise.

```sh
# 1. List what to synthesize into audio-plan.jsonl
task audio-plan -- --data-dir=./tmp/open-pack --scope=n5
# 2. Synthesize, normalize to -16 LUFS with true peak at most -1 dBTP, and write
#    audio-manifest.json, SHA256SUMS and ATTRIBUTION.audio.md
task audio-render-nemo -- --audio-dir=./tmp/open-audio --cache-dir=./tmp/audio-cache
# 3. Check the manifest, checksums, mp3 format and loudness offline
task audio-verify -- --audio-dir=./tmp/open-audio --data-dir=./tmp/open-pack
task run-web -- --data-dir=./tmp/open-pack --audio-dir=./tmp/open-audio
```

- `plan` filters by `--levels` (or `--scope`), `--kinds`, `--books` and
  `--lessons`, shares one clip between a pack word and a textbook word with the
  same spoken kana, and applies per-item pronunciation fixes from
  `--overrides`. `--dry-run` prints counts only.
- `render` keeps its build cache and failed items in `--cache-dir`, which must
  be outside `--audio-dir`, skips clips that have not changed, and can resume
  with `--retry-failed`. `--prune` removes clips no longer in the plan.
- `verify` checks sizes, SHA-256 digests, `SHA256SUMS`, the mp3 format and
  loudness, and coverage of a Data Pack or textbook files when given them.

Run `go run ./cmd/gen-open-audio <step> -h` for every flag.

`gen-open-audio` is MIT like the rest of the code, but VOICEVOX Nemo's
[terms](https://voicevox.hiroshiba.jp/nemo/term/) are not an open licence:
they allow commercial and non-commercial use of its audio as long as you credit
**VOICEVOX Nemo**, and they forbid using the audio for machine learning.
`ATTRIBUTION.audio.md` carries that credit and the app shows it on the About
page, so keep the file next to the clips. `render` marks a Nemo pack
"Private / Do not redistribute" in that file and in `audio-manifest.json`.

Clips made from your textbook files (`--courses-dir`, `--course-file`, or the
`course_word` and `course_example` kinds) contain that textbook's sentences,
and `audio-manifest.json` records their text. `render` credits them to a
separate `user_course` entry, also marked private. Keep such a pack private,
like the textbook itself: never commit it, attach it to a release or publish
it.

## Kana clips with VOICEVOX

`cmd/gen-kana-audio` synthesizes 127 kana clips with a local VOICEVOX ENGINE
and ffmpeg, and writes `kana-audio.json`:

```sh
task voicevox        # starts the engine in Docker; wait until :50021/version answers
task gen-kana-audio -- --data-dir=./tmp/data-pack --audio-dir=./tmp/audio
task voicevox-down
```

If you publish clips made this way, follow VOICEVOX's terms and the voice's
credit rules; see [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md).
