# 自架

nihon-go-fsrs 只有一個行程和一個 SQLite 檔。這一頁先把它架到別人連得到的伺服器上，再說明誰可以登入、怎麼升級，以及怎麼備份。這裡提到的每一項設定都列在[設定](configuration.md)。

## 用 Docker Compose 安裝

你需要一台裝好 Docker Compose 的伺服器，以及一個指向它的網域。

### 寫好兩個檔案

開一個新資料夾，把下面的內容存成 `compose.yaml`：

```yaml
services:
  nihon-go:
    image: ghcr.io/omegaatt36/nihon-go-fsrs:${NIHON_GO_VERSION:-latest}
    restart: unless-stopped
    ports:
      - "127.0.0.1:7003:7003"
    env_file: .env
    environment:
      DB_PATH: /data/nihon-go.db
    volumes:
      - ./data:/data
```

再把設定存成同一個資料夾裡的 `.env`：

```sh
# 可以登入的帳號。留空的話，任何人都能用訪客身分進來。
ALLOWED_USER_IDS=1
# 看得到管理後台的帳號。
ADMIN_USER_ID=1
# app 前面有一層反向代理。
TRUST_FORWARDED_FOR=true
REMINDER_ENABLED=true
TZ=Asia/Taipei
```

### 啟動並登入

