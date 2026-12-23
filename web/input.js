// Input encoding: turns key presses, key buttons and swipes into the bytes a
// terminal expects, as xterm sends them. It also watches the terminal's output
// for the mouse mode, which swipes need, and for sequences that would freeze the
// page. No DOM access; tested in
// testdata/js/input.test.js. Defines the global kameowInput.
(function (root) {
  'use strict';

  const SPECIAL = { Esc: '\x1b', Tab: '\t', Enter: '\r', Space: ' ', Backspace: '\x7f' };
  const CSI = { Up: 'A', Down: 'B', Right: 'C', Left: 'D', Home: 'H', End: 'F' };
  const TILDE = { Insert: 2, Delete: 3, PgUp: 5, PgDn: 6, F5: 15, F6: 17, F7: 18, F8: 19, F9: 20, F10: 21, F11: 23, F12: 24 };
  const SS3 = { F1: 'P', F2: 'Q', F3: 'R', F4: 'S' };
  // Ctrl with keys outside @..._, as xterm sends them.
  const CTRL_OTHER = { ' ': '\x00', '2': '\x00', '3': '\x1b', '4': '\x1c', '5': '\x1d', '6': '\x1e',
    '7': '\x1f', '8': '\x7f', '?': '\x7f', '/': '\x1f' };

  // encodeKey encodes one key step: { ctrl, alt, shift, key }, where key is a
  // named key (see the server's key vocabulary) or one character.
  // appCursor is the terminal's application cursor keys mode.
  function encodeKey(step, appCursor) {
    const { ctrl, alt, shift, key } = step;
    const m = 1 + (shift ? 1 : 0) + (alt ? 2 : 0) + (ctrl ? 4 : 0);
    if (CSI[key]) {
      if (m > 1) return `\x1b[1;${m}${CSI[key]}`;
      return (appCursor ? '\x1bO' : '\x1b[') + CSI[key];
    }
    if (SS3[key]) return m > 1 ? `\x1b[1;${m}${SS3[key]}` : `\x1bO${SS3[key]}`;
    if (TILDE[key]) return m > 1 ? `\x1b[${TILDE[key]};${m}~` : `\x1b[${TILDE[key]}~`;
    if (key === 'Tab' && shift) return m > 2 ? `\x1b[1;${m}Z` : '\x1b[Z';
    if (key === 'Backspace' && ctrl) return (alt ? '\x1b' : '') + '\x08';
    let s = key in SPECIAL ? SPECIAL[key] : key;
    // Shift and Ctrl only change ASCII characters. toUpperCase can turn one
    // character into another or into two ('ß' → 'SS'), which would send a
    // different key, such as ^S (XOFF) for Ctrl+ß.
    const ascii = s.length === 1 && s.charCodeAt(0) < 0x80;
    if (ascii) {
      if (shift) s = s.toUpperCase();
      if (ctrl) {
        const c = s.toUpperCase().charCodeAt(0);
        if (c >= 0x40 && c <= 0x5f) s = String.fromCharCode(c & 0x1f);
        else if (s in CTRL_OTHER) s = CTRL_OTHER[s];
      }
    }
    return (alt ? '\x1b' : '') + s;
  }

  const armed = (mods) => !!(mods && (mods.ctrl || mods.alt));

  // releaseHidden releases every armed modifier that has no button in rows
  // (its button was deleted or changed). Left armed, with nothing on screen to
  // show it, it would turn the next typed character into a control character.
  function releaseHidden(mods, rows) {
    for (const name of Object.keys(mods)) {
      if (!rows.some((row) => row.some((b) => b.type === 'modifier' && b.mod === name))) mods[name] = false;
    }
  }

  // xterm.js puts a paste between these when the program asked for that
  // (bracketed paste), so that a shell shows it instead of running it.
  const PASTE_START = '\x1b[200~';
  const PASTE_END = '\x1b[201~';

  // typed encodes text typed on the keyboard or pasted. In a bracketed paste
  // only tab and line breaks are left of the control characters. Copied text
  // could otherwise have the rest run at once: after PASTE_END, or after a
  // Ctrl+C, which makes the shell drop the paste. An armed sticky Ctrl/Alt
  // applies to a single typed character. Returns { data, usedMods }; the
  // caller releases the modifiers when usedMods is true.
  function typed(d, mods) {
    if (d.startsWith(PASTE_START) && d.endsWith(PASTE_END)) {
      const text = d.slice(PASTE_START.length, -PASTE_END.length);
      return { data: PASTE_START + text.replace(/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f]/g, '') + PASTE_END, usedMods: false };
    }
    if (armed(mods) && [...d].length === 1) {
      return { data: encodeKey({ ctrl: mods.ctrl, alt: mods.alt, key: d }), usedMods: true };
    }
    return { data: d, usedMods: false };
  }

  // encodeButton encodes a key button. Armed sticky modifiers are added to
  // the first step of a key button; text buttons ignore them. Modifier and
  // keyboard buttons send nothing: the page handles them.
  function encodeButton(button, mods, appCursor) {
    if (button.type === 'text') return button.text + (button.enter ? '\r' : '');
    if (button.type !== 'keys') return '';
    return button.steps.map((s, i) => encodeKey(i === 0 && armed(mods)
      ? { ...s, ctrl: !!s.ctrl || !!mods.ctrl, alt: !!s.alt || !!mods.alt } : s, appCursor)).join('');
  }

  const stepLabel = (s) => (s.ctrl ? '^' : '') + (s.alt ? 'M-' : '') + (s.shift ? 'S-' : '') +
    (s.key.length === 1 && s.ctrl ? s.key.toUpperCase() : s.key);

  // clip shortens s to at most n code points; the server counts runes, not UTF-16 units.
  const clip = (s, n) => {
    const cps = [...s];
    return cps.length > n ? cps.slice(0, n - 1).join('') + '…' : s;
  };

  // autoLabel generates a button label that fits within maxLabel characters.
  function autoLabel(button, maxLabel, textFallback) {
    if (button.type === 'modifier') return button.mod.charAt(0).toUpperCase() + button.mod.slice(1);
    if (button.type === 'keyboard') return '\u2328';
    if (button.type === 'text') return clip(button.text, Math.min(13, maxLabel)) || textFallback;
    return clip(button.steps.map(stepLabel).join(' '), Math.min(24, maxLabel));
  }

  // createMouseEncoding shadows the mouse report encoding the program asked
  // for, which xterm.js does not expose. Feed it DECSET/DECRST parameters and
  // RIS; wheel() then returns the frame to send: { t: 'i', d } for SGR (1006
  // or 1016, both use the \x1b[< form) or { t: 'b', d } for the default X10
  // encoding, which is binary.
  function createMouseEncoding() {
    const sgr = new Set();
    return {
      setModes(params, on) {
        for (const p of params.flat()) {
          if (p === 1006 || p === 1016) { if (on) sgr.add(p); else sgr.delete(p); }
        }
      },
      reset() { sgr.clear(); },
      // at is where the finger is, from cellAt: programs such as tmux send
      // the wheel to whatever is under it.
      wheel(up, at) {
        const b = up ? 64 : 65;
        if (sgr.has(1016)) return { t: 'i', d: `\x1b[<${b};${at.x};${at.y}M` };
        if (sgr.size) return { t: 'i', d: `\x1b[<${b};${at.col};${at.row}M` };
        // X10 puts each coordinate in one byte, so it stops at 223.
        const c = (n) => String.fromCharCode(32 + Math.min(n, 223));
        return { t: 'b', d: '\x1b[M' + c(b) + c(at.col) + c(at.row) };
      },
    };
  }

  // skipHugeCounts makes the terminal ignore sequences that insert, delete,
  // scroll, tab or repeat more often than the screen has rows or columns.
  // xterm.js does these one at a time, so a few bytes of output could freeze the
  // page for many minutes. parser is the terminal's; size has its cols and rows.
  function skipHugeCounts(parser, size) {
    for (const final of 'LMST') parser.registerCsiHandler({ final }, (p) => p[0] > size.rows);
    for (const final of 'IZb') parser.registerCsiHandler({ final }, (p) => p[0] > size.cols);
  }

  // cellAt maps a point (clientX, clientY) to the terminal cell under it,
  // given the screen's bounding rect and size in cells. It returns 1-based
  // { col, row } and pixel { x, y }, clamped to the screen.
  function cellAt(clientX, clientY, rect, cols, rows) {
    const clamp = (v, max) => Math.max(1, Math.min(max, v));
    const px = clientX - rect.left;
    const py = clientY - rect.top;
    if (!(rect.width > 0 && rect.height > 0)) return { col: 1, row: 1, x: 1, y: 1 };
    return {
      col: clamp(Math.floor(px / (rect.width / cols)) + 1, cols),
      row: clamp(Math.floor(py / (rect.height / rows)) + 1, rows),
      x: clamp(Math.floor(px) + 1, Math.floor(rect.width)),
      y: clamp(Math.floor(py) + 1, Math.floor(rect.height)),
    };
  }

  // keyFromInput turns what was typed or pasted into the key field into one
  // key: the last printable character, or '' when there is none.
  function keyFromInput(value) {
    const printable = [...value].filter((c) => !/[\u0000-\u001f\u007f-\u009f]/.test(c));
    return printable.length ? printable[printable.length - 1] : '';
  }

  // chunks splits input into pieces of at most max UTF-16 units without
  // breaking a surrogate pair, so a large paste stays under the server's
  // message limit (1 MiB of JSON, where a control character takes 6 bytes).
  function chunks(s, max) {
    if (s.length <= max) return [s];
    const out = [];
    let cur = '';
    for (const c of s) {
      if (cur.length + c.length > max) { out.push(cur); cur = ''; }
      cur += c;
    }
    if (cur) out.push(cur);
    return out;
  }

  root.kameowInput = { encodeKey, typed, encodeButton, releaseHidden, stepLabel, autoLabel, createMouseEncoding, skipHugeCounts, cellAt, keyFromInput, chunks };
})(globalThis);
