# Security

This page is for whoever runs a server that others can reach. It assumes an
attacker knows the address and has read the source, because both are easy to
get. Nothing here depends on keeping either one quiet.

To report a problem in the code, follow the
[security policy](https://github.com/omegaatt36/nihon-go-fsrs/security/policy).

## What the server does

| Someone tries to | What stops them |
|---|---|
| Guess a one-time code | 8 random characters that work once and for 5 minutes, and 30 tries a minute per client. |
| Get in with a Google account of their own | An account nobody linked or approved opens nothing. Google's answer is checked for its signature, audience, issuer, age and the browser that started it. |
| See content while they wait for approval | A request to join creates no session, so every request for content is refused as it is for a stranger. |
| Fill the request list | 5 requests an hour per client, 20 waiting at once, and deletion after 14 days. |
| Become admin | Only `ADMIN_USER_ID` in the server's configuration decides that, and it is checked on every admin request. |
| Make the admin's browser press a button | Requests that come from other sites are refused, and no other site but Telegram Web can show the app in a frame. |
| Keep using a suspended account | Suspension deletes its sessions, codes, notifications and AI assistants' tokens, and rights are read again on every request. |
| Read secrets from a copy of the database | Session cookies, codes and tokens are stored as hashes. Progress and email addresses are readable, so protect the file and its backups. |

## What is left to you

- Serve the app over HTTPS only, and let nobody reach it around the proxy.
- Set `ALLOWED_USER_IDS`. Without it anyone can use the app as a guest.
- Tell the server [which proxies are yours](self-hosting.md#behind-a-reverse-proxy).
  Otherwise one client's failed tries count against everyone, and the security
  log names your proxy.
- Protect the accounts that can sign in as admin: your Google account, your
  Telegram account and each device under **Settings > Signed-in devices**. A
  signed-in device has the admin page open to whoever holds it.
- Keep the [metrics port](configuration.md#prometheus-metrics) and the database
  off the internet, and upgrade when a release comes out.

Some things a decision on the admin page cannot take back: audio clips a browser
already downloaded, and a Live voice chat that has started, which can run on
for up to 15 minutes. There is no limit on how many courses one account
imports, so approve people you trust that far.

## The security log

The server writes its log to standard output as one JSON object per line. Lines
whose `msg` is `security event` are meant for tools that block addresses:

```json
{"time":"2026-12-01T12:00:00.000000000Z","level":"WARN","msg":"security event","event":"sign_in_failed","reason":"code","client_ip":"203.0.113.7"}
```

These are all the fields. The line never holds a code, token, email address or
account. The names below are stable: later versions may add some, and will not
rename these.

| `event` | `reason` | What happened |
|---|---|---|
| `sign_in_failed` | `code` | A one-time code was wrong, used or expired. |
| `sign_in_failed` | `telegram` | Telegram sign-in data was invalid or forged. |
| `sign_in_failed` | `provider` | A sign-in at Google or another provider came back invalid. |
| `sign_in_failed` | `not_allowed` | The sign-in was genuine, but the account may not use this server. |
| `rate_limited` | `code`, `provider`, `guest`, `join`, `oauth` | The client went over a limit: for codes, sign-ins at a provider, new guests, requests to join, or AI apps connecting. |
| `join` | `requested`, `repeated`, `queue_full` | Someone asked to join, asked again, or was turned away because too many are waiting. |
| `admin_denied` | `not_admin` | A signed-in account that is not the admin called an admin address. |

An AI assistant whose token ran out is not logged here, because assistants do
that in normal use.

## Blocking addresses with CrowdSec

[CrowdSec](https://www.crowdsec.net) reads logs and blocks addresses that
misbehave, like fail2ban. The app's own limits slow an attacker down; CrowdSec
can turn them away at the proxy or firewall, for every service you run.

Before you start, check that `client_ip` in the log is a visitor's address and
not your proxy's. If it is the proxy's, CrowdSec blocks the proxy, and with it
everyone.

Tell CrowdSec where the log is, with the label `type: nihon-go-fsrs`. For
Docker, in `/etc/crowdsec/acquis.d/nihon-go-fsrs.yaml`:

```yaml
source: docker
container_name:
  - nihon-go
labels:
  type: nihon-go-fsrs
```

With the CrowdSec Helm chart, add the pod to `agent.acquisition` with
`program: nihon-go-fsrs`, and put the next two files under `config.parsers.s01-parse`
and `config.scenarios`.

The parser, in `/etc/crowdsec/parsers/s01-parse/nihon-go-fsrs.yaml`:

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

The scenarios, in `/etc/crowdsec/scenarios/nihon-go-fsrs.yaml`:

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

The first blocks a client after more than 10 failed sign-ins in quick
succession, which leaves room for a few typing mistakes. The second is for
clients that keep running into limits or keep asking to join. It skips the
limit on AI apps, because those share the addresses of the company behind them.

Reload CrowdSec, enter a wrong code once, and check the line is understood:

```sh
cscli explain --type nihon-go-fsrs --log '<the line from the log>'
```

Add your own address to a CrowdSec allowlist first if you want to test the
blocking itself.
