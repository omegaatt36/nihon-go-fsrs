# 資料包

資料包是一個資料夾，裡面放選用的 JSON 檔，啟動時會加入單字、漢字、句子題、文法例句和閱讀來源。音檔放在另一個資料夾。兩者都不在執行檔裡，也不在這個 repo 裡，所以你可以用開放資料、用自己的牌組，或什麼都不加。

```sh
./build/bot --data-dir=./tmp/open-pack --audio-dir=./tmp/audio ...
# 或設定 NIHONGO_DATA_DIR 和 NIHONGO_AUDIO_DIR
```

每個檔案都可以省略。少了某個檔案就會略過，需要它的練習也不會出現在 app 裡。無法解析的檔案會讓啟動中止，並回報是哪個檔案。app 的**關於與資料來源**頁面會列出載入了哪些檔案，並顯示資料包的 `ATTRIBUTION.md`，所以只要提供資料包給別人使用，就請把這個檔案一起放著。

## 資料包的檔案

沒有定義 JSON 標籤的檔案，欄位名稱就是 Go 的欄位名稱。`Level` 是 `N5` 到 `N1` 其中之一。

| 檔案 | 結構 | 用途 |
|---|---|---|
| `words.json` | 單字陣列：`Kanji`、`Kana`、`Romaji`、`Simple`、`SimpleEN`、`English`、`ExampleJP`、`ExampleEN`、`Audio`、`Level`、`Alts`、`Pitch`、`FalseFriend`、`FalseFriendEN` | 單字，會和內建單字合併。`Kanji` 和 `Kana` 都相同時，以資料包為準。 |
| `kanji.json` | 漢字陣列：`Char`、`On`、`Kun`、`Meaning`、`MeaningEN`、`Strokes`、`Level`，以及選填的 `Pinyin`（用聲調符號或數字標調） | 漢字練習的題庫，優先於內建漢字。沒填意思、等級或拼音的項目會沿用內建的內容。 |
| `particles.json` | 陣列：`Key`、`Level`、`Prefix`、`Answer`、`Suffix`、`Translation` | 助詞練習。`Key` 是來源單字的 `Kanji` 和 `Kana`，中間用 Tab 連接。 |
| `cloze.json` | 陣列：`Key`、`Level`、`Prefix`、`Answer`、`Suffix`、`KanjiBlank`、`Translation` | 例句填空練習。`KanjiBlank` 表示 `Answer` 是不是漢字寫法。 |
| `kana-audio.json` | 物件，把平假名對應到 mp3 檔名，例如 `{"あ": "a.mp3"}` | 假名音檔，從音檔資料夾的 `kana/` 讀取 |
| `grammar-examples.json` | `{ "key", "examples": [...] }` 的陣列 | 內建 N5 文法點的例句。每一句有 `ja`、`en`、`zh`、`source`、`license`、`id`、`author`，以及翻譯的 `en_id`、`en_author`、`zh_id`、`zh_author`，方便標示出處或移除。 |
| `grammar/*.json` | `{ "book", "points": [...] }` | 匯入課本的文法規則，見[下方](#文法規則)。 |
| `reading-sources.json` | 陣列：`ID`、`Name`、`URL`、`FeedURL`、`License`、`Notice`、`AutoRuby` | 額外的 RSS 閱讀來源。兩個網址都必須是 `https://`。內建的 `n5` 和 `globalvoices` 這兩個 ID 不能重複使用。 |
| `ATTRIBUTION.md` | Markdown，最多 64 KiB | 顯示在「關於與資料來源」頁面的出處 |

### 單字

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

- `Simple` 是練習時顯示的簡短意思。開頭方括號裡的詞性標籤決定它會不會出現在變化練習：動詞用 `v1`、`v5`、`vk`、`vs-i`、`動1`、`動2`、`自動` 或 `他動`；い形容詞用 `i-adj` 或 `イ形`；な形容詞用 `na-adj` 或 `ナ形`。`English` 以 `to ` 開頭的字也會視為動詞。
- `SimpleEN` 選填：`Simple` 用其他語言撰寫時，可以在這裡放英文版。英文介面會改顯示它，但會不會出現在變化練習仍然只看 `Simple`。
- `ExampleJP` 用 `漢字[かんじ]` 的寫法標假名，`ExampleEN` 是它的翻譯，用資料包本身的語言就好。
- `Audio` 是音檔資料夾裡的 mp3 檔名。
- `Alts` 列出 `Kanji` 其他可以接受的寫法。`Pitch` 列出重音核的數字：`0` 是平板，`n` 表示在第 n 拍之後下降。
- `FalseFriend` 選填：用資料包的語言說明 `Kanji` 在中文裡是別的意思，例如 `"中文的「手紙」是衛生紙；日文的手紙是信。"`。`FalseFriendEN` 是同一段說明的英文版。app 內建約二十個常見 N5 和 N4 同形異義詞的說明，兩個欄位都留空的字會自動套用。
- 漢字的 `Kun` 訓讀採用 KANJIDIC2 的寫法：`た.べる` 會顯示成 `た（べる）`。

### 文法規則

`grammar/` 裡的每個檔案放一本課本的規則。它的 `book` 必須和匯入的書名相同（空格不計），否則規則不會生效。這類規則通常是照著你自己的課本寫的，請和課本檔案放在一起，不要放進這個 repo。

```json
{
  "book": "我的日文筆記",
  "points": [
    {
      "key": "notes-topic-wa",
      "lesson": 1,
      "title": "主題的は",
      "pattern": "N は N です",
      "note": "は 標示這句話在談什麼。",
      "blanks": ["^[^。]+?(は)"],
      "options": ["は", "が", "を", "に", "で"],
      "alike": [["は", "が"]]
    }
  ]
}
```

- `key` 是記錄進度用的鍵，有學習者用過之後就不要再改。
- `blanks` 是正規表示式。在課本例句裡，第一個符合處的第一個群組會變成空格。
- `options` 是空格可以選的答案，要包含正確答案。扣掉和答案同一組 `alike` 的形式之後，至少要有三個錯誤選項，不然這一題不會出現。
- `option_sets` 給每個例句挖掉不同單字的文法點用，例如 `[["working", "work", "worked", "works"], ["testing", "test", "tested", "tests"]]`。空格會從含有答案的那一組選，沒有任何一組含有答案時就從 `options` 選。`options` 和 `option_sets` 至少要有一個。
- `alike` 把看翻譯分不出來的形式放在同一組，同組的形式不會互相當成錯誤選項。
- 寫了其他名稱的欄位就算錯誤，伺服器讀到這種檔案會無法啟動。提供資料包之前，請先[檢查資料包](#檢查資料包)。

### 檢查資料包

下面的指令會用和伺服器相同的方式載入資料包，不必啟動伺服器：

```sh
go run ./cmd/check-reading --data-dir=./tmp/open-pack
```

如果停在 `load data pack:`，伺服器也會拒絕這個資料包，同一行後面會寫出是哪個檔案和原因。沒有出現這行，就表示伺服器會接受資料包的 JSON 檔。接著它會抓取閱讀來源，所以之後的訊息都和閱讀來源有關。它不會檢查音檔資料夾。

[課程編輯器](../../tools/course-editor/README.md)不能用來檢查整個資料包。它的 `--check --dir` 是給放課本檔案和文法規則的資料夾用的，會把資料包裡的其他 JSON 檔當成課本，所以資料包沒有問題也會回報錯誤。

## 音檔資料夾

`--audio-dir` 會在 `/ui/static/audio/` 底下提供。只會提供 `.mp3` 檔，資料夾裡的其他檔案（包括 `audio-manifest.json`）都回傳 404。沒有這個資料夾時，每一句都沒有音檔，app 會盡可能改用瀏覽器語音合成。清單上有、資料夾裡卻沒有的音檔會回傳 404，那一句也會改用瀏覽器朗讀。瀏覽器會把單獨的は或へ唸成原本的音（ha、he），而不是助詞的唸法。

資料夾有兩種用法，也可以同時使用：

- **音檔資料包**：資料夾裡有 `audio-manifest.json` 時，app 會用它找出假名、單字、例句、分級短文的句子、量詞、文法例句和課本單字的音檔。音檔放在 `kana/`、`words/`、`examples/`、`reading/`、`counters/` 和 `grammar/`，檔名由文字產生，網址結尾是 `?v=` 加上音檔 SHA-256 的前 8 個十六進位數字，所以只有內容變了，瀏覽器才會重新下載。如果句子音檔記錄的 `text_sha256` 和句子對不上，就會略過不播。下面的 `gen-open-audio` 產生的就是這種結構。
- **指定檔名的音檔**：`words.json` 裡單字的 `Audio` 欄位，以及 `kana-audio.json` 裡的檔名（從 `kana/` 讀取）仍然有效。如果同時有清單，指定的音檔在資料夾裡找不到時會改查清單。

只有唸法的假名完全相同時，課本單字才會使用資料包單字的音檔，所以ます形不會播成辭書形。資料夾裡有 `ATTRIBUTION.audio.md` 時，「關於與資料來源」頁面會顯示它和音檔數量；有清單卻沒有出處檔時，頁面上會提醒。app 啟動時會檢查資料包指定的音檔，並把缺少的寫進日誌。

## 用開放資料製作資料包

`task pack-open` 會下載 JMdict、KANJIDIC2、Tatoeba 和開放的 JLPT 單字表，並在 `./tmp/open-pack` 產生 `words.json`、`kanji.json`、`particles.json`、`cloze.json`、`grammar-examples.json` 和 `ATTRIBUTION.md`。

```sh
task pack-open                    # 英文意思
task pack-open -- --lang=zh-TW    # 有繁體中文意思時優先使用
task run-web -- --data-dir=./tmp/open-pack
```

產生的資料沿用原始資料的授權（JMdict 和 KANJIDIC2 是 CC BY-SA 4.0，Tatoeba 是 CC BY 2.0 FR，JLPT 單字表是 CC BY），和 app 程式碼的 MIT 授權分開，出處都寫在 `ATTRIBUTION.md`。下載的檔案會快取在 `./tmp/jmdict-cache`。KANJIDIC2 仍然使用 2010 年以前的四級 JLPT 分級，所以舊制 2 級會對應到 N2，也沒有漢字會標成 N3。

GitHub Actions 的 **Open data pack** 工作流程每週一會製作中英兩種語言的資料包，也可以手動執行，並用 `TestOpenDataPackSmoke` 檢查。資料包不會 commit，也不會發布。要檢查自己做的資料包，請執行（路徑必須是絕對路徑）：

```sh
NIHONGO_SMOKE_DATA_DIR="$PWD/tmp/open-pack" \
  go test ./core/webapp -run '^TestOpenDataPackSmoke$' -count=1 -v
```

資料包比較小時，可以用 `NIHONGO_SMOKE_MIN_WORDS`、`_KANJI`、`_PARTICLES`、`_CLOZE` 和 `_GRAMMAR` 調低預期的數量。

## 用自己的 Anki 牌組製作資料包

這些工具是給你自己擁有的牌組用的，產生的檔案請自己留著，不要公開。

```sh
# 從 .apkg 牌組取出單字和去除重複的 mp3 音檔
task pack-anki -- --data-dir=./tmp/data-pack --audio-dir=./tmp/audio /path/to/*.apkg
# 從 words.json 找出助詞題和例句填空題
task gen-particles -- --data-dir=./tmp/data-pack
task gen-cloze -- --data-dir=./tmp/data-pack
task run-web -- --data-dir=./tmp/data-pack --audio-dir=./tmp/audio
```

`cmd/pack-anki` 會用 OpenCC 把意思轉成繁體中文，並依內容替音檔命名，所以相同的音檔只會存一份。

## 用 VOICEVOX Nemo 產生音檔資料包

`cmd/gen-open-audio` 會產生上面說的清單結構，來源是內建內容、選用的資料包，以及你選擇加入的課本檔案。它分三個步驟執行，需要 ffmpeg 和 ffprobe。`render` 還需要你自己啟動的 [VOICEVOX Nemo](https://voicevox.hiroshiba.jp/nemo/) 引擎，預設連到 `http://127.0.0.1:50121`，並使用 10005 號聲音樣式。

```sh
# 1. 把要合成的內容列到 audio-plan.jsonl
task audio-plan -- --data-dir=./tmp/open-pack --scope=n5
# 2. 合成並把音量調整到 -16 LUFS、true peak 不超過 -1 dBTP，再寫出
#    audio-manifest.json、SHA256SUMS 和 ATTRIBUTION.audio.md
task audio-render-nemo -- --audio-dir=./tmp/open-audio --cache-dir=./tmp/audio-cache
# 3. 離線檢查清單、檢查碼、mp3 格式和音量
task audio-verify -- --audio-dir=./tmp/open-audio --data-dir=./tmp/open-pack
task run-web -- --data-dir=./tmp/open-pack --audio-dir=./tmp/open-audio
```

- `plan` 可以用 `--levels`（或 `--scope`）、`--kinds`、`--books` 和 `--lessons` 篩選。唸法的假名相同時，資料包單字和課本單字會共用一個音檔，也可以用 `--overrides` 修正個別項目的發音。`--dry-run` 只印出數量。
- `render` 把建置快取和失敗的項目放在 `--cache-dir`，這個資料夾必須在 `--audio-dir` 之外。沒變的音檔會略過，也可以用 `--retry-failed` 接著做完。`--prune` 會移除已經不在計畫裡的音檔。
- `verify` 會檢查檔案大小、SHA-256、`SHA256SUMS`、mp3 格式和音量；如果有指定資料包或課本檔案，也會檢查音檔是否齊全。

所有參數請執行 `go run ./cmd/gen-open-audio <step> -h` 查看。

`gen-open-audio` 和其他程式碼一樣採用 MIT 授權，但 VOICEVOX Nemo 的[使用條款](https://voicevox.hiroshiba.jp/nemo/term/)不是開放授權：只要標示 **VOICEVOX Nemo**，商業和非商業用途都可以使用它的語音，但禁止拿來做機器學習。`ATTRIBUTION.audio.md` 裡有這段標示，app 也會顯示在「關於與資料來源」頁面，所以請把它和音檔放在一起。`render` 會在這個檔案和 `audio-manifest.json` 裡，把 Nemo 音檔資料包標示為「Private / Do not redistribute」（私人使用，請勿散布）。

用課本檔案產生的音檔（`--courses-dir`、`--course-file`，或 `course_word` 和 `course_example` 這兩種類型）含有那本課本的句子，`audio-manifest.json` 也會記下文字。`render` 會把它們列在另外的 `user_course` 項目，同樣標示為私人使用。這種音檔資料包請和課本一樣留著自己用：不要 commit、不要附在版本發布裡，也不要公開。

## 用 VOICEVOX 產生假名音檔

`cmd/gen-kana-audio` 會用本機的 VOICEVOX ENGINE 和 ffmpeg 合成 127 個假名音檔，並寫出 `kana-audio.json`：

```sh
task voicevox        # 用 Docker 啟動引擎，等到 :50021/version 有回應
task gen-kana-audio -- --data-dir=./tmp/data-pack --audio-dir=./tmp/audio
task voicevox-down
```

如果要公開這樣產生的音檔，請遵守 VOICEVOX 的使用條款和各個聲音的標示規定，見 [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md)（英文）。
