# Drills

What each drill asks, how a question works, and the settings worth knowing. An
item is scheduled on its own for each direction you practise it in, so reading a
word and hearing it are two things to learn.

## The drills

| Drill | What it asks | What it needs |
|---|---|---|
| Kana | Romaji to kana and back, a sound to its kana, or kana written by hand | Built in |
| Vocabulary | Kanji, reading, meaning and sound, in [six directions](#vocabulary-directions) | About 350 built-in words, more from a *Data Pack* |
| Verbs | The ます, て, た, ない, potential, volitional, ば, passive and causative forms | The loaded verbs |
| Adjectives | Negative, past, past negative, て, adverbial and conditional forms of い and な adjectives | The loaded adjectives |
| Numbers & Counters | A written number to its reading, such as `3本` to `さんぼん` | Built in |
| Kanji | Kanji to its readings, a meaning and readings to the kanji, or the kanji written by hand | About 100 built-in N5 kanji, more from a *Data Pack* |
| On'yomi by Sound | The on'yomi of a kanji you have not studied, from [how it sounds in Chinese](#onyomi-by-sound) | Built in |
| Particles | A sentence with one particle left out | *Data Pack* |
| Cloze | A sentence with its main word left out | *Data Pack* |
| Grammar | A sentence with a grammar point left out, then a short explanation | 34 built-in N5 points, with sentences from a *Data Pack* |
| Lesson Words | A meaning to its word, from the lessons you have reached | Your [imported textbook](courses.md) |
| Textbook Sentences | A translation to its sentence, or a [played sentence](#textbook-sentences-by-ear) to its translation | Your imported textbook, plus corrections you saved |
| Word Order | A sentence cut into 3 to 7 pieces, to put back in order | Your imported textbook |

A Data Pack is a set of files the server loads. Which file feeds which drill is
in [Data Packs](data-pack.md).

## A question

The first time a word, grammar point or textbook sentence comes up, the app shows
it before it asks. Look at it, then press **Got it, ask me**. With automatic
audio on, it is also read aloud. A point with only one sentence is shown without
an example, so you never see the answer to the question that follows.

After each answer you see how it went:

![A missed word, numbered: the correct answer with its reading, the verdict, and the button for the next question](screenshots/tour-result.png)

1. **The correct answer**, with the reading over its kanji.
2. **What happens next.** A missed item comes back at the end of the round.
3. **Next Question.** Above it are the word's details and its audio.

Press **I don't know** when you don't. It counts as a miss, and guessing right
would only bring the item back too late.

## Settings of a drill

![The vocabulary settings, numbered: direction, JLPT level and answer mode](screenshots/tour-settings.png)

1. **Direction** decides what is shown and what is asked.
2. **JLPT Level** decides which words are used.
3. **Answer mode** is multiple choice or typing, for kana, vocabulary and cloze.
   A direction that asks for a meaning is always multiple choice.

Once you know a word's reading well, the app asks you to type it even if you
chose multiple choice, because it is easy to recognize the right one among four.
If you miss it, you get choices again until it is stable.

In a handwriting drill, you write over a stroke guide, compare with the standard
shape, and grade yourself.

## Vocabulary directions

- **Kanji → Reading**, **Reading → Meaning** and **Meaning → Kanji** are the
  usual ones. To type the answers of the last one, you need a Japanese keyboard.
  In the first one, a word written only in kana has no kanji to read, so it asks
  for its meaning.
- **Listening** plays a word that has a recording and asks for its meaning.
- **Listening → Kanji** plays a word and asks how it is written. It uses only
  words with kanji and a recording, and never offers two that sound the same,
  such as 橋 and 箸.
- **Reading first** is for people who already read Chinese characters. It asks
  each word in one way only, like **Kanji → Reading**, so there is less to review.
  Words whose kanji mean something else in Chinese are asked for their meaning
  too. The kanji drill then moves to the drills to try later.

Words you already practise in another direction join Listening → Kanji
[a few a day](rules.md#new-items).

## Textbook sentences by ear

Once you have learned a sentence from its translation, the drill also plays it,
and you pick what it means. About one question in three is a played one. The
sentence appears with the result.

This is extra: a missed listening question never reopens a finished lesson. If
your device cannot play a sentence, skip it. It is not graded. You can turn
listening off in the drill's settings.

## Help if you read Chinese

**Mandarin hints.** After a miss in the kanji drill, you see the kanji's pinyin
and the rule that links it to the Japanese reading, when it follows one:

- a Mandarin *-ng* usually becomes ウ or イ, as in 東 (dōng, トウ);
- an *-n* becomes ン, as in 山 (shān, サン);
- a reading that ends in ク, キ, ツ or チ had a final sound that Mandarin has
  lost, as in 学 (xué, ガク).

**False friends** are words that mean something else in Chinese, such as 手紙 (a
letter, not toilet paper) or 勉強 (to study). The vocabulary drill marks them
before you answer and explains them after. About twenty common ones are built in.

## On'yomi by sound

Japanese borrowed its on'yomi from Chinese long ago, so if you know how a kanji
sounds in Mandarin or Taiwanese, you can often work out its on'yomi. This drill
teaches ten rules for that, one at a time, and asks each with a kanji you have
not studied yet.

The first question about a rule comes before the rule. Guess by feel, and the
answer then shows the rule. After that the rule comes back like any other item,
with another kanji each time.

| Rule | Holds for, of the kanji in the drill |
|---|---|
| Mandarin *-n* becomes ン | 93 of 93 |
| Mandarin *-ng* becomes a long vowel, ウ or イ | 77 of 77 |
| Taiwanese *-k* becomes ク or キ | 43 of 44 |
| Mandarin *h-* becomes カ or ガ row | 19 of 24 |
| Mandarin *j-*, *q-*, *x-* become カ or サ row, as Taiwanese tells apart | 79 of 79 |
| Taiwanese *-t* becomes ツ or チ | 20 of 24 |
| Mandarin *f-* becomes ハ or バ row | 13 of 13 |
| Mandarin *-ao* becomes ウ | 24 of 26 |
| Mandarin *-ian* becomes エン | 20 of 23 |
| Taiwanese *-p* becomes ウ | 11 of 12 |

The rules are not laws. Over about 1,700 common kanji, the first two still hold
for 97% or more, and the weakest, Taiwanese *-p*, for 83%. If you pick what the
rule predicts and the kanji is an exception, the answer counts as wrong, but the
rule counts as remembered. The readings are shown as you need them, so you do not
have to speak Taiwanese.

**On'yomi rules**, under **More tools** on Home, lists the rules you have met
with examples and every exception. It also shows how often you guess a new kanji
right before and after learning a rule. How that is counted is in
[How practice is counted](rules.md#guesses-at-new-kanji).

## N5 grammar list

**N5 grammar**, under **More tools** on Home, lists the 34 built-in points with
their pattern, explanation and examples, and whether you have practised each.
Search by pattern or meaning. **Practise this point** asks three questions about
one point, if a Data Pack has sentences for it.

## Mock test

A JLPT-style N5 test from what is loaded: reading and writing of kanji, plus
context and grammar with a *Data Pack*. The clock counts up, and leaving asks
first, because your answers are lost. The score is for practice and is not a
JLPT score.

## Audio

With an [audio folder](data-pack.md#audio-folder), words, sentences and passages
play recordings. Some words have a second one with a particle after them, such as
花が, so you can hear the pitch accent.

Everything else is read by your browser, which needs a Japanese voice on the
device. When there is none, the line says that it has no audio on this device.
See [Troubleshooting](troubleshooting.md) if you hear nothing.
