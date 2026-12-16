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
| `words.json` | Array of words: `Kanji`, `Kana`, `Romaji`, `Simple`, `English`, `ExampleJP`, `ExampleEN`, `Audio`, `Level`, `Alts`, `Pitch` | Vocabulary, merged with the built-in words. On the same `Kanji` and `Kana`, the pack wins. |
| `kanji.json` | Array of kanji: `Char`, `On`, `Kun`, `Meaning`, `MeaningEN`, `Strokes`, `Level` | Kanji drill pool, ahead of the built-in kanji. An entry without a gloss or level keeps the built-in one. |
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
- `ExampleJP` writes furigana as `漢字[かんじ]`, and `ExampleEN` is its
  translation, in whatever language the pack uses.
- `Audio` is an mp3 file name in the audio folder.
- `Alts` lists other accepted spellings of `Kanji`. `Pitch` lists accent
  numbers: `0` is flat, `n` falls after the n-th mora.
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
      "options": ["は", "が", "を"],
      "alike": [["は", "が"]]
    }
  ]
}
```

- `key` is the progress key; never change it once learners have used it.
- `blanks` are regular expressions. In a course example sentence, the first
  match's first group becomes the blank.
- `options` are the answers a blank chooses among, the right one included.
- `alike` groups forms a translation cannot tell apart; one is never used as a
  wrong option for another in the same group.

## Audio folder

`--audio-dir` is served under `/ui/static/audio/`. Word clips are named by a
word's `Audio` field, and kana clips sit in `kana/`. Only `.mp3` and `.json`
files are served. Without the folder, or for a missing clip, the request
returns 404 and the app uses browser speech synthesis where it can. At
start-up the app checks the clips the pack names and logs any that are missing.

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
  go test ./internal/app/webapp -run '^TestOpenDataPackSmoke$' -count=1 -v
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

## Kana clips with VOICEVOX

`cmd/gen-kana-audio` synthesizes 124 kana clips with a local VOICEVOX ENGINE
and ffmpeg, and writes `kana-audio.json`:

```sh
task voicevox        # starts the engine in Docker; wait until :50021/version answers
task gen-kana-audio -- --data-dir=./tmp/data-pack --audio-dir=./tmp/audio
task voicevox-down
```

If you publish clips made this way, follow VOICEVOX's terms and the voice's
credit rules; see [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md).
