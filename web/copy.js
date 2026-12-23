// Copy view: the terminal's text as ordinary page text, which a touch screen
// can select, and the copying itself. No DOM access; the page passes in the
// terminal's buffer and the browser's ways to copy. Tested in
// testdata/js/copy.test.js. Defines the global kameowCopy.
(function (root) {
  'use strict';

  // bufferText returns { text, at } for an xterm.js buffer: its text,
  // scrollback included, and the offset in it where the copy view opens: the
  // line at the top of the terminal when it is scrolled back, else the end.
  // Rows the terminal wrapped are joined again, so a long command or URL is
  // one line; spaces that only fill up a line are left out. A full-screen
  // program (the alternate buffer) has no scrollback: rows above its screen
  // are left over from a resize.
  function bufferText(buffer) {
    const lines = [];
    let top = 0; // the line at the top of the terminal
    for (let i = buffer.type === 'alternate' ? buffer.baseY : 0; i < buffer.length; i++) {
      const row = buffer.getLine(i);
      const s = row.translateToString(true);
      if (row.isWrapped && lines.length) lines[lines.length - 1] += s;
      else lines.push(s);
      if (i === buffer.viewportY) top = lines.length - 1;
    }
    const clean = lines.map((l) => l.replace(/\u00a0/g, ' ').trimEnd());
    while (clean.length && !clean[clean.length - 1]) clean.pop();
    const text = clean.join('\n');
    if (buffer.viewportY >= buffer.baseY || top >= clean.length) return { text, at: text.length };
    return { text, at: clean.slice(0, top).reduce((n, l) => n + l.length + 1, 0) };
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

  root.kameowCopy = { bufferText, copyText };
})(globalThis);
