# 做一個自己的 app

你可以拿這個專案的網頁、排程和資料儲存，做成學另一種語言的 app。這一頁會做一個給英文使用者學西班牙文的小 app。完成的 app 在 [`examples/spanish`](../../examples/spanish)，只有兩個 Go 檔和一課課文。有一個測試會登入這個 app、在每種練習各答一題，並檢查這一頁的程式碼和 app 裡的一樣。

你的 app 會有：

- 完整的頁面：首頁、每日計畫、課本、複習、錯題本、統計和設定，手機和電腦都能用。
- FSRS 排程，進度存在一個 SQLite 檔案裡。
- 兩種適用於任何語言的練習，題目來自課本檔案的單字和句子，另外還能用清單寫自己的練習。還有兩種適用於詞和詞之間有空格的語言。`drill.KindOrder` 讓學習者把句子排回正確的順序，沒有空格的語言只要自己提供 `Textbook.Cut` 也能用。`drill.KindLessonCloze` 會從句子裡拿掉一個課本單字；用 `Textbook.Forms` 列出單字的其他形式，例如複數，句子裡寫成那樣也找得到。
- 課本頁面上的文法說明，以及 `drill.KindGrammar`：把句子裡的文法挖空來練習。把課本的文法點寫成[文法規則](data-pack.md#文法規則)的檔案，用 `course.ParseGrammarFile` 讀進來，再經由 `webpart.CatalogGrammar` 交給 `Textbook.Grammar`。
- 跟讀：每天從課本挑三句，聽完跟著唸並錄音。

開始之前：

- 需要這個專案的 [`go.mod`](../../go.mod) 裡寫的 Go 版本，或更新的版本。
- `core/` 底下的套件還沒有承諾版本相容，更新之後可能要改你的程式。在你自己更新之前，`go.mod` 會一直停在你開始時的版本。
- 介面本身只有英文和正體中文。
- 程式碼採用 [MIT 授權](../../LICENSE)。把你的 app 給別人時，請保留授權聲明。

## 建立模組

```sh
mkdir spanish && cd spanish
go mod init example.com/spanish
go get github.com/omegaatt36/nihon-go-fsrs@main
```

下面的程式碼分成兩個檔案：`spanish.go` 寫 app 要教什麼，`main.go` 啟動伺服器。先從 [`examples/spanish`](../../examples/spanish) 複製這兩個檔案，再邊讀邊改。檔案放好之後，執行 `go mod tidy`。

## 描述語言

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

- `Target`、`LearnerLanguages` 和 `SpeechVoice` 都是語言標籤，例如 `es` 或 `es-ES`。沒有錄音的單字，會用瀏覽器裡 `SpeechVoice` 的語音念出來，前提是裝置上有這個語音。
- `Reading` 是發音的標示方式：`ReadingIPA`，日文則用 `ReadingFurigana`。
- `CourseSample` 會填進匯入課本頁面的範例。
- `Greeting` 可以不填。填了的話，語音對話的頁面會建議用這句話開場。
- `Tutor` 是給 AI 功能的指示，每種學習者的語言各一份。就算 app 沒有 AI 也要寫：少了任何一項，伺服器就不會啟動，並會說明缺了哪一項。一開始每項寫一句就夠了。

## 用清單寫一種練習

```go
var questionWords = drill.ChoiceDrill{
	Kind:    "question_word",
	Title:   "Question words",
	TitleEN: "Question words",
	Hint:    "Choose the Spanish question word.",
	HintEN:  "Choose the Spanish question word.",
	Badge:   "?",
```

`Title` 和 `Hint` 顯示在中文介面，`TitleEN` 和 `HintEN` 顯示在英文介面。`Badge` 是練習方塊上的字。接著是題目：

```go
		{Key: "who", Prompt: "who", Answer: "quién", Reading: "ˈkjen", Wrong: []string{"qué", "cuándo", "dónde"}},
```

每題至少要有三個錯誤選項。第一次遇到時，會先讓學習者看答案再出題。其他設定，例如聽力和打字作答，寫在 [Bring a drill](../upstream.md#bring-a-drill)（英文）。

下面這些名稱已經被這個專案的練習用掉了：`kana`、`vocab`、`verb`、`adjective`、`particle`、`cloze`、`grammar`、`order`、`counter`、`kanji`、`onyomi`、`sentence`、`lesson_word`、`lesson_cloze`、`shadow`、`due`、`checkpoint` 和 `mistakes`。

## 啟動伺服器

`core/hosting` 套件準備好了伺服器的參數和啟動步驟：網址、資料庫、誰可以登入、提醒等等。你的 app 挑出要用的設定，再給自己的網址和資料庫檔名：

```go
	var config hosting.Config
	settings := append(config.Settings("127.0.0.1:7010", "spanish.db"), config.AdminSetting(), config.ReminderSetting())
	if err := hosting.AddFlags(flag.CommandLine, settings); err != nil {
		log.Fatal(err)
	}
```

`host` 是 `config.Open` 傳回的，它會打開資料庫，也知道誰可以登入。`Params` 已經填好大部分欄位，只差讓這個 app 屬於你的部分：

```go
	params := host.Params()
	params.AppName = "Spanish"
	params.Language = spanish
	params.Drills = []study.ItemKind{drill.KindLessonWord, drill.KindSentence}
	params.ChoiceDrills = []drill.ChoiceDrill{questionWords}
	params.Mistakes = host.Store
	return host.Run(ctx, params)
```

`Mistakes` 會打開錯題本。這類欄位不填，對應的功能就會關閉。

執行之後，打開 <http://127.0.0.1:7010/ui/>：

```sh
go run . -local-user-id=1
```

`-local-user-id` 會讓每個打開 app 的人都直接用那個帳號登入，不需要密碼。app 會呼叫 `config.KeepLocal`，所以用了這個參數，就只能在自己電腦的位址上啟動。其他參數可以用 `go run . -help` 查看。

## 加入一課

一課就是一個像這樣的 JSON 檔。你可以在**我的課本**頁面匯入，或把檔案放進一個資料夾，再用 `go run . -local-user-id=1 -courses <資料夾>` 啟動 app。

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

欄位名稱沿用日文 app，教哪種語言都一樣：`ja` 是要學的文字，`kana` 是發音，`zh` 是意思。完整的格式和 CSV 寫法在[匯入課本](courses.md)。一種練習至少要有四個可以出題的字。那一頁關於讀音的規則只適用於日文。

單字和句子請只用你自己寫的，或你有權分享的，app 或它的 repo 公開時更要注意。

## 哪些不能改

學習進度記在練習的 `Kind` 和每一題的 `Key` 底下，課本則記在單字或句子本身。只要有人答過題，改了其中一項，那張卡片就會從頭開始。標題、提示、讀音和錯誤選項隨時都能改。

更新之前，請先備份資料庫檔案。新版本會升級它，升級之後舊版本可能打不開。

## 更進一步

- **AI 功能**：在設定裡加上 `config.AISettings(ai.Explain, ai.RolePlay)`，列出你要的功能。每項功能都會有一個每日上限的參數，設定 `GEMINI_API_KEY` 就會啟用。在 `Params.Mnemonics` 傳入儲存的地方，學習者常錯的課本單字就會有自己的頁面，可以請 AI 寫記憶法；模型會收到 `Word`、`Reading` 和 `Meaning`。
- **AI 助理**：加上 `config.AgentSettings()`，學習者就能[連接 AI 助理](agents.md)來讀取自己的進度。
- **自己的情境對話場景**：`Params.LanguageParts` 可以在 `Parts.Scenes` 傳回情境對話和語音對話的場景，每個場景都要有各個學習者語言的標題和目標。沒有傳回時，app 會提供內建的日常場景。用 `roleplay.Scenarios()` 可以把內建場景加進你的清單。
- **自己的練習和頁面**：`Params.LanguageParts` 可以傳回自己出題的練習、更多頁面、字典、錄音，以及口說答案的比對規則。每個部分的說明寫在 `core/webpart` 套件裡，最完整的例子是 `internal/app/japanese`。如果要新的畫面，還得修改 `frontend/` 裡的介面。

## 放到伺服器上

拿掉 `-local-user-id`，其他設定用參數或環境變數指定。名稱和日文 app 相同，都列在[設定](configuration.md)裡：

```sh
ALLOWED_USER_IDS=1 ADMIN_USER_ID=1 PUBLIC_URL=https://spanish.example.com TRUST_FORWARDED_FOR=true ./spanish
```

前面要有一個提供 HTTPS 的反向代理。接著在同一台機器上，用相同的環境變數執行 `./spanish sign-in-code`，再到登入頁輸入那組代碼。設定 `OIDC_CLIENT_ID` 和 `OIDC_CLIENT_SECRET` 就能用 Google 登入，設定 `REMINDER_ENABLED=true` 則會有瀏覽器的每日提醒。沒有設定 `ALLOWED_USER_IDS` 時，任何連得到這個 app 的人都能以訪客身分進來。每個步驟的細節可以參考日文 app 的[自架](self-hosting.md)，哪些安全措施要自己處理，寫在[安全](security.md)。

如果你的 app 用別的套件讀取參數，就不要呼叫 `hosting.AddFlags`，直接從 `hosting.Setting` 的內容建立參數。
