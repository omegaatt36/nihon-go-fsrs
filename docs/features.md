# Features

What a learner can do in the app, and which data each feature needs. Anything
marked *Data Pack* needs files from a [Data Pack](data-pack.md); anything
marked *Gemini* needs `GEMINI_API_KEY` ([Configuration](configuration.md#ai-features)).

## Drills

Every drill item is an FSRS card, kept separately per item and direction (for
example kanji to reading, and reading to meaning).

| Drill | Question and answer | Data |
|---|---|---|
| Kana | Romaji to kana and back, audio to kana, or kana written by hand | Built in. Clips from an audio pack or `kana-audio.json` when present, otherwise browser speech synthesis. |
| Vocabulary | Kanji to reading, reading to meaning, meaning to kanji, listening, listening to kanji, or reading first (see below) | About 200 built-in words with original English and Chinese meanings, merged with a pack's `words.json` |
| Verb conjugation | Dictionary form to ます, て, た, ない, potential, volitional, ば, passive and causative forms | Rule-derived from the loaded verbs |
| Adjective conjugation | い and な adjectives to negative, past, past negative, て, adverbial and conditional | Rule-derived from the loaded adjectives |
| Numbers and counters | A written number to its reading, such as `3本` to `さんぼん` | Built-in rules |
| Kanji | Kanji to reading, meaning and readings to the kanji, or the kanji written by hand and self-graded | About 100 built-in N5 kanji, merged with a pack's `kanji.json` |
| Particles | A sentence with one particle blanked | *Data Pack* `particles.json` |
| Sentence cloze | A sentence with its headword blanked | *Data Pack* `cloze.json` |
| Grammar | A sentence with a grammar point blanked, then a short explanation | 34 built-in N5 points with original English and Chinese explanations, filled with *Data Pack* sentences from `grammar-examples.json`. A pack's `grammar/*.json` adds rules for an imported textbook. |
| Textbook sentences | A textbook sentence's translation to the Japanese sentence, or a played sentence to its translation (see below) | Your [imported courses](courses.md), plus role-play corrections you saved |
| Word order | A translation and shuffled chunks, put back in order | Your imported courses' example sentences, cut into 3 to 7 chunks |

### New items are shown first

**New words are shown first.** The first time a vocabulary or lesson word
comes up, before it was answered in any direction, the question screen shows
the word first: its writing, reading, meaning, example and audio. "Got it, ask
me" then asks the question as usual, graded as usual. Words seen before, and
every due review, are asked straight away.

**New grammar is taught first** the same way. The first time a grammar point
comes up, the question screen shows its name, pattern and explanation, and one
other sentence of the point with its translation, so the card does not show
the sentence about to be asked. A point with only one sentence is taught
without an example.

**New textbook sentences are shown first** too. The first time a textbook
sentence comes up in the sentence or word-order drill, before it was answered
in either, the question screen shows it with readings over its kanji, its
audio and its translation, then asks it. A saved correction is the learner's
own sentence and is asked straight away.

With automatic audio on, a learn card reads its item aloud as it opens: the
word, the grammar point's example sentence, or the textbook sentence.

**N5 grammar**, a link at the foot of the home page, lists the 34 built-in
points with their pattern and original explanation, up to two of the pack's
sentences for each with their Tatoeba number, and whether you have practised
or mastered the point. A search box filters them by pattern or meaning.
"Practise this point" asks three questions of that point; a point without
pack sentences cannot be practised yet.

### Vocabulary directions

**Reading first** is a vocabulary direction for learners who already read
Chinese characters. A word with kanji asks for its reading, which can be typed
in romaji; a word written only in kana asks for its meaning. Each word is only
ever asked one way in this mode, so it adds no second card and takes no extra
new-word slot. Cards a word already has in other directions keep their
schedule. With this direction chosen, the kanji drill waits with the drills to
try later.

**Listening to kanji** plays a word and asks which written word was said, so
a learner who reads kanji links each sound to its spelling. Only words with
kanji and a recording are asked, and words that sound the same, such as 橋 and
箸, are never options together. Words already practiced in another direction
start here at most ten a day, so the first day does not start hundreds of
cards and flood the reviews after it.

### Textbook sentences by ear

The textbook sentence drill also plays sentences: listen, then pick the
translation among four from the same textbook. The sentence shows only with the
result, with readings over its kanji. A sentence starts here once it is learned
from its translation, at most ten a day, and then keeps a review schedule of its
own. About one question in three is a played one, as long as there is a
sentence to play.

Listening comes on top. A sentence counts as understood, and a lesson as
finished, from its translation alone, so a missed listening question never
reopens a finished lesson.

A sentence without a recording is read by browser speech. When the device can
play neither, skip the question: it is not graded, and the rest of the round
asks translations. The drill's settings can turn listening off, and sentences
that already started keep their reviews.

### Help for readers of Chinese

**Mandarin hints** follow a miss in the kanji drill. The result shows the
kanji's Mandarin reading in pinyin and any rule that links it to the on'yomi:
a Mandarin -ng ending usually becomes ウ or イ (東 dōng, トウ), an -n ending
becomes ン (山 shān, サン), and an on'yomi ending in ク, キ, ツ or チ marks an
old checked-tone character whose final Mandarin has lost (学 xué, ガク). A rule
shows only when the kanji's own on'yomi follows it. The built-in kanji carry
their pinyin, and a pack's `kanji.json` can add more.

**False friends** are words whose kanji mean something else in Chinese, such
as 手紙 (a letter, not toilet paper) or 勉強 (to study). The vocabulary drill
marks them before the answer and explains the difference after it, in English
or Chinese. About twenty common N5 and N4 ones are built in, and a pack's
`words.json` can mark more. In the reading-first direction a false friend is
asked for its meaning as well as its reading.

### Ways to answer

Kana, vocabulary and sentence cloze accept typed answers as well as multiple
choice. **Well-known readings are typed.** A word's kanji-to-reading card that
is in review with a stability of 14 days or more is asked as a typed reading,
even when the learner answers the drill by choice, since picking among four
readings can pass on recognition alone. The question says why, "I don't know"
still reveals the answer, and the answer counts as one without options in the
stats. A miss puts the card back into relearning, so it is picked again until
it is stable. Meaning to word stays a choice, as its answer needs a Japanese
keyboard. On short screens, Submit appears beside the answer field.

Handwriting shows a stroke guide and then the standard glyph for
self-grading. After an answer, a correct answer written in kanji shows its
reading as furigana: a word from its own reading, a textbook or word-order
sentence from the built-in dictionary that also annotates graded reading.
A drill whose data is missing is left out of the home page,
the queues and the settings.

### Word list and stats

The **word list** lets a learner browse the loaded words and mark one as known
or as a priority. The **stats** page shows the last seven days of answers, a
30-day review forecast and how well items are recalled after a gap.
The bars group items by the estimated chance of recall now. All-time accuracy
shows the percentage of past answers that were correct.

The recall check counts each card's first review after a gap of one day, or of
three days or more, in the last seven days. It also shows the same reviews
answered **without options**, typed, handwritten or spoken, since recalling a
word unaided is harder than recognizing it among choices. **Kept in memory**
counts every scheduled review of the last 30 days and compares the share right
with the 90% the schedule aims for. Below 85% after at least 20 reviews, it
suggests fewer new words a day. Extra practice before a card is due counts in
neither.

### Milestones and the look back

**Milestones** mark real progress: 10, 25, 50, 100 words mastered and so on
up to 2,000, every word of the N5 or N4 list mastered, and each textbook
lesson finished, by passing its end-of-lesson check or by mastering all of
its words and sentences. Mastered words are counted the way the schedule sees
them, so words marked as known do not count toward a milestone. A round's
summary announces a milestone the first time it is reached, and the stats
page lists every milestone with the day it was reached and how many words the
next one needs. Milestones a learner had already reached when this feature
arrived are listed as reached earlier, without a date, and are not announced.

On Monday to Wednesday, after a week with practice, the home page **looks
back on last week**: the days practised, the items met and words mastered,
the share of due reviews answered right when there were at least ten, the
milestones reached and one word that was missed before and still remembered
after a gap of three days or more. Closing the card hides it until the next
week. The stats page lists the last eight weeks the same way. Words count
toward the week they were mastered in only while they stay mastered, and
only from this release on, because older answers did not record the state
they left a card in.

### Mistakes notebook

The **mistakes notebook** lists the corrections the learner saved from
role-play or Live voice chat, newest first, and the most-missed items of each
drill. Each entry opens a drill of that one item, and one button practises a
round of up to ten of them, saved corrections and missed items in turn, each
asked once. Words marked known are left out of the round.

The notebook also coaches **mistakes that keep coming back**. It keeps each
wrong first answer of the kana, vocabulary, kanji, counter, particle, verb and
adjective drills for 90 days, and groups the last 30 days into kinds: a dropped
or added small っ, a long vowel, the ゛ and ゜ marks, a small ゃ, ゅ or ょ, two
particles mixed up, or one verb or adjective form missed again. A kind that
happened at least twice is listed, up to three of them, each with a short
original tip and up to three items, shown as the answer given and the right
one. Each item opens a drill of that item. An answer sent again after a lost
response, or an in-round retry, is not counted.

When you accept an assistant’s suggestion, the notebook reloads your saved corrections.
If you cannot add or dismiss a suggestion, the app shows an error and keeps the suggestion available.

If the server cannot load the review queue, it returns HTTP 503.
The app shows an empty queue only after a successful lookup.

### Mock test

A JLPT-style N5 mock test is built from what is loaded: kanji reading and
writing from the words, and the context and grammar sections when the pack
has `cloze.json` and `particles.json`.

Press a number key once for each answer. Holding it down selects only one answer.
If you go back during a test, the app asks before it discards your answers.
Cancel to keep your answers and the running timer.

### Audio

With an [audio folder](data-pack.md#audio-folder), words, example sentences,
sentence, word-order, counter, particle, cloze and grammar questions, graded
reading and shadowing, textbook words and examples, and the word detail page
play recorded clips. Some words also have a second clip that says them with a
following particle, such as 花が, so their pitch accent can be heard.

Anything without a clip is read by browser speech synthesis with an installed
voice for the study language. That covers AI-written lines too: role-play
replies and corrections, memory-aid examples, mistake-notebook corrections and
the Live coach's corrections. When the browser has no such voice, or its speech
fails or does not start within five seconds, the line keeps its text and says
that it has no audio on this device. A clip that fails to load shows a playback
error with a button to read the line with browser speech instead.

## Daily plan

The home page keeps one main button: the next step of today's plan.

Above it, the home page counts practice by week rather than by day: the days
practised this week, Monday to today, and how many weeks in a row had at least
five of them. Two days off a week never break the run, a week still under way
never ends it, and no reminder or message mentions a run that ended.

### Short session

When the plan's next step is a drill, the main button starts a short
session. It runs the plan's open drill steps one after another without a stop
on the home page: due reviews first, then, with a textbook, the lesson's
words, grammar, sentences and word order. A session asks at most 20 first
attempts, so a beginner finishes in a few minutes; a step that does not fit
waits for the next session. While new steps wait, due reviews take up to half
the session, and from 30 due cards on up to three quarters, so a backlog
shrinks before more new items come in; with no new step left they take the
whole session. A lesson day lists its review step first too. The question screen names the step, such as
"Step 2 of 4: Grammar". A step with nothing to ask when it comes up is passed
over.

On the home page, you can choose 3, 8 or 15 minutes before you start.
The app estimates the question count from today's pace. Until it has enough
answers, it uses 30 seconds per question. Due reviews take the same share of
the shorter session, and it asks up to 20 questions in total. A short lesson can finish sooner.
Without a textbook, a timed session can include extra practice after the
daily goal. Tap the selected time again to return to the original plan.
The choice sets no timer and does not change the daily goal or FSRS.

The session ends in one summary that scores each step and lists every missed
item once. Shadowing, speaking missions and conversation are pages of their
own, so they stay in today's plan under the summary. Leaving mid-session shows
the summary of what was answered. Closing the app keeps the session, and the
home page offers to pick it up, even between two steps. Each step row of the
plan still starts that step alone.

The home page's focus is a textbook or a JLPT word list. Imported textbooks
are listed first, and the first of them is the focus until the learner picks
another; the N5 and N4 word lists follow as background lists. Importing a
textbook keeps the focus the home page already showed, until the learner
chooses to use the new book for the plan. Volumes of one textbook series form
one path, shown as volume and lesson, and a finished lesson offers the next
one, crossing into the next volume after a volume's last lesson (see
[courses.md](courses.md#volumes-of-one-series)).

Without a textbook, the plan suggests five drill answers, three N5 shadowing
sentences on devices that can record, and one spoken exchange when Live is
available. These are participation goals, separate from mastery and from the
daily limit on new cards. After five answers, the plan still shows how many
cards are due in the selected drills. On the home page or the plan summary,
choose another 5, 10 or 20 reviews, up to the remaining count. These optional
rounds do not change the daily goal.

After four usable gaps between today's drill answers, the plan also estimates
how many reviews fit in 5, 10 or 20 minutes. It uses the median gap, ignores
gaps outside 1–60 seconds and skips speaking and shadowing. The estimate
sets a question count for the round. There is no timer or change to FSRS.

With a textbook as the home focus, the plan follows the current lesson: its
new words, grammar, example sentences and word order, a role-play scene kept to
that lesson when Gemini is set up, and then due reviews. A step the lesson has
too few items for is left out. Each lesson also shows what the learner can
already do with it: the example sentences learned and the words known. A short
end-of-lesson check of up to ten of the lesson's own items lets a learner who
gets eight in ten right move on before every word is learned (see
[courses.md](courses.md#end-of-lesson-check)). A lesson whose course file has a
dialogue can be shadowed line by line, drilled by hearing a line and picking
the one that comes next, and replayed with the role-play partner (see
[courses.md](courses.md#lesson-dialogue)).

Once every word of the current lesson has been met, the words step goes back
to the earliest lesson the learner has reached that still has a word they have
not met, in an earlier volume first, and drills that lesson with the lessons
before it. Words marked as known count as met. Back-filled words still take the
day's new-card slots.

While a textbook is the home focus, the kanji, verb and adjective drills ask
only about the words of the lessons reached so far, and the conjugation drills
offer only the forms those lessons name, when the book names any. Shadowing
uses the book's example sentences that have clips, and Live speaking missions
rank scenes with the book's words first (see
[courses.md](courses.md#drills-that-follow-the-textbook)).

Every round's summary also says what the round added: how many items were
practised for the first time, which words became mastered (every direction
the word is drilled in has reached review), and the current lesson's or word
list's mastered count with the round's share of it. A word that got there
before this release is not counted, because older answers did not record the
state they left a card in.

The summary of a round started from the plan shows the plan again with its
next step as the main button, so the learner can go straight on. The summary lists missed items below the
round actions. Tap one to try it again. Expand the list to see any misses
after the first three.

A round left before its summary, because the app was closed or the page
reloaded, is kept in the browser for the rest of that day. Reloading the
question's page continues it, and the home page offers to continue it or to
end it and see its summary. Answers are graded and scheduled as they are given,
so nothing is lost either way; only the round's score, misses and pending
retries come back.

Drills the learner has not started yet, other than kana and vocabulary, stay
under a "more drills" toggle until they are used.

## Reading and shadowing

The reader opens on 12 original N5 graded passages built into the binary and
on the Global Voices 日本語 feed (CC BY 3.0), with furigana added by the
Kagome tokenizer. A Data Pack's `reading-sources.json` can add more `https://`
RSS feeds. Feeds are cached in memory for 30 minutes. A learner can look up a
sentence's words against the loaded word list.

The reading list says how much of each article the learner can already read:
the share of its words they have mastered, counting every occurrence and
leaving out names of people and places. A word that is not in the word list
counts as not known. An article of ten words or more where that share reaches
90% is marked as readable now.

**Shadowing** works on any sentence: listen at normal or slow speed through
browser speech synthesis, record up to 30 seconds and replay the take.
Recording needs HTTPS or localhost and a browser with `MediaRecorder`.
Recordings stay on the device. For the N5 graded passages, each sentence's
self-rating is scheduled with FSRS, so due sentences come back on any device;
only the rating and the sentence identifier are sent to the server.
If the passage changes before you save a rating, reload it and check the
sentence before you rate it again. For a temporary network error, retry the save.

While a textbook is the home focus, its example sentences that have a clip in
the Data Pack's audio manifest become a reading source of their own, one
article per reached lesson, and the day's shadowing step uses them first.
Their ratings are scheduled like the graded passages'. The built-in passages
fill in when the book has no such sentences. Once the day's three sentences
are shadowed, the step opens the reading list that holds due sentences, the
textbook's first. The reading tutor stays with the shared feeds.

## AI features

All of these need `GEMINI_API_KEY`, are offered only to the accounts that
[Self-hosting](self-hosting.md#ai-features) describes, and have a per-learner
daily quota ([Configuration](configuration.md#ai-features)).
If your account cannot open a role-play link, select **Back to Home** to continue with other drills.

| Feature | What it does |
|---|---|
| Reading questions | Ask about a sentence in the reader. |
| Pronunciation feedback | A recorded sentence is transcribed by the model, and the server compares the transcription with the target. The model never sees the target sentence. |
| Wrong-answer explanation | After a missed drill answer, ask why it was wrong. |
| Memory aid | For a word marked weak or missed at least twice, a mnemonic and example sentences. Saved, so reopening costs nothing. |
| Role-play | Seven everyday N5 scenes, up to 12 learner lines each, with suggested replies, furigana and corrections. With an imported textbook, the partner keeps to the reached lesson's words and the words the learner already knows, and a lesson with a dialogue adds a scene that replays it. A learner with words marked weak or missed before also gets a scene built around up to five of them, ranked as speaking missions rank their targets but from any topic: the partner picks an everyday situation that needs them, and the page ticks off each word the learner's own lines use. A short session's summary links to that scene when it lists missed items. A correction can be saved to the mistakes notebook, which puts it into the sentence drill. |
| Live voice chat | Browser voice chat with a coach. A speaking mission picks a scene with a grammar pattern and up to five target words, ranked from the learner's weak, due and missed words, and with a textbook as the home focus, the words of the lessons reached first. |
| Live review | When a voice chat ends, the text model reads its transcript once and lists the target words the learner answered. Only the items the learner confirms are written to the schedule, within 6 hours of the chat. It also suggests up to five of the learner's own sentences with a more natural version, which the learner can save to the mistakes notebook. |

The Live review writes an item only when the coach asked it and the learner's
own transcript line holds the answer. A right answer after a hint, or anything
the transcript cannot confirm, is listed but never written. Writes go through
the normal scheduler, so a right answer on a card that is not due yet is
logged as practice only. A suggested correction must quote one of the
learner's own transcript lines and change more than punctuation, and it is
saved only when the learner adds it.

## Reminders

With `REMINDER_ENABLED`, learners can turn on a daily reminder at a time of
their choice in the app's settings. It arrives as a notification on each device
where they turned notifications on, on Telegram if the server runs the bot, or
on both; tapping it opens the app. On an iPhone or iPad, notifications work only
in the app [on the Home Screen](#on-the-home-screen).
It counts the same reviews Home does: only the drills the learner reviews, and
shadowing apart from them. With nothing due in those, no reminder is sent. The
message changes with the day and adds how the week stands, such as one more
day to reach five or weeks in a row on goal; a week with no practice yet is
not mentioned.

## Interface languages

The interface is in English and Traditional Chinese. The language comes from
the learner's choice, then Telegram's language, then the browser, and is kept
across sessions. Built-in words show their English meaning in the English
interface; a pack word shows the meaning the pack wrote. See [Translation](translation.md).

## On the home screen

Served over HTTPS, the app can be installed and then opens in a window of its
own, like any other app.

- **Android**: in Chrome, open the menu and choose **Install app** or **Add to
  Home screen**.
- **iPhone and iPad**: in Safari, tap **Share**, then **Add to Home Screen**.
  Sign in first: iOS 17.2 and later copies the sign-in to the new icon once,
  and from then on Safari and the installed app sign in separately.

The installed app still needs the server, which picks the questions, grades the
answers and keeps the progress. The device keeps a copy of the app's own files,
so without a connection it opens and offers to try again.

## Telegram Mini App

Inside Telegram the app follows the Telegram theme and uses Telegram's Back
button. Minimizing the Mini App ends a Live session and releases the
microphone.
