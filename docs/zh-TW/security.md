# 安全

這一頁寫給架設伺服器、而且別人連得到的人。這裡假設攻擊者知道網址，也讀過原始碼，因為這兩樣都很容易取得。下面的保護都不靠保密這兩件事。

要回報程式碼的安全問題，請依照[安全政策](https://github.com/omegaatt36/nihon-go-fsrs/security/policy)（英文）。

## 伺服器會做什麼

| 有人想要 | 什麼會擋下他 |
|---|---|
| 猜一次性登入碼 | 登入碼是 8 個隨機字元，只能用一次，5 分鐘內有效，每個用戶端每分鐘最多試 30 次。 |
| 用自己的 Google 帳號進來 | 沒有人連結或核准的帳號什麼都打不開。伺服器會檢查 Google 回覆的簽章、對象、簽發者、時間，以及是不是同一個瀏覽器發起的。 |
| 在等候核准時偷看內容 | 申請加入不會產生登入狀態，所以要求任何內容都會和陌生人一樣被拒絕。 |
| 灌爆申請名單 | 每個用戶端每小時 5 次、同時最多 20 筆等候，14 天後刪除。 |
| 變成管理者 | 只由伺服器設定的 `ADMIN_USER_ID` 決定，而且每次管理請求都會檢查。 |
| 誘騙管理者的瀏覽器按下按鈕 | 從其他網站送來的請求會被拒絕，除了 Telegram 網頁版，其他網站也不能把 app 放進框架裡。 |
| 繼續使用已停用的帳號 | 停用時會刪除它的登入狀態、登入碼、通知和 AI 助理的權杖，而且每次請求都會重新讀取權限。 |
| 從資料庫的副本讀出機密 | 登入 cookie、登入碼和權杖都只存雜湊值。學習進度和電子郵件地址是可以讀的，所以請保護好資料庫和備份。 |

## 你要負責什麼

- 只用 HTTPS 提供 app，不要讓任何人繞過代理連進來。
- 設定 `ALLOWED_USER_IDS`。沒有設定時，任何人都能用訪客身分使用 app。
- 告訴伺服器[哪些代理是你的](self-hosting.md#放在反向代理後面)。否則一個用戶端試錯的次數會算在所有人頭上，安全紀錄裡也只會看到代理的位址。
- 保護好能以管理者身分登入的帳號：你的 Google 帳號、Telegram 帳號，以及「設定 > 已登入的裝置」裡的每台裝置。拿到已登入裝置的人就能打開管理後台。
- 不要讓 [Prometheus 指標的連接埠](configuration.md#prometheus-指標)和資料庫暴露在網際網路上，有新版本時請更新。

有些事在管理後台處理了也收不回來：瀏覽器已經下載的音檔，以及已經開始的 Live 語音對話，最多還能持續 15 分鐘。每個帳號能匯入多少課本也沒有上限，所以請只核准你信得過的人。

## 安全紀錄

伺服器把日誌寫到標準輸出，每行是一個 JSON 物件。`msg` 是 `security event` 的那幾行，是給會封鎖位址的工具看的：

```json
{"time":"2026-12-01T12:00:00.000000000Z","level":"WARN","msg":"security event","event":"sign_in_failed","reason":"code","client_ip":"203.0.113.7"}
```

欄位就只有這些，絕不會包含登入碼、權杖、電子郵件地址或帳號。下面的名稱是固定的：之後的版本可能會增加，但不會改名。

| `event` | `reason` | 發生了什麼 |
|---|---|---|
| `sign_in_failed` | `code` | 一次性登入碼錯誤、用過或過期。 |
| `sign_in_failed` | `telegram` | Telegram 的登入資料無效或是偽造的。 |
| `sign_in_failed` | `provider` | 從 Google 或其他登入服務回來的登入結果無效。 |
| `sign_in_failed` | `not_allowed` | 登入本身是真的，但那個帳號不能使用這台伺服器。 |
| `rate_limited` | `code`、`provider`、`guest`、`join`、`oauth` | 用戶端超過上限，依序是：登入碼、透過登入服務登入、新訪客、申請加入、AI App 連線。 |
| `join` | `requested`、`repeated`、`queue_full` | 有人申請加入、重複申請，或因為等候的人太多而被拒絕。 |
| `admin_denied` | `not_admin` | 已登入但不是管理者的帳號呼叫了管理用的網址。 |

AI 助理的權杖過期時不會記在這裡，因為正常使用時就會發生。

## 用 CrowdSec 封鎖位址

[CrowdSec](https://www.crowdsec.net) 會讀取日誌，封鎖行為異常的位址，和 fail2ban 類似。app 自己的上限能拖慢攻擊者，CrowdSec 則能在代理或防火牆就擋下他們，而且對你架設的所有服務都有效。

開始之前，請先確認日誌裡的 `client_ip` 是訪客的位址，而不是代理的。如果是代理的位址，CrowdSec 會封鎖代理，等於擋下所有人。

告訴 CrowdSec 日誌在哪裡，並加上標籤 `type: nihon-go-fsrs`。用 Docker 時，寫在 `/etc/crowdsec/acquis.d/nihon-go-fsrs.yaml`：

```yaml
source: docker
container_name:
  - nihon-go
labels:
  type: nihon-go-fsrs
```

用 CrowdSec 的 Helm chart 時，把 pod 加到 `agent.acquisition`，並設定 `program: nihon-go-fsrs`，再把下面兩個檔案放在 `config.parsers.s01-parse` 和 `config.scenarios` 底下。

解析器放在 `/etc/crowdsec/parsers/s01-parse/nihon-go-fsrs.yaml`：

```yaml
name: local/nihon-go-fsrs-logs
description: Parse nihon-go-fsrs security events
filter: "evt.Parsed.program == 'nihon-go-fsrs' && JsonExtract(evt.Parsed.message, 'msg') == 'security event'"
onsuccess: next_stage
statics:
  - meta: service
    value: nihon-go-fsrs
  - meta: log_type
    expression: JsonExtract(evt.Parsed.message, 'event')
  - meta: sub_type
    expression: JsonExtract(evt.Parsed.message, 'reason')
  - meta: source_ip
    expression: JsonExtract(evt.Parsed.message, 'client_ip')
  - target: evt.StrTime
    expression: JsonExtract(evt.Parsed.message, 'time')
```

情境放在 `/etc/crowdsec/scenarios/nihon-go-fsrs.yaml`：

```yaml
type: leaky
name: local/nihon-go-fsrs-sign-in
description: Many failed sign-ins to nihon-go-fsrs
filter: "evt.Meta.service == 'nihon-go-fsrs' && evt.Meta.log_type == 'sign_in_failed'"
groupby: evt.Meta.source_ip
capacity: 10
leakspeed: 1m
blackhole: 5m
labels:
  service: nihon-go-fsrs
  remediation: true
---
type: leaky
name: local/nihon-go-fsrs-flood
description: Many refused or repeated requests to nihon-go-fsrs
filter: "evt.Meta.service == 'nihon-go-fsrs' && evt.Meta.log_type in ['rate_limited', 'join', 'admin_denied'] && evt.Meta.sub_type != 'oauth'"
groupby: evt.Meta.source_ip
capacity: 10
leakspeed: 1m
blackhole: 5m
labels:
  service: nihon-go-fsrs
  remediation: true
```

第一個情境會封鎖短時間內登入失敗超過 10 次的用戶端，打錯幾次字不會有事。第二個針對一直超過上限或不斷申請加入的用戶端；它會略過 AI App 的上限，因為那些 App 共用背後公司的位址。

重新載入 CrowdSec，故意輸入一次錯的登入碼，再確認它看得懂那一行：

```sh
cscli explain --type nihon-go-fsrs --log '<the line from the log>'
```

如果想測試真的封鎖，請先把自己的位址加進 CrowdSec 的允許名單。
