# Reading and shadowing

Read something short, look up what you do not know, and say it aloud.

## What there is to read

- **N5 passages**: 12 short texts written for this project, built in.
- **Global Voices 日本語**: a news feed, under CC BY 3.0. It is written for
  Japanese readers, so it is much harder.
- **Your textbook**: with a textbook as your focus and recordings of its
  sentences, one text for each lesson you have reached.
- **My texts**: anything in Japanese you [paste yourself](#paste-your-own-text), the
  lines of [a subtitle file](#watch-with-subtitles), and texts
  [the AI writes from your words](#a-text-from-the-words-you-know).
- **More feeds**, if the server's [Data Pack](data-pack.md) adds them.

The list says how much of each text you can already read: the share of its words
you have mastered. From 90% it is marked as readable now. Names of people and
places are left out, and a word that neither the word list nor your textbook has
counts as not known. Home also shows the first N5 passage you can read now,
until you mark it as done. For a text of your own, the list also shows the share from
when you saved it, once it has grown.

## Paste your own text

Under **My texts**, paste a text in Japanese and tap **Save and read**. The app
cuts it into sentences and adds furigana from its dictionary, so a name may get the
wrong reading. Everything below works on it, except that saying a sentence aloud is
practice only: it does not come back for review.

One text holds up to 20,000 characters, and you can keep 50. Only you see them.
Deleting a text keeps your progress on its words. Guests cannot save texts.

## Watch with subtitles

Learn the words of an episode before you watch it, and read its lines afterwards.

1. Under **My texts**, choose a subtitle file: `.srt`, `.ass` or `.vtt`. The
   Japanese lines appear in the form, and the file's name becomes the title.
2. Look the lines over, delete what you do not want, and tap **Save and read**.
3. Under [Learn these first](#words-to-learn-first), put the words it repeats most
   before your other new words.
4. After watching, come back to read the lines, and see how much more of them you
   can read.

The browser reads the file on your device and sends only the lines you save. It
leaves out:

- times, colors and other styling, comments, drawings and animated songs;
- anything in brackets, which is usually a speaker, a sound or a kanji's reading,
  and speakers written as `母：`. A thought written in round brackets goes too;
- lines without Japanese, and in a file with two languages the translation;
- a line shown again while it is still on the screen.

UTF-8, UTF-16, Shift_JIS and EUC-JP files work. If the lines look garbled, save the
file as UTF-8 and choose it again.

The app has no player and does not look for subtitles. Import files that you have
the right to use, such as those that came with a video you own.

## A text from the words you know

With *Gemini*, **Write a text from my words** under **My texts** gives you a short
story of about six to eight sentences with a translation. It is built from words you
have mastered, up to 300 of them picked anew each time, so you need at least 30.

The app then measures the story the way it measures every text. If you could read
less than 90% of it, the AI gets one more try with the words to avoid, and the easier
draft is kept. The list shows the share you can read, so you can see when a story
came out harder than it should have.

The story is marked as written by the AI. It can hold mistakes, so do not learn a
sentence from it that looks odd to you.

## Reading a text

![A passage, numbered: Show furigana, Show translation, and the selected sentence with its translation](screenshots/tour-passage.png)

1. **Show furigana** turns the readings over the kanji on and off.
2. **Show translation** puts the meaning under each sentence. The N5 passages
   and the AI's texts have one.
3. **Tap a sentence** to select it. The app remembers where you were.

A text of more than 20 sentences is cut into pages, so what you can do with a
sentence stays right below it.

## Words to learn first

A long text starts with **Learn these first**: up to 12 words that are new to you and
that it uses at least twice, the most repeated first. One button puts them before
your other new words, or pick them one by one. Once you start on a word, the next
one takes its place.

The list leaves out names, words that neither the word list nor your textbook has,
and words in kana that could be several words, such as かく.

## Working with a sentence

![Below the passage, numbered: the previous and next sentence, shadowing with Listen and Record, and the sentence's words](screenshots/tour-sentence.png)

1. **Move** to the previous or next sentence, or mark the text as done.
2. **Listen** at normal or slow speed, then **record** yourself and compare.
3. **Look up its words.** The app finds the ones in its word list and your
   textbook. Tap one for its reading, examples and your progress. **Learn next**
   puts a word you have not practised yet before your other new words, whichever
   level or lesson you are on. It still counts toward the
   [daily limit](daily-plan.md).

**Words in this text** counts the words that are new to you in the whole text.
One button puts all of them before your other new words, and another takes them
back. Once you have learned them, the text becomes readable.

With *Gemini*, you can also [ask about the sentence](ai.md) at the foot of the
page.

## Shadowing

Shadowing is repeating a sentence right after you hear it. **Start continuous
practice** takes you through the whole text. After each sentence, say how it went:
hard ones come back sooner, on any device you sign in on. This works for the N5
passages and your textbook's sentences.

A recording lasts up to 30 seconds and stays on your device. The server gets only
your rating and which sentence it was. Recording needs HTTPS and a browser that
can record; see
[Troubleshooting](troubleshooting.md#could-not-access-microphone).

The daily plan asks for three sentences a day. With a textbook as your focus, it
takes the book's sentences first.
