# AI assistants

An AI assistant such as Claude, ChatGPT, Claude Code, Codex or Cursor can read
a learner's progress through the server's MCP endpoint. Assistants can only
read: they cannot answer drills, change settings or see other learners.

The feature is off until the operator turns it on with `MCP_ENABLED=true`. See
[Configuration](configuration.md#ai-assistants) for the flags.

## What an assistant can read

| Tool | What it returns |
|---|---|
| `get_today` | What is due today by drill, the streak, today's answers and how many new items today may still bring in. |
| `get_textbook_position` | Volume and lesson in the learner's textbook series, words learned in that lesson and in the whole series, and the earliest lesson with words not met yet. |
| `get_weak_items` | The items of one drill the learner gets wrong most often, with right and wrong counts. |
| `get_study_history` | Answers and right answers on each of the last days. |

## Connecting an app with sign-in

Apps that run in a browser, such as claude.ai and ChatGPT, connect with OAuth.
The operator sets `PUBLIC_URL` and exposes `/mcp`, `/oauth/` and
`/.well-known/oauth-*` through the reverse proxy. The **AI assistants** page
then shows the server address, which is `PUBLIC_URL` followed by `/mcp`.

1. In the app, add a custom connector and paste the server address.
2. The app sends you to this server. Sign in if you are not signed in.
3. The consent page names the app and its host and lists what it will read.
   Press **Allow**.

The app keeps access for 30 days after it last refreshes it. Each connected
app is listed on the **AI assistants** page, where **Disconnect** ends its
access at once.

Only apps on the hosts in `MCP_OAUTH_CLIENT_HOSTS` can sign in. An app names
itself with the URL of a client metadata document, and the server fetches
that document only from those hosts. When an app is refused, the server logs
`oauth client refused` with its host.

Apps that do not keep a secret, such as Claude, sign in as public clients
with PKCE. Apps that sign their token requests, such as ChatGPT, use
`private_key_jwt`: the server fetches the app's public keys from the
`jwks_uri` in its metadata, which must be on the same host, and checks each
signed request once. When that check fails, the server logs
`oauth client authentication failed` with the reason.

## Connecting a tool with a personal token

Tools that let you set a request header, such as Claude Code, Codex and
Cursor, can use a personal token instead.

1. On the **AI assistants** page, name the token, pick when it expires and
   press **Create token**.
2. The page scrolls to the new token. Select **Copy token** before you leave the page.
   The token starts with `ngf_` and appears only once.
3. Add the server to the tool with the header
   `Authorization: Bearer ngf_…`.

For Claude Code:

```sh
claude mcp add --transport http nihongo https://nihongo.example.com/mcp \
  --header "Authorization: Bearer ngf_your_token"
```

A learner can hold up to 10 tokens. **Revoke** on the same page ends one at
once.

## What the server keeps

The server stores a hash of each token and refresh token, never the secret
itself, with its name, the app's host and when it was created and last used.
Sign-in codes live in memory for one minute. Access tokens from sign-in last
one hour. A learner taken off `ALLOWED_TELEGRAM_IDS` loses access at once, and
guests never get access.

What an assistant reads, including textbook and lesson titles and the words
the learner misses most, goes to the company that runs the assistant and falls
under its terms. See
[Privacy and data flow](privacy.md).
