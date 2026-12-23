# 開始使用

這一頁說明怎麼在自己的電腦上執行 nihon-go-fsrs，並使用一個本機帳號。要架成別人也連得到的伺服器，請接著看[自架](self-hosting.md)。

## 執行容器映像檔

每個正式版本都有多平台映像檔（`linux/amd64` 和 `linux/arm64`），放在 `ghcr.io/omegaatt36/nihon-go-fsrs`。裡面是 `cmd/bot` 執行檔，沒有設定 Telegram bot token 時只會執行網頁 app。

```sh
docker run --rm -p 127.0.0.1:7003:7003 \
  -e LOCAL_USER_ID=1 -e DB_PATH=/data/nihon-go.db -e TZ=Asia/Taipei \
  -v nihon-go-data:/data \
  ghcr.io/omegaatt36/nihon-go-fsrs:latest
```

打開 <http://localhost:7003/ui/> 就能開始學習。[第一天](first-day.md)會帶你走完第一次的練習。

- `DB_PATH` 讓學習進度的資料庫放在 volume 裡。預設的 `./tmp/nihon-go.db` 在容器內，容器移除後就跟著消失。
- `LOCAL_USER_ID` 會讓**任何連得到這個連接埠的人**直接登入那個帳號。請維持只綁在 `127.0.0.1`，或在前面加上你自己的登入機制。
- 請用 `localhost`，不要用區域網路位址。登入用的 cookie 標記為 `Secure`，瀏覽器只在 HTTPS 或 localhost 上接受它。
- `TZ` 決定一天從什麼時候開始算，用在瀏覽器還沒回報時區的學習者身上。登入之後會改用每個人自己的時區。

要加入[資料包](data-pack.md)、音檔或[課本檔案](courses.md)，把那些資料夾也掛載進容器，再用 `NIHONGO_DATA_DIR`、`NIHONGO_AUDIO_DIR` 和 `NIHONGO_COURSES_DIR` 指定位置。

## 從原始碼編譯

你需要 Go（版本見 `go.mod`）、Node.js 22 以上和 npm（CI 使用 26），以及 [go-task](https://taskfile.dev/)。Node.js 只在建置前端時用到，前端會內嵌在執行檔裡。

```sh
task build    # 先建置前端，再產生 build/web 和 build/bot
mkdir -p tmp
BOT_TOKEN= TZ=Asia/Taipei ./build/bot \
  --local-user-id=1 --ui-listen=127.0.0.1:7003 --db-path=./tmp/nihon-go.db
```

接著打開 <http://localhost:7003/ui/>。

## 開發用伺服器

要修改程式碼時，`task run-web` 會建置前端，並以開發模式在 7003 連接埠啟動 `cmd/web`。終端機會印出一次性登入碼，在終端機輸入 `otp` 可以再拿一個。不需要 Telegram bot。

```sh
task run-web
task run-web -- --data-dir=./tmp/open-pack   # 搭配資料包
task run-web-clean                           # 清空資料庫重新開始
```

送出 pull request 前要通過哪些檢查，請看 [CONTRIBUTING.md](../../CONTRIBUTING.md)（英文）。

## 不加任何檔案就有的內容

什麼都不加，app 就有：

- 五十音表，可以練手寫，並由瀏覽器朗讀；
- 為本專案撰寫的約 200 個入門單字和約 100 個 N5 漢字；
- 用這些單字練的動詞和形容詞變化，以及數字和量詞；
- 34 個 N5 文法點（要有資料包的例句才能出題）；
- 12 篇原創分級短文，以及 Global Voices 日本語的文章來源；
- 用已載入內容組成的 JLPT 形式模擬考；
- 你匯入的課本。

助詞題、例句填空、N1 到 N4 單字和文法例句都來自資料包。[資料包](data-pack.md)說明怎麼用 `task pack-open` 從開放資料做出一份。

## 接下來

- [匯入課本](courses.md)，讓首頁跟著你上到的那一課。
- 用自己的 Gemini API 金鑰[開啟 AI 功能](features.md#ai-功能)。
- [架到伺服器上](self-hosting.md)，在手機上使用，或和其他人一起用。
- 有東西不能用時，[查查看你看到的訊息](troubleshooting.md)。