1. 在那個資料夾執行 `docker compose up -d`。學習進度會存在 `data/`。
2. 在 7003 連接埠前面放一個提供 HTTPS 的反向代理，因為瀏覽器只有在 HTTPS 或 `localhost` 上才會保留登入狀態。下面是 [Caddy](https://caddyserver.com/) 的完整設定，它也會自動取得憑證。
3. 執行 `docker compose exec nihon-go /nihon-go-fsrs sign-in-code`。
4. 打開 `https://nihongo.example.com/ui/`（換成你的網域），在 5 分鐘內輸入登入碼。

```text
nihongo.example.com {
	reverse_proxy 127.0.0.1:7003
}
```

如果代理也在 Docker 裡執行，它連不到伺服器的 `127.0.0.1`。請讓兩者使用同一個 Docker 網路，把代理指向 `nihon-go:7003`，並拿掉 `ports`。

你現在是帳號 1，也是管理者。要給另一個人帳號，先在 `ALLOWED_USER_IDS` 加上一個還沒有人用的數字，執行 `docker compose up -d`，再把 `sign-in-code --user-id=2` 印出的登入碼傳給對方。每個人都可以把 app [裝到手機上](features.md#放到主畫面)。

### 帶著試用時的進度過來

[開始使用](getting-started.md)把進度存在 Docker volume 裡，用的也是帳號 1。想在這裡接著用，請先停止那個容器，並在第一次執行 `docker compose up -d` 之前把 volume 複製過來：

```sh
docker run --rm -v nihon-go-data:/from:ro -v "$PWD/data:/to" alpine cp -a /from/. /to/
```

### 加上你需要的

把設定寫進 `.env`，資料夾加到 `volumes` 底下，再執行一次 `docker compose up -d`。

| 想加的 | `.env` 裡 | `volumes` 底下 |
|---|---|---|
| [資料包](data-pack.md) | `NIHONGO_DATA_DIR=/pack` | `./pack:/pack:ro` |
| [音檔](data-pack.md#音檔資料夾) | `NIHONGO_AUDIO_DIR=/audio` | `./audio:/audio:ro` |
| [你的課本](courses.md) | `NIHONGO_COURSES_DIR=/courses` | `./courses:/courses:ro` |
| [AI 功能](#ai-功能) | `GEMINI_API_KEY` | |
| [用 Google 登入](#用-google-登入) | `PUBLIC_URL`、`OIDC_CLIENT_ID` 和 `OIDC_CLIENT_SECRET` | |
| [Telegram](#搭配-telegram-執行) | `BOT_TOKEN` 和 `WEB_APP_URL` | |

## 誰可以登入

| 設定 | 誰可以登入 |
|---|---|
| `LOCAL_USER_ID=<id>` | 所有連得到伺服器的人，都使用這一個帳號。適合只在 localhost 或放在你自己的登入機制後面的個人伺服器。沒有其他帳號時，登入頁不會要求登入碼。 |
| 不用設定 | 拿到[一次性登入碼](#一次性登入碼)的人，登入產生那組登入碼的帳號。 |
| 有設定 `OIDC_CLIENT_ID` | 另外加上已經連結 [Google 帳號](#用-google-登入)（或其他登入服務的帳號）的學習者。 |
| `BOT_TOKEN` 和 `WEB_APP_URL` | 另外加上 Telegram 使用者，可以在 Mini App 裡登入。bot 的 `/otp` 指令也會給登入碼。 |
| 有設定 `ALLOWED_USER_IDS` | 只有名單上的帳號 ID，以及[管理者核准的帳號](#讓別人申請加入)，不論用哪種方式登入都一樣。 |
| `ALLOWED_USER_IDS` 留空 | 任何人。沒登入的訪客可以用臨時的訪客身分繼續。 |

瀏覽器或安裝好的 app 登入後，會保持登入到最後一次開啟 app 的 90 天後。學習者可以在「設定 > 已登入的裝置」看到自己的裝置，並逐台登出，馬上生效。從 Telegram 開啟的登入只保留一天，因為每次打開 Mini App，Telegram 都會重新登入。

### 一次性登入碼

這裡沒有密碼。新的瀏覽器用登入碼登入，每組只能用一次，5 分鐘內有效，會登入產生它的那個帳號。登入碼可以這樣取得：

- **已登入的裝置**：「設定 > 已登入的裝置 > 新增裝置」。
- **伺服器**，用在第一台裝置，或已經沒有任何裝置登入時：執行下面的 `sign-in-code` 指令。
- **Telegram bot**，有執行時傳送 `/otp`。

```sh
docker compose exec nihon-go /nihon-go-fsrs sign-in-code
```

指令會打開和伺服器相同的 `DB_PATH`，伺服器不用停止。登入碼對應的帳號依序是 `ADMIN_USER_ID`、`LOCAL_USER_ID`，都沒有設定時就是唯一的那個帳號；有好幾個帳號時，請加上 `--user-id=<id>`。伺服器還沒有任何帳號時，會使用帳號 1。每個用戶端每分鐘最多可以嘗試 30 次登入碼。

### 用 Google 登入

這項功能預設關閉，要先在 Google 建立你自己的用戶端。

1. 在 Google Cloud 主控台打開 [Google Auth Platform](https://console.cloud.google.com/auth/clients)，如果要求填寫 **Branding**，先填好。
2. 建立類型為 **Web application** 的用戶端。在 **Authorized redirect URIs** 加入你的公開網址，後面接上 `/ui/auth/callback`，例如 `https://nihongo.example.com/ui/auth/callback`，必須一字不差。
3. 把 `PUBLIC_URL` 設成公開網址，例如 `https://nihongo.example.com`，再把 `OIDC_CLIENT_ID` 和 `OIDC_CLIENT_SECRET` 設成 Google 給你的值。

app 只向 Google 要求帳號的識別碼和電子郵件地址，所以不需要通過 Google 的應用程式驗證，也不用列出測試使用者。

光有 Google 帳號還不能登入。學習者要先用其他方式登入，再到「設定 > 已登入的裝置」連結。沒有人連結的帳號會被拒絕，除非你[讓別人申請加入](#讓別人申請加入)；允許名單也照樣適用。在 Telegram 裡不會出現這個按鈕，因為 Google 不允許在那裡登入。

其他 OpenID Connect 登入服務也可以用，把 `OIDC_ISSUER` 設成它的位址就行。

### 讓別人申請加入

設定 `JOIN_REQUESTS_ENABLED=true` 之後，登入頁會多一個按鈕，讓沒有帳號的人用自己的 Google 帳號申請，再由你決定要不要讓他們加入。這項功能預設關閉，而且要同時設定下面幾項，伺服器才會啟動：

- [用 Google 登入](#用-google-登入)，或其他登入服務；
- `ALLOWED_USER_IDS`，因為沒有它的話，任何人都能用訪客身分進來；
- `ADMIN_USER_ID`，而且必須在上面那份名單裡。

1. 對方按下按鈕，在 Google 登入。伺服器只會記下對方的 Google 識別碼和電子郵件地址，不會給帳號或登入狀態，也不會讓對方看到任何內容。
2. 你從首頁的**管理**連結打開管理後台，核准或婉拒。如果登入服務沒有驗證過那個電子郵件地址，頁面會提醒你，因為那個地址可能是隨便填的。有新的申請時，app 不會通知你。
3. 核准之後，對方用一般的登入按鈕登入。新帳號一開始沒有 AI 功能和音檔，要給哪一項由你開啟。

每個用戶端每小時最多申請 5 次，同時最多 20 筆申請在等候。沒有處理的申請會在 14 天後刪除，被婉拒的人 30 天內不能再申請。

**核准和允許名單**會合併計算：

| 帳號 | 可以登入嗎 | AI 和音檔 |
|---|---|---|
| 在 `ALLOWED_USER_IDS` 上 | 可以，和以前一樣 | 開啟，除非你關掉 |
| 在管理後台核准 | 可以 | 關閉，除非你開啟 |
| 兩者都有 | 可以，就算從其中一邊移除也一樣 | 依照管理後台的設定 |
| 已停用 | 不行，就算在 `ALLOWED_USER_IDS` 上也一樣 | 都不能用 |

之後把 `JOIN_REQUESTS_ENABLED` 關掉，只會停止接受新的申請。已經核准的人會保留帳號，直到你停用他們。

### 訪客

訪客的登入狀態保留 7 天，之後訪客的進度會清除，也不能轉移到帳號。每個用戶端建立新訪客的頻率有上限。

同時設定 `LOCAL_USER_ID` 和 `ALLOWED_USER_IDS` 時，本機帳號的 ID 必須在名單上。設定了 `ALLOWED_USER_IDS` 之後，`/ui/static/audio/` 底下的音檔也只提供給已登入的人。

## 搭配 Telegram 執行

1. 用 [@BotFather](https://t.me/BotFather) 建立一個 bot，並保管好它的 token。
2. 照[上面的步驟](#啟動並登入)用公開網址以 HTTPS 提供 app，因為 Telegram 只會透過 HTTPS 開啟 Mini App。
3. 設定 `BOT_TOKEN`，並把 `WEB_APP_URL` 設成 app 的公開網址，要包含 `/ui/` 路徑，例如 `https://nihongo.example.com/ui/`。
4. 把 `ALLOWED_USER_IDS` 設成可以使用的 Telegram 使用者 ID，用逗號分隔。只有真的要開放訪客使用時才留空。
5. 需要的話，把 `ADMIN_USER_ID` 設成你自己的 ID。

bot 收到 `/start` 會回覆一個開啟 Mini App 的按鈕，收到 `/otp` 會給一組從瀏覽器登入用的一次性登入碼。每次啟動時都會更新指令選單。使用者的 Telegram 語言不是英文也不是繁體中文時，bot 會用 `BOT_LOCALE`（`en` 或 `zh-TW`）指定的語言。

Telegram 網頁版會把 Mini App 放在 iframe 裡。請轉送 `X-Nihongo-Embedded` 這個請求標頭，這樣在 iframe 裡用 HTTPS 登入時，才會收到 `SameSite=None` 的分區 cookie；直接開啟時的登入則維持 `SameSite=Lax`。如果瀏覽器擋下 cookie，請直接打開 app 的 HTTPS 網址，再要一組新的登入碼。bot 會先顯示登入碼已使用，之後瀏覽器才會送回 cookie。

## 管理者

`ADMIN_USER_ID` 會讓這一個帳號的首頁出現**管理**連結。誰是管理者只由這項設定決定，在 app 裡無法指定。管理者可以：

- 核准或婉拒[加入申請](#讓別人申請加入)；
- 查看每個帳號有幾台裝置、最近什麼時候使用；
- 開啟或關閉某個帳號的 AI 功能和音檔；
- 把某個帳號從所有裝置登出，對方可以再登入；
- 停用帳號。它的裝置、通知、登入碼和連接的 AI 助理會立刻失效，學習進度會保留，之後可以恢復；
- 查看提醒狀態，以及手動傳送提醒。

管理者對帳號做過的處理會在頁面上保留一年。最近的 Live 語音對話紀錄可以透過 API 查看。管理者就算沒有允許名單也能使用 AI 功能，Live 對話也沒有每日上限。留空或格式錯誤時，管理功能會維持關閉，只在日誌裡留下紀錄。

## 提醒

`REMINDER_ENABLED=true` 會啟動每日提醒，有沒有 Telegram bot 都可以。瀏覽器通知只需要 HTTPS，不用另外設定：伺服器第一次啟動時會產生自己的金鑰，存在資料庫裡，所以還原備份後，每台裝置仍然收得到通知。伺服器必須能連到網路上各家瀏覽器的推播服務。學習者要先在 app 的設定裡開啟提醒，而且帳號沒有被允許名單擋下，才會收到提醒。想知道某台裝置收不收得到，可以[傳送測試通知](troubleshooting.md#確認通知能不能用)。

## 放在反向代理後面

頻率限制和[安全紀錄](security.md#安全紀錄)需要知道用戶端是誰。放在代理後面時，所有連線看起來都來自代理，所以不設定下面其中一項的話，所有訪客會共用同一個上限：

| app 前面有什麼 | 設定 |
|---|---|
| 什麼都沒有 | 不用設定。 |
| 一層會設定 `X-Forwarded-For` 的代理 | `TRUST_FORWARDED_FOR=true` |
| 好幾層，例如 CDN 後面再接 ingress | `TRUSTED_PROXIES`，填上每一層的位址和網段 |

`TRUSTED_PROXIES` 會從 `X-Forwarded-For` 的最後面往前看，取第一個不在名單上的位址。如果是 CDN 後面接 Kubernetes ingress，請填 ingress 連過來時使用的 pod 網段，以及 CDN 公布的網段。請確認沒有人能繞過代理直接連進來，名單上也不要放其他位址，因為從名單上的位址連進來的人，可以謊稱自己是任何位址。

把伺服器開放到網際網路之前，請先看[安全](security.md)。

## AI 功能

設定 `GEMINI_API_KEY` 就會開啟。管理者可以使用；設定了 `ALLOWED_USER_IDS` 時，已登入的學習者也可以使用，除非管理者關掉了那個帳號的 AI；訪客一律不能使用。`cmd/web --dev-mode` 會提供給開發用的使用者。如果是用 `LOCAL_USER_ID` 的個人伺服器，把同一個 ID 也填進 `ALLOWED_USER_IDS`（或 `ADMIN_USER_ID`）就能使用。每項功能都有每人每日上限，設成 `0` 會關閉那項功能。詳見[功能](features.md#ai-功能)和[隱私與資料流向](privacy.md)。

## 升級

1. 看看你的版本之後，每一次[發布](https://github.com/omegaatt36/nihon-go-fsrs/releases)改了什麼。
2. [備份資料庫](#備份)。
3. 如果 `.env` 裡有設定 `NIHON_GO_VERSION`，改成新的版本。
4. 下載新的映像檔並重新啟動：

```sh
docker compose pull && docker compose up -d
```

用 `docker compose logs --tail=20` 可以看到有沒有成功啟動，沒有的話請看[疑難排解](troubleshooting.md#伺服器沒有啟動)。新版本第一次啟動時會更新資料庫。

`compose.yaml` 會使用最新的發布版本，但只有在你執行 `pull` 時才會更新。想固定在某個版本，就在 `.env` 裡設定，例如 `NIHON_GO_VERSION=v0.1.18`。

**沒有備份就回不去舊版本**。如果無法辨識資料庫，或資料庫結構版本太新，程式會拒絕啟動。早期版本可能在沒有警告的情況下開啟不相容的資料庫。要回到舊版本，請把 `NIHON_GO_VERSION` 設成舊的版本，再[還原升級前的備份](#還原備份)。

更新資料庫結構前，伺服器會先在 `data/backups/nihon-go.db/` 建立一份 SQLite 快照，並在紀錄中列出路徑。請預留完整複本和升級所需的空間。備份失敗時，程式會在更新前停止啟動。伺服器保留最近三組升級前後版本各自最新的快照。全新安裝或資料庫結構版本相同時，啟動不會產生快照。

要回到舊版，請先停止服務，依照[還原備份](#還原備份)的步驟，使用升級前的快照和對應的映像檔。還原會捨棄備份後寫入的資料。請另外在其他機器上備份，以免儲存裝置故障。

## 資料存放

| 內容 | 位置 | 說明 |
|---|---|---|
| 學習進度資料庫 | `DB_PATH`（預設 `./tmp/nihon-go.db`） | WAL 模式的 SQLite。啟動時會執行資料庫遷移，請把檔案放在會保留的 volume 上。 |
| 資料包 | `NIHONGO_DATA_DIR` | 唯讀的 JSON 檔，啟動時讀取一次。見[資料包](data-pack.md)。 |
| 音檔 | `NIHONGO_AUDIO_DIR` | 每次請求時從磁碟讀取，不會內嵌在執行檔裡。 |
| 課本檔案 | `NIHONGO_COURSES_DIR` | 每次啟動時匯入到一個帳號。見[匯入課本](courses.md)。 |

資料庫裡有學習者的 FSRS 進度、作答紀錄、偏好設定、匯入的課本、存下的訂正、AI 用量計數，以及 Live 語音對話的逐字稿。請把它當成個人資料保護。

### 備份

app 執行中只複製 `nihon-go.db`，可能會漏掉最近的作答，因為 SQLite 會先把它們放在另一個檔案裡（WAL 模式）。請用 `sqlite3` 指令備份，app 不用停止：

```sh
mkdir -p backup
sudo sqlite3 data/nihon-go.db ".backup 'backup/nihon-go-$(date +%F).db'"
```

沒有 `sqlite3` 的話，先執行 `docker compose stop`，複製整個 `data/` 資料夾，再執行 `docker compose start`。`compose.yaml`、`.env`，以及你自己的資料包、音檔和課本資料夾，也請和備份一起存到另一台機器上。`.env` 裡有你的金鑰，備份的那一份也要保護好。

### 還原備份

這會用備份裡的進度取代伺服器上的進度。如果是新的伺服器，請先寫好那兩個檔案、建立 `data/`，再從 `cp` 那一行開始。

```sh
docker compose stop
mkdir replaced
sudo mv data/nihon-go.db* replaced/
sudo cp backup/nihon-go-2026-12-01.db data/nihon-go.db
docker compose up -d
```

`*` 不能省略：留下來的 `-wal` 或 `-shm` 檔屬於舊的資料庫，可能會弄壞還原後的資料庫。打開 app 確認進度沒問題之後，再刪除 `replaced/`。

## 該用哪個執行檔

| 執行檔 | 用途 |
|---|---|
| `cmd/bot` | 正式部署。執行網頁 app，設定了 `BOT_TOKEN` 時也執行 Telegram bot。容器映像檔裡的就是這一個。 |
| `cmd/web` | 本機開發。只執行網頁 app，另外提供 `--dev-mode`，從終端機取得登入碼。 |

兩者都在 `UI_LISTEN`（預設 `:7003`）的 `/ui/` 底下提供 app，健康檢查用 `GET /ui/health`。bot 使用 long polling，所以不需要對外開放 webhook。
