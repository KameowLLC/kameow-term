# Security

kameow-term hands out a shell, so please treat security reports seriously and privately.

## Reporting a vulnerability

Use GitHub's private vulnerability reporting for this repository
(Security tab → "Report a vulnerability"). Please do not open a public issue
for anything that lets someone reach a shell without authorization.

## Deployment expectations

- To reach kameow-term from another device, put it behind an authenticating
  proxy such as Cloudflare Access. It also authenticates every request
  itself: the Access JWT when `-access-team` / `-access-aud` are set,
  otherwise its login token. Keep the token file
  (`<config dir>/kameow-term/token`, mode `0600`) private, and do not use
  `-no-auth` on a machine other people or untrusted programs use.
- Keep it on a loopback address (the default). Without Access verification,
  list the public hostname with `-allowed-host` and nothing else.
- Turn on `-access-team` / `-access-aud` so the Access token is verified by
  kameow-term itself.
- Listening on a LAN address (`-allow-remote`) serves plain HTTP: anyone who
  can watch the network sees the login token and the terminal. Do it only on
  a network you trust, and limit who may connect with `-allow-ip`.
- Run it as an unprivileged user; kameow-term refuses to start as root.

## Known scanner findings

- **GO-2026-6278** (`github.com/gorilla/websocket` v1.5.3, weak random
  WebSocket mask keys): govulncheck reports it, but it does not affect
  kameow-term. Only WebSocket clients generate mask keys, and kameow-term
  uses the library only as a server; the clients are browsers. The fix exists
  only as an untagged commit, so kameow-term will move to the next tagged
  release.
