# Usage

```sh
kameow-term                                   # 127.0.0.1:7681
kameow-term -addr 127.0.0.1:9000
```

## Flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:7681` | Listen address |
| `-macros` | `<config dir>/kameow-term/macros.json` | Where the custom buttons are stored |
| `-access-team` | | Cloudflare Zero Trust team name; turns on Access JWT verification |
| `-access-aud` | | Application Audience (AUD) tag of the Access application |
| `-allowed-host` | | Extra host names accepted in the `Host` header, comma separated (see [Security](../README.md#security)) |
| `-allow-remote` | off | Permit a non-loopback `-addr` (dangerous) |
| `-allow-ip` | any | Only accept connections from these IP addresses or ranges, comma separated (see [Deployment](deployment.md#on-a-local-network)) |
| `-login-url` | | Print the links that sign a browser in, then exit |
| `-no-auth` | off | Do not require the login token (loopback only, not with `-allowed-host` or behind a proxy; any local user gets a shell) |
| `-version` | | Print the version |

`<config dir>` is `~/.config` on Linux and `~/Library/Application Support` on macOS.

## Signing in

Without Access verification, a browser signs in once with the login token.
kameow-term creates it on first start in `<config dir>/kameow-term/token`
(mode `0600`) and never prints it to its log. To get a link that signs you in:

```sh
kameow-term -login-url
```

It prints `http://127.0.0.1:7681/login?token=…`, plus an `https://` link for
each `-allowed-host`. On a [local network](deployment.md#on-a-local-network),
replace `127.0.0.1` with the address of the machine that runs kameow-term. Open
it on the device; the browser then keeps a cookie for 400 days. You can also paste the token into the form at `/login`. To sign
every device out, delete the token file and restart kameow-term.

The cookie holds the token itself, and browsers send it to every port on the
same host, so other web servers on `127.0.0.1` can receive it; see
[Security](../README.md#security).

With Access verification on, Access signs you in and there is no login token.

## Shell

Each browser connection runs your login shell (`$SHELL -l`) and ends it when
the connection closes: a reload, a dropped network or a locked phone starts a
fresh shell.

## Flags file

Default flags can be kept in `<config dir>/kameow-term/flags`, one per line.
Flags on the command line come after them and win. This is how you configure
a service that cannot pass arguments, such as `brew services`.

```
# Cloudflare Access verification
-access-team myteam
-access-aud 0123456789abcdef
# or, without Access verification, the tunnel hostname:
# -allowed-host term.example.com
```

Local-only, the default, needs no lines at all. To open kameow-term to your
home network only:

```
-addr 0.0.0.0:7681
-allow-remote
-allow-ip 192.168.1.0/24
```

Each line is `-name value`, `-name=value` or, for on/off flags, just `-name`
(`-name true` and `-name=false` also work). Values may contain spaces and may
be wrapped in quotes. Blank lines and lines starting with `#` are ignored.
Errors name the file and line. kameow-term logs the path when it uses the
file.

## Custom buttons

Every key above the keyboard is a button you can change, including Esc, Tab,
Ctrl, Alt, the arrows and ⌨. They are laid out in one to three rows.

- Tap **＋** to add a button and choose *Key combo*, *Text* or *Special key*.
- A key combo is one or more steps; each step is Ctrl / Alt / Shift plus a
  character or a named key (Esc, Tab, arrows, Home, End, PgUp, PgDn, F1–F12, …).
- A special key is a sticky **Ctrl** or **Alt** (tap it, type a key, and it
  releases by itself) or **⌨**, which shows or hides the on-screen keyboard.
- Tap **✎** to enter edit mode. Then:
  - tap a button to change or delete it, move it left or right, or move it to
    another row;
  - tap **＋** at the end of a row to add a button to that row;
  - tap **+ Row** to add a row (up to three), or **Remove row** to remove one.
    Its buttons are kept: they move to the row above (or, for the first
    row, to the start of the next one).
- The connection dot and the **＋**, **✎** and **⚙** buttons are always there,
  so no edit can lock you out of editing.
- Tap **⚙** to open the settings: the [language](#language) and the
  [font](#font).

Buttons are stored on the server in the `-macros` file as
`{"rows": [[...], ...]}`. A file from kameow-term 0.1.x, a plain list of
buttons, is read as two rows: the keys that used to be fixed, then your
buttons. It is rewritten in the new format the next time you save. A page
that was open during the upgrade cannot load or save buttons until it is
reloaded.

If you edit the file by hand and make a mistake, the page says which button is
wrong and shows only the default first row until the file is fixed. It does not
overwrite the file.

## Copying text

Tap **Copy**, after your last key button. It opens the terminal's text, as it
is at that moment, in a window where the browser can select it. On a touch
screen, hold your finger on a word, drag the handles, then tap **Copy**.
**Copy all** takes everything. The page says whether it worked. A � stands for
a hidden character that changes the direction of text; it could make a command
look different from what you copy.

The text has the terminal's font and columns, so tables stay aligned. It is
slightly smaller where a full row would not fit in the window otherwise.

- The scrollback is included, up to 5000 lines. The window opens where the
  terminal is scrolled to.
- A line the terminal wrapped is copied as one line. Lines that a program
  breaks itself, as tmux and editors do, stay broken.
- While a full-screen program such as vim, less or tmux runs, only its screen
  can be copied.
- Over plain HTTP from another device, browsers turn off their clipboard
  function, and kameow-term copies in an older way. If the browser refuses
  that too, select the text and use the browser's own Copy command.

On a desktop you can also drag over the terminal to select text; on macOS,
hold Option while dragging if a program uses the mouse. Cmd+C and Cmd+V copy
and paste.

Nothing is copied unless you ask for it: programs in the terminal cannot write
to your clipboard (OSC 52 is not supported).

## Language

The page is in English or Traditional Chinese. By default (*Automatic*) it
follows the first language in the browser's settings: Traditional Chinese for
any kind of Chinese, English for everything else.

Tap **⚙** and choose *English* or *繁體中文* to decide yourself. The page
changes at once and the shell keeps running. The choice is stored in the
browser, so each device keeps its own.

The sign-in page always shows both languages. Error details from the server
are in English only.

## Font

Tap **⚙** to choose the terminal's font and its size, from 10 to 24 pixels. Both
apply at once, without ending the shell, and are stored in the browser, so each
device keeps its own.

A Chinese character takes two terminal cells. In most monospaced fonts two
cells are wider than a Chinese character, which leaves a gap after every
character. kameow-term therefore comes with fonts whose letters are exactly half
as wide as a Chinese character:

- **Iosevka Charon Mono**, the default: narrow and tall.
- **M PLUS 1 Code**: rounder, with a heavier bold.
- **Inconsolata**: smaller letters and lower rows, so more rows fit.

The Chinese characters are those of the device (PingFang on Apple devices,
Microsoft JhengHei on Windows, Noto Sans CJK on Android and Linux), at their
normal size. The bundled fonts have Latin letters, and share box-drawing
characters and Braille patterns. Everything else, such as arrows, check marks,
Greek and Cyrillic, comes from the system's monospaced font, whose characters are
a little wider and can touch the next one.

The menu also lists the system font, marked when it leaves gaps, and the fonts
installed on the device that line up in the same way, such as Sarasa Mono TC,
Noto Sans Mono CJK TC or MingLiU. Safari does not show web pages the fonts you
installed yourself, so on an iPhone there are only the bundled ones and the
system font.

Only Chinese characters are measured. Korean, and in Safari also Japanese kana,
can still be smaller and have gaps.

An emoji takes two cells, as in tmux and most programs. Emoji made of several
characters, such as families, flags or a heart with a color, and characters such
as `※` can still be counted differently by a program than by the terminal, which
shifts the rest of the line.
