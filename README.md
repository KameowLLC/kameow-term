# kameow-term

kameow-term is a web terminal made for phones. It gives you a real shell in
the browser with a row of **key buttons you define yourself** above the
on-screen keyboard: `Ctrl+C`, `Esc`, key sequences, or whole commands. Nothing
to install on the phone, and it works just as well from a desktop browser.

<p align="center">
  <img src="docs/screenshot.png" alt="kameow-term on a phone: terminal and rows of key buttons" width="320">
</p>

kameow-term listens on loopback only and is meant to sit behind an
authenticating proxy such as Cloudflare Access. Like sshd behind a bastion, it
still checks a credential itself: the Access token, or else its own login
token. Whoever gets in has a shell as the user running it, so read
[Security](#security) before you expose it.

## Features

- **Edit your keys in the page.** Add, change, reorder and delete buttons from
  the browser.
- **Key combos and sequences.** A button sends one combination (`Ctrl+C`), a
  sequence (`Esc` then `:wq`), or a text snippet with an optional Enter.
- **Every key is yours.** Esc, Tab, sticky Ctrl and Alt and the arrows are
  buttons like any other: change, move or remove them, in one to three rows.
- **Your shell, nothing else.** Each connection runs your login shell
  (`$SHELL -l`); a reload or dropped connection ends it.
- **Touch scrolling.** Swipe to scroll back; programs that use the mouse get
  wheel events.
- **Copy on a phone.** Tap **Copy** to select and copy terminal text,
  scrollback included.
- **Chinese text without gaps.** The bundled fonts are half as wide as a
  Chinese character, so Chinese and English line up without either being
  resized. Tap **⚙** to pick the font and its size.
- **Shared configuration.** Buttons are stored on the server, so every device
  sees the same set. A save that would overwrite an edit from another device
  is refused, and the page reloads the current set.
- **Single static binary** for Linux and macOS, amd64 and arm64, with no
  runtime dependencies.
- English and Traditional Chinese interface, picked from the browser language
  or chosen in the settings (**⚙**).

## Quick start

### Prebuilt binary

Download `kameow-term_<version>_<os>_<arch>.tar.gz` from the
[Releases](https://github.com/KameowLLC/kameow-term/releases) page. To check that
it was built by this repository, use the [GitHub CLI](https://cli.github.com):
`gh attestation verify <file> --repo KameowLLC/kameow-term`. Then:

```sh
tar -xzf kameow-term_*_linux_amd64.tar.gz
sudo install kameow-term_*/kameow-term /usr/local/bin/
kameow-term
```

The macOS binaries are not signed by Apple. If you downloaded the archive
with a browser, macOS may refuse to open kameow-term until you remove the
quarantine flag. Do it before `sudo install`, which copies the flag too:
`xattr -d com.apple.quarantine kameow-term_*/kameow-term`. Archives downloaded
with `curl -LO` are not quarantined.

On Debian, Ubuntu, Fedora or RHEL-like systems you can install the `.deb` or
`.rpm` from the same page instead. It puts the binary in `/usr/bin` and the
systemd unit in place, and starts nothing (see
[Running as a service](docs/deployment.md#running-as-a-service)):

```sh
sudo apt install ./kameow-term_*_amd64.deb      # or: sudo dnf install ./kameow-term-*.x86_64.rpm
```

Then sign in: `kameow-term -login-url` prints a link that logs your browser
in (see [Signing in](docs/usage.md#signing-in)). To reach it from your phone,
follow [Deployment](docs/deployment.md).

### With Go

```sh
go install github.com/KameowLLC/kameow-term/cmd/kameow-term@latest
```

There is no Homebrew tap yet. A draft formula is kept in
[`packaging/homebrew`](packaging/homebrew/kameow-term.rb).

Flags and the button editor are described in [Usage](docs/usage.md).

## Known issues

Problems are tracked as files in [`issues/`](issues):
open ones in [`issues/things-that-do-not-work/`](issues/things-that-do-not-work),
fixed ones in [`issues/things-that-now-work/`](issues/things-that-now-work).

## Building from source

Requires Go 1.23 or newer. Go 1.22 is not enough: its cgo builds do not
start on macOS 26 (dyld reports a missing `LC_UUID`).

```sh
go build -o kameow-term ./cmd/kameow-term
go test -race ./...
./kameow-term
```

The front end in [`web/`](web) is plain JavaScript, embedded at build time, so
rebuild after changing it. [`web/vendor/`](web/vendor) holds
[xterm.js](https://github.com/xtermjs/xterm.js) 5.5.0 and its addons fit 0.10.0 and
unicode11 0.8.0, unmodified apart from removing the source-map comment, and
parts of the fonts
[Iosevka Charon Mono](https://github.com/be5invis/Iosevka),
[M PLUS 1 Code](https://github.com/coz-m/MPLUS_FONTS) and
[Inconsolata](https://github.com/cyrealtype/Inconsolata), unmodified. Do not
edit it.

## Repository layout

```
.
├── cmd/kameow-term/   # the executable: only calls internal/app
├── internal/app/      # the server: config, admission, session, macros, access, tests
├── web/               # front end, embedded into the binary (web/embed.go)
│   ├── vendor/        # xterm.js and the terminal fonts; do not edit
│   └── testdata/js/   # front-end tests, run by go test
├── docs/              # usage, deployment, glossary, changelog; adr/ holds decisions
├── issues/            # tracked problems
├── packaging/         # systemd unit, .deb/.rpm (nfpm), Homebrew formula
├── third_party/       # licenses of bundled code
└── AGENTS.md          # guide for coding agents and maintainers
```

## Security

- **Every request is authenticated by kameow-term itself.** With Access
  verification (`-access-team`, `-access-aud`) that is the Access JWT. Without
  it, the browser must hold the login token, a random secret kept in
  `<config dir>/kameow-term/token` (mode `0600`) and never written to logs.
  This matters even on loopback: every local user and process can connect to
  `127.0.0.1`, and only a credential they cannot read keeps them out.
- **The login cookie is shared with other ports on the same host.** Browsers
  scope cookies by host name, not by port, and the `kameow_auth` cookie
  carries the login token itself. If you open kameow-term at
  `http://127.0.0.1:7681` (or a LAN address), any other web server on that
  same address, whatever its port, receives the token whenever your browser
  visits it, and can then open your shell. Behind a tunnel hostname such as
  `term.example.com` this does not apply. On a shared machine, use Access
  verification or a hostname of its own, and do not browse other local
  servers from a browser that is signed in.
- **`-no-auth`** turns the login token off. It is refused unless the listen
  address is loopback, and together with `-allowed-host`, where everyone who
  reaches that host name would get your shell. Requests that a proxy passed on
  are refused too. Any local user or process still gets your shell; use it only
  for testing on a single-user machine.
- **Loopback by default.** A non-loopback `-addr` is refused unless
  `-allow-remote` is given. Then `-allow-ip` limits which addresses may
  connect (for example `-allow-ip 192.168.1.0/24`); see
  [On a local network](docs/deployment.md#on-a-local-network).
- **Same-origin checks.** WebSocket upgrades and writes are rejected unless the
  `Origin` header matches the request host, so another website cannot use your
  authenticated browser. Over HTTPS, a plain HTTP page on the same host name
  counts as another website, since anyone on your network can serve it, and
  browsers are told to open that host name only over HTTPS (HSTS). Behind a
  proxy this needs the `X-Forwarded-Proto` header, which Cloudflare sends; see
  [Behind another proxy](docs/deployment.md#behind-another-proxy).
- **Host check against DNS rebinding.** Without Access verification, only
  `localhost`, IP addresses and the names given with `-allowed-host` are
  accepted in the `Host` header. Otherwise a website whose domain is re-pointed
  at 127.0.0.1 would pass the same-origin check and reach the shell. With
  Access verification on, the Access token already stops such requests.
- **Strict Content-Security-Policy.** No third-party resources are loaded.
- The button configuration file is written with mode `0600`.
- **Never as root.** kameow-term refuses to start as root, since every
  terminal session runs as its user; run it as your normal account.

To report a vulnerability, see [SECURITY.md](.github/SECURITY.md).

## Reporting issues and contributing

We don't accept pull requests. The maintainers make every change, working
with AI coding agents and following [AGENTS.md](AGENTS.md). Please open an
issue instead: see [CONTRIBUTING.md](.github/CONTRIBUTING.md).

## License

[MIT](LICENSE). Third-party notices are in [`third_party/`](third_party).

---

繁體中文說明：[docs/README.zh-TW.md](docs/README.zh-TW.md)
