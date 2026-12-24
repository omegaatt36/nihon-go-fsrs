# 設定

`cmd/bot` 和 `cmd/web` 的每一項設定都可以用參數或環境變數指定，兩者都有時以參數為準。執行檔加上 `--help` 會列出同一份清單。如果有參數沒列在這一頁，或表格裡少了它的環境變數、別名或預設值，`go test ./cmd/...` 會失敗。

**執行檔**一欄表示哪個執行檔有這個參數，「兩者」是指 `cmd/bot` 和 `cmd/web` 都有。容器映像檔執行的是 `cmd/bot`。

`cmd/english-web` 的參數請看[英文版原型的說明](../english-prototype.md#flags)（英文）。它預設綁在 `127.0.0.1:7004`，一鍵登入只能用在 loopback 位址。

## 伺服器與資料存放

| 參數 | 環境變數 | 預設值 | 執行檔 | 說明 |
|---|---|---|---|---|
| `--metrics-listen` | `METRICS_LISTEN` | | 兩者 | 另外提供 [Prometheus 指標](configuration.md#prometheus-指標)的位址。留空就不開啟。 |
| `--ui-listen` | `UI_LISTEN` | `:7003` | 兩者 | 網頁伺服器綁定的位址。app 在 `/ui/` 底下。 |
| `--db-path` | `DB_PATH` | `./tmp/nihon-go.db` | 兩者 | 存放學習進度的 SQLite 資料庫。設成 `:memory:` 則用完即丟。 |
| `--data-dir` | `NIHONGO_DATA_DIR` | | 兩者 | 選用的[資料包](data-pack.md)資料夾，啟動時讀取一次。 |
| `--audio-dir` | `NIHONGO_AUDIO_DIR` | | 兩者 | 放 mp3 音檔的資料夾，在 `/ui/static/audio/` 底下提供。留空時，音檔請求會回傳 404，app 改用瀏覽器語音合成。 |
| `--courses-dir` | `NIHONGO_COURSES_DIR` | | 兩者 | 放[課本](courses.md)檔案的資料夾，每次啟動時匯入。留空就關閉。 |
| `--courses-user-id` | `NIHONGO_COURSES_USER_ID` | | 兩者 | 匯入的課本屬於哪個帳號。`cmd/bot` 預設用 `ADMIN_USER_ID`，`cmd/web --dev-mode` 預設用 `DEV_USER_ID`。 |
| `--trust-forwarded-for` | `TRUST_FORWARDED_FOR` | `false` | 兩者 | 用 `X-Forwarded-For` 的最後一筆位址當作用戶端位址，用於頻率限制和[安全紀錄](security.md#安全紀錄)。只有前面剛好有一層會設定這個標頭的反向代理時才能開啟。 |
| `--trusted-proxies` | `TRUSTED_PROXIES` | | 兩者 | 你的反向代理的位址和網段，用逗號分隔，例如 `10.0.0.0/8,192.0.2.7`。`X-Forwarded-For` 裡最後一筆不在名單上的位址就是用戶端，所以[前面有 CDN 又有 ingress](self-hosting.md#放在反向代理後面) 時也適用。優先於 `TRUST_FORWARDED_FOR`。 |

`TZ` 只能用環境變數指定。瀏覽器還沒回報時區的學習者，會用它決定一天從什麼時候開始算。沒有設定時，會使用主機 `/etc/localtime` 連結到的時區；如果看不出時區名稱，就用 UTC。

## Prometheus 指標

要在本機收集指標，啟動 app 時加上 `--metrics-listen=127.0.0.1:9091`，再讓 Prometheus 抓取 `http://127.0.0.1:9091/metrics`。網頁伺服器本身不提供指標。兩個位址只要有一個無法啟動，程式就會回報錯誤並結束。

提供指標的位址沒有登入驗證，也沒有 TLS。請使用 loopback，或在私人網路裡限制只有抓取指標的程式能連到。不要把這個連接埠放到對外的反向代理上。app 不會把指標傳給任何外部服務。

| 指標 | 標籤 | 意義 |
|---|---|---|
| `study_build_info` | `version` | 建置版本，或 `dev` |
| `study_http_requests_in_flight` | | 正在處理的網頁請求 |
| `study_http_requests_total` | `method`、`route`、`status` | 已完成的網頁請求 |
| `study_http_request_duration_seconds` | `method`、`route` | 請求處理時間，採用以 `le` 累計分組的傳統直方圖 |

route 標籤使用註冊的路由樣式，對不到時是 `unmatched`。無法辨識的方法會記為 `OTHER`。指標不包含健康檢查、指標抓取請求、原始網址、帳號 ID 和學習內容。

## 登入與 Telegram

| 參數 | 環境變數 | 預設值 | 執行檔 | 說明 |
|---|---|---|---|---|
| `--bot-token` | `BOT_TOKEN` | | 兩者 | Telegram bot 的 token。在 `cmd/bot` 裡設定後也會啟動 bot，留空則只執行網頁 app，學習者用[一次性登入碼](self-hosting.md#一次性登入碼)登入。在 `cmd/web` 裡只用來驗證 Mini App 的登入。 |
| `--web-app-url` | `WEB_APP_URL` | | bot | app 的公開 HTTPS 網址，要包含 `/ui/`。設定 `BOT_TOKEN` 時必填。 |
| `--allowed-user-ids` | `ALLOWED_USER_IDS`、`ALLOWED_TELEGRAM_IDS`，別名 `--allowed-telegram-ids` | | 兩者 | 可以登入的帳號 ID，用逗號分隔；管理者核准的帳號不必列在這裡。設定之後，音檔也要登入才能取得，已登入的學習者可以使用 AI 功能。留空表示任何人都能使用，包括訪客。 |
| `--admin-user-id` | `ADMIN_USER_ID`、`ADMIN_TELEGRAM_ID`，別名 `--admin-telegram-id` | | bot | 可以使用管理功能和 AI 功能的帳號。留空或格式錯誤時，管理功能維持關閉。 |
| `--local-user-id` | `LOCAL_USER_ID` | | 兩者 | 讓每個訪客按一下就登入這個帳號，不需要 Telegram。`0` 表示關閉。連得到伺服器的人都進得去，所以請綁在 localhost，或在前面加上你自己的登入機制。有設定 `ALLOWED_USER_IDS` 時，這個 ID 必須在名單上。 |
| `--bot-locale` | `BOT_LOCALE` | `en` | bot | bot 的語言（`en` 或 `zh-TW`），用於 Telegram 語言不是這兩種的使用者，以及 app 語言設為自動的學習者收到的提醒。 |
| `--reminder-enabled` | `REMINDER_ENABLED` | `false` | bot | 執行每日提醒，用瀏覽器通知傳送，有設定 `BOT_TOKEN` 時也用 Telegram。學習者仍然要在 app 的設定裡自己開啟。 |
| `--verbose` | `VERBOSE` | `false` | bot | 輸出詳細的 Telegram 用戶端日誌。 |
| `--dev-mode` | `DEV_MODE` | `false` | web | 本機開發用：在終端機印出登入碼（輸入 `otp` 可以再拿一個），並讓開發用的使用者能用 AI 功能。 |
| `--dev-user-id` | `DEV_USER_ID` | | web | 開發用登入碼對應的帳號。 |
| `--oidc-client-id` | `OIDC_CLIENT_ID` | | 兩者 | Google 或其他 OpenID Connect 服務給的用戶端 ID。設定後，學習者可以連結那邊的帳號，並[用它登入](self-hosting.md#用-google-登入)。需要同時設定 `PUBLIC_URL`。留空表示關閉。 |
| `--oidc-client-secret` | `OIDC_CLIENT_SECRET` | | 兩者 | 和用戶端 ID 一起取得的密鑰。 |
| `--oidc-issuer` | `OIDC_ISSUER` | `https://accounts.google.com` | 兩者 | 用戶端屬於哪個登入服務。 |
| `--oidc-name` | `OIDC_NAME` | | 兩者 | 登入按鈕上的服務名稱。預設是 Google，其他服務則顯示 issuer 的主機名稱。 |
| `--join-requests-enabled` | `JOIN_REQUESTS_ENABLED` | `false` | bot | 讓沒有帳號的人用那個登入服務[申請加入](self-hosting.md#讓別人申請加入)，由管理者逐一核准。需要 `OIDC_CLIENT_ID`、`ALLOWED_USER_IDS`，以及在名單上的 `ADMIN_USER_ID`。同時設定 `LOCAL_USER_ID` 時無法啟動。 |

帳號 ID 是正整數。Telegram 帳號的 ID 就是 Telegram 使用者 ID。名稱裡有 `TELEGRAM` 的舊設定照樣能用；新舊都設定時，會用先列出的那一個，就算它是空的。

`cmd/bot sign-in-code` 會印出這台伺服器的一次性登入碼，然後結束。用 `--user-id` 指定要登入的帳號。詳見[自架](self-hosting.md#一次性登入碼)。

## AI 助理

| 參數 | 環境變數 | 預設值 | 執行檔 | 說明 |
|---|---|---|---|---|
| `--mcp-enabled` | `MCP_ENABLED` | `false` | 兩者 | 讓已登入的學習者在 **AI 助理**頁面建立權杖，並提供 `/mcp`，持有權杖的助理可以從這裡讀取該學習者的進度。助理不能更改進度；學習者可以允許助理建議句子卡片，這些建議會在錯誤本裡等學習者決定。訪客一律拿不到權杖，從 `ALLOWED_USER_IDS` 移除的學習者會立刻失去存取權。要讓網路外的助理使用，請用反向代理對外開放 `/mcp`。 |
| `--public-url` | `PUBLIC_URL` | | 兩者 | 學習者連到伺服器的位址，例如 `https://nihongo.example.com`：使用 HTTPS 且不含路徑，本機測試則可以用 `http://localhost`。搭配 `--mcp-enabled` 會開啟 OAuth，Claude 和 ChatGPT 這類 App 就能用登入的方式連接，不必貼上權杖。請用反向代理對外開放 `/mcp`、`/oauth/` 和 `/.well-known/oauth-*`。留空則只能使用個人權杖。 |
| `--mcp-oauth-client-hosts` | `MCP_OAUTH_CLIENT_HOSTS` | `claude.ai,chatgpt.com,openai.com` | 兩者 | 哪些主機的 App 可以用 OAuth 登入，用逗號分隔。App 用用戶端中繼資料文件的網址表明身分，伺服器只會抓取這些主機上的網址；會簽署權杖請求的 App，公開金鑰也只從這些主機抓取。`*` 表示允許任何公開主機，同意頁面仍然會顯示 App 的主機。 |

## AI 功能

`GEMINI_API_KEY` 留空時，所有 AI 功能都會關閉。誰可以使用，請看[自架](self-hosting.md#ai-功能)。

| 參數 | 環境變數 | 預設值 | 執行檔 | 說明 |
|---|---|---|---|---|
| `--gemini-api-key` | `GEMINI_API_KEY` | | 兩者 | Gemini API 金鑰。留空會關閉所有 AI 功能。 |
| `--gemini-text-model` | `GEMINI_TEXT_MODEL`、`GEMINI_READING_MODEL`，別名 `--gemini-reading-model` | `gemini-helium` | 兩者 | 文字模型，用於閱讀提問、跟讀評分、錯題解釋、記憶法、情境對話和 Live 對話後的整理。 |
| `--gemini-live-model` | `GEMINI_LIVE_MODEL` | `gemini-4-live` | 兩者 | Live 語音對話使用的模型。 |

每位學習者的每項功能都有每日上限，依學習者當地的日期計算並存在 SQLite 裡，所以重新啟動不會歸零。模型呼叫失敗時會退回那一次，設成 `0` 則會關閉並隱藏那項功能。

除此之外還有每小時的上限，分成每人和整個伺服器兩種。這些上限不能調整，重新啟動後會重新計算：

| 功能 | 每人 | 整個伺服器 |
|---|---|---|
| 閱讀提問 | 20 | 60 |
| 跟讀評分 | 60 | 200 |
| 錯題解釋 | 30 | 90 |
| 弱點單字記憶法 | 20 | 60 |
| 情境對話的回覆 | 60 | 180 |
| AI 短文的草稿 | 20 | 60 |
| Live 對話後的整理 | 20 | 60 |
| Live 語音對話 | | 20 |

伺服器同時最多回答兩個文字請求、評分兩段錄音。忙碌時送出的請求會收到「請稍後重試」的提示。

| 參數 | 環境變數 | 預設值 | 執行檔 | 說明 |
|---|---|---|---|---|
| `--gemini-daily-reading` | `GEMINI_DAILY_READING` | `30` | 兩者 | 每人每天的閱讀提問次數。 |
| `--gemini-daily-pronounce` | `GEMINI_DAILY_PRONOUNCE` | `60` | 兩者 | 每人每天的跟讀評分次數。 |
| `--gemini-daily-live` | `GEMINI_DAILY_LIVE` | `6` | 兩者 | 每人每天的 Live 語音對話次數，每次最多 15 分鐘。管理者不受限制；`0` 會對所有人關閉 Live。 |
| `--gemini-daily-explain` | `GEMINI_DAILY_EXPLAIN` | `50` | 兩者 | 每人每天的錯題解釋次數。 |
| `--gemini-daily-mnemonic` | `GEMINI_DAILY_MNEMONIC` | `20` | 兩者 | 每人每天的弱點單字記憶法次數。 |
| `--gemini-daily-role-play` | `GEMINI_DAILY_ROLE_PLAY` | `120` | 兩者 | 每人每天在情境對話裡得到的回覆次數。 |
| `--gemini-daily-story` | `GEMINI_DAILY_STORY` | `20` | 兩者 | 每人每天的 AI 短文草稿次數。一篇用掉一次，第一稿太難時會用掉兩次。 |

每個文字請求最多可以輸出 4,096 個 token，並要求模型少花一點篇幅思考（`thinkingLevel: low`），避免思考過程擠掉簡短的回答。如果文字模型不接受這項設定，伺服器會寫下一次警告，之後的請求都不再帶這項設定，直到重新啟動。如果 Gemini 沒有傳回可見的文字，或 JSON 回答在輸出上限處中斷，警告裡會包含結束原因、封鎖原因，以及能取得的 token 數。要判斷回答失敗是不是因為輸出上限，請先看有沒有 `MAX_TOKENS` 和很大的 `thoughtsTokenCount`。

## 離線工具

`cmd/` 底下製作和檢查資料包的工具各有自己的參數。可以用 `go run ./cmd/<tool> --help` 查看，或透過[資料包](data-pack.md)裡說明的 `task` 指令執行：

| 工具 | task 指令 | 用途 |
|---|---|---|
| `cmd/pack-jmdict` | `task pack-jmdict`、`task pack-open` | 用 JMdict、KANJIDIC2、Tatoeba 和開放的 JLPT 單字表製作開放資料包 |
| `cmd/gen-particles` | `task gen-particles` | 從資料包的 `words.json` 產生 `particles.json` |
| `cmd/gen-cloze` | `task gen-cloze` | 從資料包的 `words.json` 產生 `cloze.json` |
| `cmd/pack-anki` | `task pack-anki` | 從你自己的 Anki 牌組產生 `words.json` 和音檔 |
| `cmd/gen-kana-audio` | `task gen-kana-audio` | 用本機的 VOICEVOX ENGINE 產生假名音檔 |
| `cmd/gen-open-audio` | `task audio-plan`、`task audio-render-nemo`、`task audio-verify` | 用本機的 VOICEVOX Nemo 引擎產生含 `audio-manifest.json` 的音檔資料包 |
| `cmd/check-reading` | `task reading-check` | 檢查設定好的閱讀來源 |
