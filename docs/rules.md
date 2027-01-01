# How practice is counted

The exact numbers behind the drills, the daily plan and the stats, for when you
want to know why the app did something. You do not need any of this to study.

## When an item comes back

The app uses [FSRS](https://github.com/open-spaced-repetition/free-spaced-repetition-scheduler),
which estimates when you are about to forget each item and asks it then. It aims
for you to get 90% of due reviews right.

An item has its own schedule in each direction you practise, so 橋 can be easy to
read and still hard to hear.

A card you get wrong on five different days within 30 days rests for 14 days. Only
misses in that one direction count, and misses from before a rest do not count
toward the next one. Kana and shadowed sentences never rest. See
[Cards that rest](progress.md#cards-that-rest).

## New items

| What | How many |
|---|---|
| New items a day, all drills together | 5, or what you set under **More tools**, from 0 to 100 |
| **Learn 5 more today** | 5 for that day each time you press it, and the limit stays as it is |
| Words you know that join Listening → Kanji | 10 a day, not counted as new |
| Textbook sentences that join listening | 10 a day, not counted as new |
| New sentences and grammar points in the daily plan's lesson steps | 2 sentences and 1 point a day, not counted as new. None when the limit is 0 |
| Items of a lesson that its passed check did not ask | 10 a day in your due reviews, not counted as new. None when the limit is 0 |

A word you meet in a second direction is not new again. Words you practise while
catching up on earlier lessons are.

## What a passed check did not ask

After you pass an [end-of-lesson check](courses.md#end-of-lesson-check), the lesson's
words, grammar points and example sentences that you never answered wait for your
due reviews. Cards that are due come first. Then come up to ten of these a day, a
word, a grammar point and a sentence in turn, counted from midnight in your time
zone. Items you start some other way do not use up the ten: answers in the check
before you passed it, and new words within your daily limit.

They are in the number of due reviews everywhere, and the forecast spreads the rest
over the days that follow.

The first question comes without showing you the item. A right answer means you
knew it, so the card goes straight to review and comes back in 6 to 10 days. A word
or sentence then counts as mastered or understood until you miss it. A wrong answer
puts the card in the first learning steps, like any new item.

## A short session

| What | How many |
|---|---|
| Questions in a session | At most 20, without retries |
| Reviews while new steps wait | Up to half of the session, and the room the new steps leave |
| The same with 30 or more cards due | All of it |
| Reviews when no new step is left | All of it |

In the plan's lesson steps, new items come first and due ones after them. Drills you
start yourself draw a due card 60% of the time, a new item 25% and any item you have
seen 15%.

The new words step counts the lesson's words you met for the first time today.

A choice of 3, 8 or 15 minutes sets the number of questions from your pace today,
or from 30 seconds a question until the app knows it. The choice of extra
reviews for 5, 10 or 20 minutes appears after four gaps between today's answers, and
uses the middle one. Gaps under 1 second or over 60 are left out, and so is
speaking.

## Typed readings

A word's reading is asked by typing once its card is in review and FSRS expects
you to remember it for 14 days or more. After a miss you get choices again until it
is that stable.

## Words that count as mastered

A word is mastered when every direction you practise it in has reached review,
which means that it left the first learning steps. Marking a word as known does not
master it. If you later miss it, it stops counting until it is back in review.

A textbook sentence counts as understood from its translation alone. Listening to
it is extra.

## Figures in Stats

| Figure | What it counts |
|---|---|
| Accuracy | Every answer you ever gave |
| Recall Check | The last 7 days, for each item only the first review after a gap of one day, or of three days or more |
| Kept in Memory | Every due review of the last 30 days |
| Practice by Week | The last 8 weeks. A word is in the week you mastered it, while it stays mastered. |

Extra practice before an item is due counts toward neither Recall Check nor Kept in
Memory. The advice to take fewer new words appears below 85%, after at least 20
reviews.

The app has recorded when a word is mastered since v0.1.15. Words you mastered
before that are in no week, and milestones you had already reached are listed as
earlier, without a date.

## Last week on Home

The share of due reviews you got right appears when there were at least ten. The
word you remembered is one you once missed and then got right after three days or
more.

## Mistakes that keep coming back

The app keeps the wrong first answers of the kana, vocabulary, kanji, counter,
particle, verb and adjective drills for 90 days, and looks at the last 30. A kind of
mistake needs two of them to be shown, and at most three kinds are. Retries in the
same round do not count.

## Guesses at new kanji

The [on'yomi drill](drills.md#onyomi-by-sound) keeps your first guess at each
kanji you had not studied, right or wrong, and counts the guesses made before you
saw the rule apart from those made after. A kanji counts as studied once the kanji
drill, or a word written with it, has come up, or you marked such a word as known.

Later questions about the same kanji change nothing in these figures, and neither
does an exception: a wrong reading is a wrong guess, even when the rule led you
there. A question has four options, so picking at random gets about 25% right.

The shares of kanji a rule holds for count a kanji's most common on'yomi only.

## How much of a text you can read

Every word counts each time it appears. A text is marked as readable from ten
words, when you have mastered 90% of them.
