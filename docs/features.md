# Features

A tour of what you can do in the app. Each part is short and links to the page
with the details.

What you see depends on what the server has. *Data Pack* marks what needs files
from a [Data Pack](data-pack.md), and *Gemini* what needs a
[Gemini API key](configuration.md#ai-features). A drill whose data is missing is
left out of the app.

## Home

![Home, numbered: today's plan, My Textbooks, four shortcuts, Training Focus, Reading and conversation, Drills by topic](screenshots/tour-home.png)

1. **Today's plan** is what to do next. One button starts it. See
   [Daily plan](daily-plan.md).
2. **My Textbooks** is where you [import your own textbook](courses.md).
3. **Mistakes** and **Stats** show [how you are doing](progress.md), **Dictionary**
   lists every word, and **Settings** holds sound, language and sign-in.
4. **Training Focus** picks what the plan follows: a textbook, or the N5 or N4
   word list.
5. **Reading and conversation** opens the [reader](reading.md), and with *Gemini*
   the [role-play and voice chat](ai.md).
6. **Drills by topic** starts [one drill](drills.md) by itself. The button at its
   right opens that drill's settings.

**More tools**, at the foot of the page, holds the mock test, the N5 grammar
list, the on'yomi rules, the daily limit on new items, and reminders.

## Drills

Thirteen drills cover kana, words, kanji and their on'yomi, conjugation, counters,
particles, grammar and whole sentences. Something new is shown to you first and asked after that,
and each item comes back when you are about to forget it. See
[Drills](drills.md).

## Daily plan

The plan puts the day's work in order: what is due, then something new, then
shadowing. A short session has at most 20 questions, and you can pick 3, 8 or 15
minutes. With a textbook, it follows your lesson. See
[Daily plan](daily-plan.md).

## Reading and shadowing

Twelve short N5 passages, a news feed and your own texts, with furigana, word
lookup, and a recorder to repeat any sentence after the voice. Import an episode's
subtitles to learn its most repeated words before you watch. See
[Reading and shadowing](reading.md).

## Progress and mistakes

Stats, milestones, a look back at last week, and a notebook of what you got
wrong. See [Progress and mistakes](progress.md).

## AI features

With *Gemini*, you can play out a scene, talk by voice, get your pronunciation
checked, and ask why an answer was wrong. See [AI practice](ai.md).

They are offered only to the accounts that
[Self-hosting](self-hosting.md#ai-features) describes, each with a
[daily limit](configuration.md#ai-features).

## Reminders

When the server has reminders on, you can ask for one a day, at a time you
choose, under **More tools**. It arrives as a notification on each device where
you turned notifications on, on Telegram if the server runs the bot, or both. On
an iPhone or iPad, notifications work only in the app
[on the Home Screen](#on-the-home-screen).

A reminder comes only when a drill you use, or shadowing, has something due. It
also says how your week stands, such as one more day to reach five. It never
mentions a week without practice.

## Interface languages

The interface is in English and Traditional Chinese. The app uses the language
you chose, then Telegram's, then the browser's. Built-in words show their
meaning in the interface's language, and a pack's words show what the pack
wrote. To add a language, see [Translation](translation.md).

## On the home screen

Served over HTTPS, the app can be installed and then opens in a window of its
own, like any other app.

- **Android**: in Chrome, open the menu and choose **Install app** or **Add to
  Home screen**.
- **iPhone and iPad**: in Safari, tap **Share**, then **Add to Home Screen**.
  Sign in first: iOS 17.2 and later copies the sign-in to the new icon once,
  and from then on Safari and the installed app sign in separately.

The installed app still needs the server, which picks the questions, grades the
answers and keeps the progress. Without a connection it opens and offers to try
again.

## Telegram Mini App

Inside Telegram the app follows the Telegram theme and uses Telegram's Back
button. Minimizing it ends a voice chat and releases the microphone.
