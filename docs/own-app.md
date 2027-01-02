# Make your own app

You can use the web app, the scheduler and the storage of this project for
another language. This page builds a small Spanish app for English speakers.
The finished app is in [`examples/spanish`](../examples/spanish): two Go files
and one lesson. A test signs in to it and answers a question in each drill, and
checks that the code on this page is the code of the app.

What your app gets:

- The pages: home, daily plan, courses, review, mistakes notebook, statistics
  and settings, on a phone or a computer.
- The FSRS schedule, kept in a SQLite file.
- Two drills that work for any language, over the words and the sentences of a
  course file, and drills you write as a list. Two more need a language with spaces
  between words. `drill.KindOrder` asks the learner to put a sentence back in order;
  a `Textbook.Cut` of your own makes it work without spaces. `drill.KindLessonCloze`
  leaves a word of the course out of a sentence, and finds the word in other forms,
  such as its plural, when `Textbook.Forms` lists them.
- Grammar notes on the lesson pages, and `drill.KindGrammar`, which leaves a grammar point
  out of a sentence. Write the points of a course in a file of
  [grammar rules](data-pack.md#grammar-rules), read it with `course.ParseGrammarFile` and
  pass it on as `Textbook.Grammar` with `webpart.CatalogGrammar`.
- Shadowing: three sentences of the course a day to hear, repeat and record.

Before you start:

- You need the Go version in this project's [`go.mod`](../go.mod) or a newer one.
- The packages under `core/` have no version promise yet, so an update can ask
  you to change your code. `go.mod` keeps the version you started with until you
  update it yourself.
- The interface itself is in English and Traditional Chinese.
- The code is under the [MIT licence](../LICENSE). Keep its notice when you pass your
  app on.

## Start a module

```sh
mkdir spanish && cd spanish
go mod init example.com/spanish
go get github.com/omegaatt36/nihon-go-fsrs@main
```

The code below goes into two files. `spanish.go` says what the app teaches, and
`main.go` starts the server. Copy both from
[`examples/spanish`](../examples/spanish) and change them as you read. Run
`go mod tidy` when they are in place.

## Describe the language

```go
var spanish = language.Language{
	Target:           "es",
	Name:             "Spanish",
	LearnerLanguages: []string{"en"},
	Reading:          language.ReadingIPA,
	SpeechVoice:      "es-ES",
	CourseSample: language.CourseSample{
		I:              language.SampleWord{Text: "yo", Reading: "ʝo"},
		Student:        language.SampleWord{Text: "estudiante", Reading: "estuˈðjante"},
		Book:           language.SampleWord{Text: "libro", Reading: "ˈliβɾo"},
		Water:          language.SampleWord{Text: "agua", Reading: "ˈaɣwa"},
		IAmAStudent:    "Soy estudiante.",
		AreYouAStudent: "¿Eres estudiante?",
		YesIAm:         "Sí, soy estudiante.",
	},
	Tutor: map[string]language.Tutor{"en": tutor},
}
```

- `Target`, `LearnerLanguages` and `SpeechVoice` are language tags such as `es`
  or `es-ES`. Words without a recording are read by the browser's voice for
  `SpeechVoice`, if the device has one.
- `Reading` is how a word's pronunciation is written: `ReadingIPA`, or
  `ReadingFurigana` for Japanese.
- `CourseSample` fills in the example on the page where a learner imports a
  course.
- `Greeting`, if you set it, is a line the voice chat page suggests to start with.
- `Tutor` holds the instructions for the AI features, for each learner language.
  They are required, even while your app has no AI: the server does not start when
  one is missing, and says which. A sentence each is enough to begin with.

## Write a drill as a list

```go
var questionWords = drill.ChoiceDrill{
	Kind:    "question_word",
	Title:   "Question words",
	TitleEN: "Question words",
	Hint:    "Choose the Spanish question word.",
	HintEN:  "Choose the Spanish question word.",
	Badge:   "?",
```

`Title` and `Hint` are shown in the Chinese interface, `TitleEN` and `HintEN` in
the English one. `Badge` is the character on the drill's tile. Then come the
questions:

```go
		{Key: "who", Prompt: "who", Answer: "quién", Reading: "ˈkjen", Wrong: []string{"qué", "cuándo", "dónde"}},
```

Each needs three wrong answers or more. The first time, the learner sees the
answer before the question. [Bring a drill](upstream.md#bring-a-drill) has the
other settings, such as listening and typing.

These names are taken by the drills of this project: `kana`, `vocab`, `verb`,
`adjective`, `particle`, `cloze`, `grammar`, `order`, `counter`, `kanji`,
`onyomi`, `sentence`, `lesson_word`, `lesson_cloze`, `shadow`, `due`, `checkpoint` and
`mistakes`.

## Start the server

The package `core/hosting` has the flags and the wiring of a server: its address and
database, who may sign in, reminders and more. Your app picks the settings it wants,
with an address and a database file of its own:

```go
	var config hosting.Config
	settings := append(config.Settings("127.0.0.1:7010", "spanish.db"), config.AdminSetting(), config.ReminderSetting())
	if err := hosting.AddFlags(flag.CommandLine, settings); err != nil {
		log.Fatal(err)
	}
```

`host` is what `config.Open` returns. It opens the database and knows who may sign in.
Its `Params` are ready but for what makes the app yours:

```go
	params := host.Params()
	params.AppName = "Spanish"
	params.Language = spanish
	params.Drills = []study.ItemKind{drill.KindLessonWord, drill.KindSentence}
	params.ChoiceDrills = []drill.ChoiceDrill{questionWords}
	params.Mistakes = host.Store
	return host.Run(ctx, params)
```

`Mistakes` turns on the mistakes notebook. Leave such a field out and its feature is off.

Run it and open <http://127.0.0.1:7010/ui/>:

```sh
go run . -local-user-id=1
```

`-local-user-id` signs in every visitor as that account, without a password. The app
calls `config.KeepLocal`, so with this flag it only starts on an address of your own
computer. `go run . -help` lists the other flags.

## Add a lesson

A lesson is a JSON file like this one. Import it on the page **My Textbooks**, or
put it in a folder and start the app with
`go run . -local-user-id=1 -courses <folder>`.

```json
{
  "book": "First words",
  "lesson": 1,
  "title": "At the table",
  "words": [
    { "ja": "la mesa", "kana": "la ˈmesa", "zh": "table", "pos": "noun" },
    { "ja": "la silla", "kana": "la ˈsiʝa", "zh": "chair", "pos": "noun" },
    { "ja": "el pan", "kana": "el ˈpan", "zh": "bread", "pos": "noun" },
    { "ja": "el agua", "kana": "el ˈaɣwa", "zh": "water", "pos": "noun" },
    { "ja": "la cuchara", "kana": "la kuˈtʃaɾa", "zh": "spoon", "pos": "noun" }
  ],
  "examples": [
    { "ja": "El pan está en la mesa.", "zh": "The bread is on the table." },
    { "ja": "Quiero agua, por favor.", "zh": "I would like water, please." },
    { "ja": "La silla es nueva.", "zh": "The chair is new." },
    { "ja": "No tengo cuchara.", "zh": "I do not have a spoon." }
  ]
}
```

The names of the fields come from the Japanese app, and stay the same for every
language: `ja` is the text to learn, `kana` its pronunciation and `zh` its
meaning. [Textbook courses](courses.md) describes the whole format, and CSV too.
A drill needs at least four words to ask. The rules about readings on that page
are for Japanese only.

Use only words and sentences you wrote or may share, above all if your app or
its repository is public.

## What to keep the same

A learner's progress is stored under a drill's `Kind` and each question's `Key`, and
for a course under the word or the sentence itself. Once someone has answered,
changing one of these starts that card again. You can change titles, hints,
readings and wrong answers at any time.

Back up the database file before you update. A newer version upgrades it, and an
older one may not open it afterwards.

## Going further

- **AI features.** Add `config.AISettings(ai.Explain, ai.RolePlay)` to the settings, with
  the features you want. Each gets a flag for its daily limit, and `GEMINI_API_KEY` turns
  them on. With a store in
  `Params.Mnemonics`, a lesson word the learner keeps missing gets a page where they can
  ask for a memory aid. The model is told its `Word`, `Reading` and `Meaning`.
- **AI assistants.** Add `config.AgentSettings()` to let learners
  [connect an assistant](agents.md) that reads their progress.
- **Scenes of your own for role-play and voice chat.** `Params.LanguageParts`
  returns them in `Parts.Scenes`, each with a title and a goal in every learner
  language. Without them, the app offers the built-in everyday scenes, and you can add
  those to yours with `roleplay.Scenarios()`.
- **Drills and pages of your own.** `Params.LanguageParts` returns drills with
  their own questions, more pages, a dictionary, recordings and rules for spoken
  answers. The package `core/webpart` describes each part, and
  `internal/app/japanese` is the largest example. A new kind of view also needs a
  change to the interface in `frontend/`.

## Put it on a server

Leave out `-local-user-id`, and set the rest with flags or environment variables. The
names are those of the Japanese app, in [Configuration](configuration.md):

```sh
ALLOWED_USER_IDS=1 ADMIN_USER_ID=1 PUBLIC_URL=https://spanish.example.com TRUST_FORWARDED_FOR=true ./spanish
```

Put it behind a reverse proxy with HTTPS. Then run `./spanish sign-in-code` next to it
with the same variables, and enter the code on the sign-in page. `OIDC_CLIENT_ID` and
`OIDC_CLIENT_SECRET` add sign-in with Google, and `REMINDER_ENABLED=true` a daily reminder
in the browser. Without `ALLOWED_USER_IDS`, anyone who reaches the app gets in as a guest.
[Self-hosting](self-hosting.md) describes each step for the Japanese app, and
[Security](security.md) says what is left to you.

If your app reads its flags with another package, take them from the `hosting.Setting`
values instead of calling `hosting.AddFlags`.
