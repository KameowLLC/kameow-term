# Glossary

Domain terms used in code, docs and issues. Code names in parentheses; Go
files are in `internal/app/`.

**Terminal session** (`terminalSession`, `session.go`): the user's login
shell on a PTY for one browser connection. Starts on the first resize, ends
when the shell exits or the connection closes.

**Key button**: a user-defined button above the keyboard. One of: a *key
combo* (one or more key steps), a *text* button (a snippet, optionally
followed by Enter), a *modifier* button (a sticky Ctrl or Alt) or a
*keyboard* button (shows or hides the on-screen keyboard). Called `macro` in
Go and in the `/api/macros` route.

**Key row**: one row of key buttons. There are 1 to 3 (`maxRows`), stored
together as a *layout* (`layout`, `{"rows": [...]}`). The connection dot and
the tool buttons (Copy, ＋, ✎, ⚙) are not key buttons and cannot be removed.

**Key step** (`keyStep`): one key press with optional Ctrl, Alt and Shift.
The key is a *key name* from the server's vocabulary (`keyNames`) or one
printable character.

**Button schema** (`buttonSchema`, served as `/schema.js`): the key button
rules the page needs: limits, key names and the *fallback row*, the default
first row, shown (never saved) until the stored list has been loaded. The
server owns it; the page never keeps its own copy.

**Stored list**: the key rows saved on the server, shared by every device.
Its *version tag* (ETag, also sent as `X-Macros-ETag`) makes saves
conditional, so a stale device cannot overwrite a newer list.

**Stored list client** (`kameowStore`, `web/store.js`): the page's copy of
the stored list and the rules for changing it: never save a list that failed
to load, adopt a change only once saved, reload on conflict; adding and
removing rows; and the *edit* of one key button, which keeps its own position
and applies only while the button is still there.

**Proportional font** (`kameowFonts`, `web/fonts.js`): a terminal font in
which a Chinese character is exactly as wide as two Latin characters, so it
fills its two cells without a gap. The *bundled fonts* are, wherever the
system's Chinese characters are as wide as the font size. The page measures
the fonts on the device and offers only these, besides the system font.
Japanese kana and Korean are not measured and may still have gaps.

**Interface language** (`kameowLang`, `web/lang.js`): the language of the
page's own texts, English or Traditional Chinese: the user's choice on this
device or, when that is *Automatic*, the browser's first language.

**Copy view** (`kameowCopy`, `web/copy.js`): the terminal's text, scrollback
included, shown as ordinary page text so that a touch screen can select it.
It has the terminal's font, row height and columns, but not its colors.
It is a snapshot from when it was opened. Of a full-screen program it holds
only the screen.

**Input encoding** (`kameowInput`, `web/input.js`): turning key presses, key
buttons and swipes into the bytes a terminal expects, as xterm sends them.

**Sticky modifier**: Ctrl or Alt armed by a modifier button. Once armed it
applies to the next typed character or key button, then releases.

**Admission** (`admission`, `admission.go`): the decision whether a request
may reach kameow-term at all: the *client allowlist* if set, then *Access
verification*, or the *Host guard* plus the *login token*.

**Client allowlist** (`-allow-ip`, `ipList`): IP addresses and ranges a
connection may come from, checked against the TCP peer address only, before
any credential.

**Login token** (`login.go`): kameow-term's own sign-in when Access
verification is off: a random secret in `<config dir>/kameow-term/token`
(mode 0600), presented once through `/login` and then carried in the
`kameow_auth` cookie. `-no-auth` turns it off (loopback only, not with allowed
hosts, and not for requests that a proxy passed on).

**Access verification**: checking the Cloudflare Access JWT on every request
(`-access-team`, `-access-aud`).

**Host guard**: without Access verification, accepting only localhost, IP
literals and *allowed hosts* (`-allowed-host`) in the Host header, against
DNS rebinding.

**Config** (`config`, `config.go`): the validated startup settings, from the
*flags file* followed by the command line.

**Flags file**: `<config dir>/kameow-term/flags`, default flags one per line;
the command line overrides it.
