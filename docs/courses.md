# Textbook courses

A course is your own textbook's word lists and example sentences, lesson by
lesson. Once imported, the home page follows your current lesson, the
lesson's words join the vocabulary drill, and its sentences feed the sentence
and word-order drills.

Course files are your material and are usually copyrighted. They are loaded at
runtime and must never be committed to this repository: `go test ./...` fails
when a file that parses as a course is committed outside a `testdata/` folder. The
one exception is the English app's own course, which was written for this project.
Every example on this page is written for this documentation.

## Importing

- On **Home**, select **My Textbooks**. Choose a file or paste JSON, CSV or TSV.
  The course belongs to the signed-in account. If validation fails, correct the
  text in the editor and import it again. After import, you can use the book
  for your daily plan or keep your current plan.
- **At start-up:** put files in a folder and set `NIHONGO_COURSES_DIR`. Every
  `.json`, `.csv` and `.tsv` file under it, in sub-folders too, is imported in
  path order for the account in `NIHONGO_COURSES_USER_ID`. A bad file is
  skipped and logged; it never stops the app.

Importing again is safe. A whole-book file replaces that book's lessons; a
single-lesson file, a lesson array or a table replaces only the lessons it
names. The lesson the learner has reached is kept, and progress lives on the
drilled items, so nothing already learned is lost.

A word drill needs at least four usable words. Each example in **File formats
and examples** in the app meets this minimum. Include a kana reading for each
word that the built-in vocabulary does not cover.

## File formats

A file holds one book. The book is matched by its `book` title, so keep the
title the same across files of one book. JSON is read strictly: an unknown
key is an error. The JSON shapes are described by
[`schema/course.schema.json`](schema/course.schema.json) (JSON Schema 2020-12).

