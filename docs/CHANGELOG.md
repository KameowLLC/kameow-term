# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.2.0] - 2026-12-24

Fixes security problems in 0.1.0 and 0.1.1; please upgrade. Afterwards restart
running instances, which upgrading a package does not do, and reload open pages.

### Added

- Every key above the keyboard can be changed, moved or removed, including
  Esc, Tab, Ctrl, Alt, the arrows and the keyboard toggle; they are now
  ordinary key buttons. New *Special key* buttons: sticky Ctrl, sticky Alt
  and show/hide keyboard.
- Key buttons are laid out in one to three rows. In edit mode, each row has
  its own **＋**, rows can be added and removed (a removed row's buttons are
  kept), and the editor moves a button to another row.
- A settings dialog (**⚙** in the key button row) with the terminal's font and
  font size. The fonts are three bundled ones (Iosevka Charon Mono, M PLUS 1
  Code, Inconsolata), the system font, and the fonts on the device in which a
  Chinese character is exactly two Latin characters wide. The choice is kept
  per device.
- A language menu in the settings: *Automatic* (the browser's first language,
  as before), *English* or *繁體中文*. It applies at once, without ending the
  shell, and is kept per device.
- **Copy**, after the last key button, opens the terminal's text, scrollback
  included, so it can be selected on a touch screen and copied to the
  clipboard, in part or as a whole. It is shown in the terminal's font and
  columns. Lines the terminal wrapped are copied as one line. It also works over
  plain HTTP.

### Changed

- The `-macros` file now holds rows: `{"rows": [[...], ...]}`. A file from
  0.1.x is read as two rows (the former fixed keys, then its buttons) and
  rewritten on the next save. A page left open across the upgrade must be
  reloaded before it can load or save buttons.
- Up to 210 key buttons can be stored (200 before), so a full list from 0.1.x
  still fits together with the former fixed keys.
- A `-macros` file that is not valid is reported with the position of the bad
  button. While the buttons cannot be loaded, the page shows the default first
  row (Esc, Tab, Ctrl, Alt, arrows, keyboard).
- `-no-auth` is refused together with `-allowed-host`. Behind a tunnel it gave
  a shell to everyone who could reach that host name. Leave it out and sign in
  once, or use `-access-team` and `-access-aud`. Requests that a proxy passed on
  are refused with `-no-auth` as well.
- The question before a link in the terminal is opened names the real host first,
  in the language of the page.
- Go 1.24 or newer is required to build from source.
- Over HTTPS, browsers are told to open the host name only over HTTPS for a year
  (HSTS). It applies to every port of that name.

### Fixed

- Chinese characters no longer have gaps between them. The terminal now uses a
  bundled font, Iosevka Charon Mono, whose letters are half as wide as a
  Chinese character. More columns and slightly fewer rows fit on the screen.
  Choose *System* in the settings to go back.
- In Chrome, full-width brackets and quotation marks, such as （ and 「, no longer
  leave extra space and push the rest of the row to the right.
- Emoji take two cells, as tmux and other programs expect. They took one, so
  they covered each other and the rest of the row moved to the left.
- On a slow connection, a change to one key button that was still being saved
  no longer closes the editor opened for the next one or loses its changes.
- The key buttons no longer go back to how they were before a save when an
  older answer from the server arrives after it.
- Changing a key button again right after saving it could fail with "changed in
  the meantime" although nobody had changed it.
- The form on the sign-in page works. It always answered "forbidden", so only the
  link from `-login-url` could sign a browser in.
- Opening kameow-term from a link on another website no longer stops at the
  sign-in page when the browser is signed in.
- `go install github.com/KameowLLC/kameow-term/cmd/kameow-term@latest` works. It
  failed for every earlier version, because files of the page were left out.
- A key button counts as saved only when kameow-term itself says so. An answer
  from a proxy, such as its own sign-in page, was taken for a save.
