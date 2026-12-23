# Security policy

## Supported versions

Fixes go into `main` and ship in the next release. Only the latest release is
supported, so please check that a problem still happens there or on `main`.

## Reporting a vulnerability

Please do not open a public issue for a security problem. Use
[Report a vulnerability](https://github.com/omegaatt36/nihon-go-fsrs/security/advisories/new)
on the repository's Security tab, which reaches the maintainer privately.

Include what an attacker can do, the version or commit, and the steps or a
small proof of concept. Leave out real tokens, cookies, sign-in codes and API
keys. The maintainer works on this project in their spare time, so there is no
fixed response time, but reports are read and answered.

## Scope

In scope:

- Sign-in and sessions: Telegram Mini App `initData` checks, `/otp` codes,
  `LOCAL_USER_ID`, sign-in with Google, guest accounts and the session cookie
- Requests to join and the admin page: getting in or seeing content without
  approval, becoming admin, or keeping access after a suspension
- One learner reading or changing another learner's progress, preferences or
  imported courses
- The HTTP API, course import and data pack loading (`--data-dir`,
  `--courses-dir`, `--audio-dir`), including path traversal and unsafe file
  reads
- Leaking secrets such as `BOT_TOKEN` or `--gemini-api-key`
- The published container image and the GitHub Actions workflows

Out of scope:

- `LOCAL_USER_ID` signing in everyone who can reach the port, and empty
  `ALLOWED_USER_IDS` allowing guests: both are documented behaviour, so
  keep a personal server bound to `127.0.0.1` and set the allowlist
- Problems that need an attacker to control the server's own `--data-dir`,
  environment or flags
- Content in third-party RSS feeds or data packs