You do not have to write JSON by hand. A [spreadsheet export](#csv-or-tsv) works
too, and the experimental [course editor](../tools/course-editor/README.md) is a
desktop app for writing course and grammar files. It points out problems and shows
how the app will ask each word. There is no download: you run it from this
repository with Go, as its README describes.

### One lesson

```json
{
  "book": "My Japanese Notes",
  "lesson": 1,
  "title": "At the station",
  "words": [
    { "ja": "駅", "kana": "えき", "zh": "車站", "pos": "名詞" },
    { "ja": "切符", "kana": "きっぷ", "zh": "車票", "pos": "名詞" },
    { "ja": "電車", "kana": "でんしゃ", "zh": "電車", "pos": "名詞" },
    { "ja": "どこ", "zh": "哪裡", "pos": "代名詞" }
  ],
  "examples": [
    { "ja": "駅はどこですか。", "zh": "車站在哪裡？" },
    { "ja": "切符を買います。", "zh": "我要買車票。" }
  ],
  "dialogue": [
    { "speaker": "A", "ja": "すみません、駅はどこですか。", "zh": "不好意思，車站在哪裡？" },
    { "speaker": "B", "ja": "あそこです。", "zh": "在那裡。" },
    { "speaker": "A", "ja": "ありがとうございます。", "zh": "謝謝。" }
  ]
}
```

### A whole book

A top-level `lessons` key makes the file a whole book. Lessons inside it need
no `book`.

```json
{
  "book": "My Japanese Notes",
  "lessons": [
    {
      "lesson": 1,
      "title": "At the station",
      "words": [{ "ja": "駅", "kana": "えき", "zh": "車站" }],
      "examples": [{ "ja": "駅はどこですか。", "zh": "車站在哪裡？" }]
    },
    {
      "lesson": 2,
      "title": "At a café",
      "words": [{ "ja": "お茶", "kana": "おちゃ", "zh": "茶" }],
      "examples": [{ "ja": "お茶をください。", "zh": "請給我茶。" }]
    }
  ]
}
```

### Several lessons

A JSON array of lesson objects. Every lesson names the same `book`.

```json
[
  { "book": "My Japanese Notes", "lesson": 3, "title": "Shopping",
    "words": [{ "ja": "高い", "kana": "たかい", "zh": "貴的", "pos": "い形容詞" }] },
  { "book": "My Japanese Notes", "lesson": 4, "title": "Weekend",
    "words": [{ "ja": "週末", "kana": "しゅうまつ", "zh": "週末" }] }
]
```

### CSV or TSV

A spreadsheet export with a header row and one word, example sentence or
dialogue line per row. A tab in the header line makes it TSV. `book`, `lesson`
and `ja` are required columns; `title`, `type`, `kana`, `zh`, `pos`, `speaker`,
`series`, `volume`, `verb_forms` and `adjective_forms` are optional, in any
order. `type` is `word` (the default), `example` or `dialogue`; dialogue rows
keep their order and may name their `speaker`. A lesson's title is taken from
its first row that has one. Empty rows are skipped.

```csv
book,lesson,title,type,ja,kana,zh,pos,speaker
My Japanese Notes,1,At the station,word,駅,えき,車站,名詞,
My Japanese Notes,1,,word,切符,きっぷ,車票,名詞,
My Japanese Notes,1,,word,電車,でんしゃ,電車,名詞,
My Japanese Notes,1,,word,どこ,どこ,哪裡,代名詞,
My Japanese Notes,1,,example,駅はどこですか。,,車站在哪裡？,,
My Japanese Notes,1,,dialogue,すみません、駅はどこですか。,,不好意思，車站在哪裡？,,A
My Japanese Notes,1,,dialogue,あそこです。,,在那裡。,,B
```

## Fields

| Field | Where | Rules |
|---|---|---|
| `book` | file, or every lesson of an array | Required, 1 to 100 characters |
| `series` | file, or every lesson of an array | Optional, up to 100 characters. See [Volumes of one series](#volumes-of-one-series). |
| `volume` | file, or every lesson of an array | Optional whole number from 1 to 999 |
| `lesson` | lesson | Required whole number from 1 to 9999, unique in the file |
| `title` | lesson | Optional, up to 100 characters |
| `words` | lesson | Up to 1000 per lesson |
| `examples` | lesson | Up to 200 per lesson |
| `dialogue` | lesson | Optional conversation, up to 100 lines per lesson, in the book's order |
| `ja` | word | Written form. A word needs `ja` or `kana`. |
| `kana` | word | Reading in kana |
| `zh` | word, example | Your book's gloss or translation. The name is historical; any language works. |
| `pos` | word | Part of speech as your book writes it, used to tell masu stems and homographs apart |
| `ja` | example | Required sentence |
| `speaker` | dialogue line | Optional name of who says the line, up to 30 characters |
| `ja` | dialogue line | Required line |
| `zh` | dialogue line | Optional translation |
| `verb_forms` | lesson | Optional verb forms the lesson teaches: `masu`, `te`, `ta`, `nai`, `potential`, `volitional`, `conditional`, `passive`, `causative` |
| `adjective_forms` | lesson | Optional adjective forms the lesson teaches: `negative`, `past`, `past_negative`, `te`, `adverb`, `conditional` |

A file is at most 2 MiB, 300 lessons and 10,000 words, and every text field
is at most 300 characters. Text is trimmed.

## Volumes of one series

A textbook that comes in several volumes becomes one path on the home page.
Its position reads as volume and lesson, and once you know every word and
example sentence of a lesson, or pass its [check](#end-of-lesson-check), the
home page offers the next one. After a volume's last lesson it offers the next
volume's first lesson.

Books join a series in one of two ways:

- **By title:** books whose titles differ only in a volume number at the end,
  such as `My Primer 1` and `My Primer 2`, `My Primer 第2冊` or
  `My Primer Vol. 2`, join automatically. Full-width digits count too.
- **By field:** a file can name its `series` and `volume`. These win over the
  title, so books with unrelated titles can join, and a title that ends in a
  number can stay on its own by naming its own series.

A whole-book file names `series` and `volume` once, next to `book`. A
one-lesson file or an array names them on each lesson, the same in every
lesson. A lesson file that leaves them out keeps what an earlier import of the
book stored. In CSV or TSV, add `series` and `volume` columns; the first row
that fills them sets them for the book.

The volume you are in is the one whose lesson you set most recently. Each
volume keeps its own current lesson, so switching between volumes in
**My Textbooks** loses nothing.

## Textbook map

**My Textbooks** shows a map under each book: one cell per lesson, and how
many lessons are done. A lesson is done once its end-of-lesson check is passed
or all its drillable words and translated example sentences are in hand, the
same rule as the lesson milestone. A lesson with some of its words mastered or
marked known fills up with them; the others wait. The book's current lesson
is outlined.

Tap a cell to open the textbook on that lesson. The current lesson stays where
it is until you set another one.

## Lesson dialogue

A lesson with a `dialogue` shows it on its page in **My Textbooks**, each line
with its speaker, a play button and its translation. Three ways to practise it
sit under the lines:

- **Shadow line by line** steps through the dialogue with the shadowing
  recorder: listen, repeat, compare, then go on to the next line.
- **What comes next?** plays one line and asks which line follows it, picked
  from the other lines of the same dialogue. It needs at least three different
  lines, and its score is not saved.
- **Role-play this dialogue**, on the lesson you are at when Gemini is set up,
  opens a role-play scene where the AI partner takes the speaker of the first
  line and you take the other part, in your own words. The scene sends the
  dialogue to Gemini with the lesson's words.

A line plays the Data Pack's clip when the audio manifest has one for exactly
that text, and the browser's speech otherwise. Dialogues are your own data:
like every course file they stay on your server, so keep a textbook's dialogue
out of any public repository.

## End-of-lesson check

A lesson with at least four things to ask has a short check, on the home page
for the lesson you are at and on each lesson in **My Textbooks**. It asks up to
ten of the lesson's own items once each: two example sentences when the lesson
has four or more, one grammar point and one word-order question when it has
them, and its words for the rest. Words you marked as known are left out. Unlike
a drill, the check never shows you a new item before asking it.

Only your first answer to each item counts, so a missed item you retry in the
same round stays missed. Get eight in ten right and the check is passed: the
home page then offers the next lesson, even while some of the lesson's words
are still on their way through review. Each answer is also an ordinary review
for that item. The best finished result is kept per lesson; leaving a check
halfway keeps nothing, and taking it again asks a new set of items.

What the check did not ask is not lost. Once you pass, the lesson's words, grammar
points and example sentences that you never answered come up in your due reviews,
after the cards that are due: up to ten a day, the kinds in turn, for every lesson
you have passed so far. Like the check, the review asks them without showing them
first. Get one right and it comes back after about a week;
miss it and you see the answer, and it starts like any new item. Until you answer
them they do not count as learned. Word-order questions stay optional, and words
you marked as known stay out.
([The numbers](rules.md#what-a-passed-check-did-not-ask))

## Drills that follow the textbook

While a textbook is your focus on the home page, the kanji, verb and adjective
drills keep to it. They ask only about words from the lessons you have reached,
in every volume of the series up to your current lesson. Wrong answers still
come from the whole vocabulary, and words you started outside the book keep
their own review schedule.

Speaking follows the book too. The day's shadowing step uses the example
sentences of the reached lessons that have a clip in the Data Pack's audio
manifest, and the book appears as its own source in the reader. Live speaking
missions rank the scenes that use the book's words first.

A lesson can name the conjugations it teaches in `verb_forms` and
`adjective_forms`. With textbook focus, each drill starts when you reach
the first lesson that teaches a form for that drill. If you select a later
form, the drill uses the most recent form you learned. If the series lists
no forms for a drill, that drill keeps your selection. You can still review
individual words you studied outside the textbook.

In CSV or TSV, separate forms with spaces or commas in the `verb_forms`
and `adjective_forms` columns. For each column, the app uses the first
nonempty value in the lesson.

```json
{
  "book": "My Japanese Notes",
  "lesson": 5,
  "verb_forms": ["masu"],
  "adjective_forms": ["negative", "past"],
  "words": [{ "ja": "食べる", "kana": "たべる", "zh": "吃" }]
}
```

## How words are matched

Each word is matched against the loaded vocabulary (the built-in words plus a
Data Pack's `words.json`). Matching handles okurigana variants, masu stems
through `pos`, alternative spellings, and uses the gloss to pick between
homographs. A matched word shares its FSRS progress, audio and examples with
the vocabulary drill.

A word the vocabulary lacks is still drilled as the textbook's own word, from
its `ja`, `kana` and `zh`. It needs a reading: `kana`, or `ja` written in
kana. A word with neither is listed in its lesson but never asked.

## Textbook grammar rules

A Data Pack can add grammar rules for a textbook in `grammar/*.json`. A rules
file whose `book` matches an imported book's title (spaces ignored) enables
the textbook grammar drill for that course. Its format is in
[Data Packs](data-pack.md#grammar-rules).