- The warning about `-allow-ip` on a loopback `-addr` says what happens: without
  `127.0.0.1` in the list every connection is refused. It said "no effect".

### Security

- Over HTTPS, a plain HTTP page on the same host name can no longer open a
  terminal or save key buttons. Someone in control of the network the browser is
  on could have used such a page to get a shell. Behind a proxy other than
  Cloudflare, see [Behind another proxy](deployment.md#behind-another-proxy).
- Control characters other than tab and line breaks are removed from pasted text
  when the shell asks for bracketed paste. Text copied from a web page could end
  or interrupt the paste and run the rest at once.
- A few bytes of output, for example from `cat` on a prepared file, can no longer
  freeze the page.
- A new connection starts with the normal colors and cursor, and is not affected
  by output of the old shell that was still being drawn. Output could make all
  text invisible until the page was reloaded.
- The binaries use Go's limits on the number of cookies and URL parameters, which
  were turned off. Large requests could use up the memory without a sign-in.
- The copy view shows a � for hidden characters that change the direction of
  text. They could make a command look different from what is copied.
- The release binaries are built with Go 1.27.5, whose standard library fixes
  vulnerabilities known in Go 1.27.4, which 0.1.1 was built with.

## [0.1.1] - 2026-12-09

### Changed

- The copyright holder and the package maintainer are now Kameow LLC.
- There is no Homebrew tap yet; the READMEs say so and explain how to open
  the macOS binary when a browser download is quarantined.

### Fixed

- `go test` passes when run as root, for example in a container.

## [0.1.0] - 2026-12-09

First release.

### Terminal

- Web terminal running your login shell (`$SHELL -l`), with automatic
  reconnect; each connection is a fresh shell, and after a dropped connection
  the new shell says so.
- Fixed key row: Esc, Tab, sticky Ctrl and Alt, arrows, keyboard toggle.
- Custom key buttons edited in the page: key combos, multi-step sequences and
  text snippets. They are stored on the server and shared by every device; a
  save that would overwrite an edit made on another device is refused and the
  page reloads the current set.
- Buttons flash when tapped, and vibrate where the browser allows it.
- Swipe scrolling: the scrollback, or wheel events at the finger's position
  for programs that use the mouse (so tmux scrolls the pane you swipe on).
- English and Traditional Chinese interface, picked from the browser
  language.

### Security

- Loopback-only listening by default; a non-loopback `-addr` needs
  `-allow-remote`.
- Every request is checked by kameow-term itself: the Cloudflare Access JWT
  (`-access-team`, `-access-aud`), or else a login token kept in
  `<config dir>/kameow-term/token` (mode 0600). Get the sign-in link with
  `kameow-term -login-url`. `-no-auth` turns the token off, on loopback only.
- `-allow-ip` accepts connections only from the given addresses or ranges,
  checked against the connecting address, never forwarded headers.
- Without Access verification, the `Host` header must be `localhost`, an IP
  address or a name given with `-allowed-host`, against DNS rebinding.
- Same-origin checks on WebSocket upgrades and writes, and a strict
  Content-Security-Policy with no third-party resources.
- kameow-term refuses to start as root.
- Request read and idle timeouts; denied requests are logged quoted and rate
  limited, and the login token is never logged.

### Configuration and packaging

- Default flags can be kept in `<config dir>/kameow-term/flags`, for services
  that cannot pass arguments.
- Single static binary for Linux and macOS, amd64 and arm64; `.deb` and
  `.rpm` packages; a systemd template unit, `kameow-term@.service`, that runs
  as the user in the instance name; a Homebrew formula.
- Release archives come with `SHA256SUMS` and signed build provenance.
- Go 1.23 or newer is required to build from source.

[Unreleased]: https://github.com/KameowLLC/kameow-term/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/KameowLLC/kameow-term/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/KameowLLC/kameow-term/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/KameowLLC/kameow-term/releases/tag/v0.1.0
