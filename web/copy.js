// Copy view: the terminal's text as ordinary page text, which a touch screen
// can select, and the copying itself. No DOM access; the page passes in the
// terminal's buffer and the browser's ways to copy. Tested in
// testdata/js/copy.test.js. Defines the global kameowCopy.
(function (root) {
  'use strict';

  // The embeddings, overrides and isolates of bidirectional text.
  const TURNS = /[\u{202a}-\u{202e}\u{2066}-\u{2069}]/gu;

  // bufferText returns { text, at, cells } for an xterm.js buffer: its text,
  // scrollback included; the offset in it where the copy view opens, which is
  // the line at the top of the terminal when it is scrolled back, else the end;
  // and how many cells each character outside ASCII takes, for fitCells.
  // Rows the terminal wrapped are joined again, so a long command or URL is
  // one line; spaces that only fill up a line are left out. Characters that
  // turn the direction of text around become U+FFFD: they could show a command
  // in another order than it is copied. A full-screen
  // program (the alternate buffer) has no scrollback: rows above its screen
  // are left over from a resize.
  function bufferText(buffer) {
    const lines = [];
    const cells = {};
    let top = 0; // the line at the top of the terminal
    for (let i = buffer.type === 'alternate' ? buffer.baseY : 0; i < buffer.length; i++) {
      const row = buffer.getLine(i);
      const s = row.translateToString(true);
      if (/[^\x00-\x7f]/.test(s)) countCells(row, cells);
      if (row.isWrapped && lines.length) lines[lines.length - 1] += s;
      else lines.push(s);
      if (i === buffer.viewportY) top = lines.length - 1;
    }
    const clean = lines.map((l) => l.replace(/\u00a0/g, ' ').replace(TURNS, '\u{fffd}').trimEnd());
    while (clean.length && !clean[clean.length - 1]) clean.pop();
    const text = clean.join('\n');
    if (buffer.viewportY >= buffer.baseY || top >= clean.length) return { text, at: text.length, cells };
    return { text, at: clean.slice(0, top).reduce((n, l) => n + l.length + 1, 0), cells };
  }
  function countCells(row, cells) {
    for (let x = 0; x < row.length; x++) {
      const cell = row.getCell(x);
      const c = cell.getChars();
      if (c > '\x7f') cells[c] = cell.getWidth();
    }
  }

  // fitCells splits text into runs [{ text, spacing }], where spacing is the
  // letter-spacing in pixels that makes each character as wide as its cells, so
  // the copy view has the columns of the terminal. measure(c) returns the
  // width of a character in pixels.
  function fitCells(text, cells, measure) {
    const cell = measure('0');
    const known = {};
    const spacingOf = (c) => {
      if (!(c in cells)) return 0;
      if (!(c in known)) known[c] = Math.round((cells[c] * cell - measure(c)) * 1000) / 1000 || 0;
      return known[c];
    };
    const runs = [];
    let run = null;
    for (const c of text) {
      const spacing = spacingOf(c);
      if (!run || run.spacing !== spacing) runs.push(run = { text: '', spacing });
      run.text += c;
    }
    return runs;
  }

  // fitSize returns the font size for the copy view: the terminal's, or a
  // smaller one when a terminal row, rowWidth pixels wide at that size, does not
  // fit into room pixels.
  function fitSize(size, rowWidth, room) {
    if (!(room > 0) || rowWidth <= room) return size;
    return Math.floor(size * room / rowWidth * 10) / 10;
  }

  // copyText puts text on the clipboard and reports whether that worked. env
  // provides:
  //
  //   write(text) → Promise, the clipboard API; null when the browser has none
  //                 (it needs HTTPS or localhost)
  //   legacy()    → boolean, copies the same text the old way. Browsers allow
  //                 it only while a tap is handled, so without write it runs
  //                 before copyText returns.
  async function copyText(text, env) {
    if (env.write) {
      try { await env.write(text); return true; } catch { /* refused: try the old way */ }
    }
    try { return env.legacy(); } catch { return false; }
  }

  root.kameowCopy = { bufferText, fitCells, fitSize, copyText };
})(globalThis);
