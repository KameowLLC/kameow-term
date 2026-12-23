# kameow-term agent guide

kameow-term is a web terminal for phones: one Go binary that serves a page
with xterm.js, a WebSocket bridge to a PTY running the user's login shell, and user-defined key
buttons stored on the server. Whoever gets past its admission check (an
Access JWT or its own login token) gets a shell, so every change is a
security change until proven otherwise.

## Layout

Domain terms are defined in [docs/GLOSSARY.md](docs/GLOSSARY.md); decisions are in
[docs/adr/](docs/adr). Read both before restructuring anything.

- `cmd/kameow-term/main.go` — the executable; only calls `app.Run`.
- `internal/app/` — the server, one package:
  - `run.go` — wiring: read the flags file, parse, log, serve.
  - `config.go` — `parseConfig`: flags and the startup policy (loopback-only,
    Access flags as a pair), flags file.
  - `admission.go` — whether a request may enter: the client allowlist
    (`-allow-ip`), then Access verification or the Host guard.
  - `server.go` — HTTP routes, security headers, Origin check, macros API.
  - `session.go` — terminal session: PTY lifecycle and the shell command line.
  - `terminal.go` — the WebSocket adapter in front of a terminal session.
  - `macros.go` — key button model, key names, limits (the button schema,
    served as `/schema.js`), file store with ETags.
  - `access.go` — Cloudflare Access JWT verification (RS256, JWKS cache).
  - `*_test.go` — tests next to the code they cover.
- `web/` — front end, plain JavaScript, embedded by `web/embed.go` (list new
  files there). `input.js` (input encoding), `store.js` (stored list
  client), `fonts.js` (proportional fonts), `lang.js` (interface language)
  and `copy.js` (text to copy) have no DOM access and are tested by
  `web/js_test.go`, which runs `web/testdata/js/*.test.js` in goja; `app.js` is
  the DOM glue.
  `macros.default.json` is the button set served before the first save.
- `web/vendor/` — xterm.js, two of its addons and the terminal fonts. Do not edit.
- `packaging/` — systemd unit template, `.deb`/`.rpm` packaging (`linux/`,
  nfpm, run by the release workflow) and Homebrew formula.
- `issues/` — tracked problems (see [Issues](#issues)).
- `docs/` — user guides, `GLOSSARY.md`, `CHANGELOG.md`, `README.zh-TW.md`, and `adr/` (decisions).

## Build and test

```sh
go build -o kameow-term ./cmd/kameow-term && ./kameow-term     # http://127.0.0.1:7681
gofmt -l .                                     # must print nothing
go vet ./...
go test -race ./...
```

Requires Go 1.24 or newer; keep `go.mod` at `go 1.24.0` and do not use newer
standard library APIs. An older line there breaks `go install` and turns some of
Go's security limits off in the binaries (see `go.mod`). The web assets are embedded, so rebuild after editing
`web/`. Use a scratch `-macros` path for throwaway runs.

CI (`.github/workflows/ci.yml`) runs on every pull request, on every push to
`main` and once a week. Besides the checks above it builds and installs the
Linux packages, scans the whole history for secrets (gitleaks; known false
alarms are listed in `.gitleaks.toml`), looks for known vulnerabilities
(govulncheck), and compares `web/vendor/` with the npm packages it was copied
from. `release-check.yml` looks for known vulnerabilities in the newest
release, once a week.

Dependabot opens one pull request a month for the Go modules and one for the
actions. A new version of a module, of xterm.js or of a font also goes into
`third_party/README.md`, and those of xterm.js and the fonts into `ci.yml`. Raise the versions
of gitleaks, govulncheck, nfpm and goja by hand: Dependabot does not see the
first three, and goja has no tagged releases. Newer goja versions can need a
newer Go than `go.mod` allows; do not take those.

## Rules

- Keep these protections intact, and add a test whenever you touch them:
  the loopback-only default (`-allow-remote`), the client allowlist
  (`-allow-ip`, peer address only, never forwarded headers), admission (Access JWT
  verification, or the Host guard plus the login token), the Origin check on
  `PUT /api/macros`, `POST /login` and `/ws`, and the Content-Security-Policy.
- Never write the login token or an Access JWT to a log, and log request data
  only quoted (`%q`) and through the rate-limited logger.
- The session runs `$SHELL -l` and nothing else; never start other programs
  on the user's behalf.
- Never add authentication bypasses, debug endpoints or routes that run
  commands outside the WebSocket shell.
- No third-party resources at run time and no front-end build step. New Go
  dependencies need a strong reason.
- Key button limits and key names live only in `internal/app/macros.go`; the page reads
  them from `/schema.js`. Never copy a limit into `web/`.
- Put front-end logic in `input.js`, `store.js`, `fonts.js`, `lang.js` or `copy.js` (or a new DOM-free script
  loaded by `web/js_test.go`) and test it in `web/testdata/js/`; keep `app.js` to
  DOM and xterm.js glue.
- User-facing text goes through `STRINGS` in `web/app.js`, in English and
  Traditional Chinese (`zh-Hant`).
- Add a line to `docs/CHANGELOG.md` under *Unreleased* for every user-visible
  change. When a change affects flags or behavior, update `docs/` and both
  READMEs (`README.md`, `docs/README.zh-TW.md`).

## Issues

Problems are tracked as files, not only on GitHub:

- `issues/things-that-do-not-work/` — open problems.
- `issues/things-that-now-work/` — fixed problems; move the file here with
  `git mv` in the commit that fixes it.

File names are `<UTC timestamp>-<topic>-<slug>.md`, for example
`20261207T163601Z-web-browser-verification.md`. The format is described in
[`issues/README.md`](issues/README.md). When you fix one, reproduce it with a
failing test first when that is possible.
