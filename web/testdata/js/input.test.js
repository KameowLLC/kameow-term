// Tests for web/input.js. Expected sequences are what xterm sends.
const { encodeKey, typed, encodeButton, releaseHidden, autoLabel, createMouseEncoding, skipHugeCounts } = kameowInput;
const k = (key, mods) => Object.assign({ key: key }, mods || {});

test('every key name in the server schema has an escape sequence', () => {
  for (const name of kameowSchema.keyNames) {
    const s = encodeKey(k(name), false);
    assert.ok(s.length > 0 && s !== name, name + ' encodes to ' + JSON.stringify(s));
  }
});

test('named keys and modifiers match xterm', () => {
  const cases = [
    [k('Up'), false, '\x1b[A'],
    [k('Up'), true, '\x1bOA'],
    [k('Up', { ctrl: true }), true, '\x1b[1;5A'],
    [k('Home', { shift: true }), false, '\x1b[1;2H'],
    [k('F1'), false, '\x1bOP'],
    [k('F1', { shift: true }), false, '\x1b[1;2P'],
    [k('F5'), false, '\x1b[15~'],
    [k('F12', { alt: true }), false, '\x1b[24;3~'],
    [k('Delete', { ctrl: true }), false, '\x1b[3;5~'],
    [k('PgUp'), false, '\x1b[5~'],
    [k('Esc'), false, '\x1b'],
    [k('Enter'), false, '\r'],
    [k('Tab', { shift: true }), false, '\x1b[Z'],
    [k('Tab', { shift: true, alt: true }), false, '\x1b[1;4Z'],
    [k('Backspace'), false, '\x7f'],
    [k('Backspace', { ctrl: true }), false, '\x08'],
  ];
  for (const [step, appCursor, want] of cases) {
    assert.equal(encodeKey(step, appCursor), want, JSON.stringify(step));
  }
});

test('characters with Ctrl, Alt and Shift', () => {
  assert.equal(encodeKey(k('b', { ctrl: true })), '\x02');
  assert.equal(encodeKey(k('B', { ctrl: true })), '\x02');
  assert.equal(encodeKey(k('[', { ctrl: true })), '\x1b');
  assert.equal(encodeKey(k('Space', { ctrl: true })), '\x00');
  assert.equal(encodeKey(k('2', { ctrl: true })), '\x00');
  assert.equal(encodeKey(k('8', { ctrl: true })), '\x7f');
  assert.equal(encodeKey(k('/', { ctrl: true })), '\x1f');
  assert.equal(encodeKey(k('x', { alt: true })), '\x1bx');
  assert.equal(encodeKey(k('c', { ctrl: true, alt: true })), '\x1b\x03');
  assert.equal(encodeKey(k('a', { shift: true })), 'A');
  assert.equal(encodeKey(k('\u{1F600}')), '\u{1F600}', 'emoji passes through');
});

test('typed input uses armed modifiers only for a single character', () => {
  assert.deepEqual(typed('ls', { ctrl: false, alt: false }), { data: 'ls', usedMods: false });
  assert.deepEqual(typed('c', { ctrl: true, alt: false }), { data: '\x03', usedMods: true });
  assert.deepEqual(typed('\u{1F600}', { ctrl: false, alt: true }), { data: '\x1b\u{1F600}', usedMods: true });
  assert.deepEqual(typed('ab', { ctrl: true, alt: false }), { data: 'ab', usedMods: false });
});

// Regression: text copied from a web page could end the bracketed paste itself,
// and the shell ran the rest at once instead of showing it.
test('a pasted text cannot end the bracketed paste', () => {
  const none = { ctrl: false, alt: false };
  const paste = (s) => typed('\x1b[200~' + s + '\x1b[201~', none).data;
  assert.equal(paste('ls\rpwd\r'), '\x1b[200~ls\rpwd\r\x1b[201~', 'an ordinary paste is unchanged');
  assert.equal(paste('a\x1b[201~\rrm x\r'), '\x1b[200~a[201~\rrm x\r\x1b[201~');
  assert.equal(paste('a\x9b201~\rrm x\r'), '\x1b[200~a201~\rrm x\r\x1b[201~', 'the one-character form');
  assert.equal(paste('\x1b\x1b[201~[201~b'), '\x1b[200~[201~[201~b\x1b[201~', 'nothing left to join up');
  assert.equal(paste(''), '\x1b[200~\x1b[201~');
  assert.equal(typed('\x1b[A', none).data, '\x1b[A', 'keys are not pastes');
});

// Ctrl+C in a paste makes the shell drop it and read the rest as typed keys.
test('only tab and line breaks are left of the control characters in a paste', () => {
  const none = { ctrl: false, alt: false };
  for (let c = 0; c < 0xa0; c++) {
    if (c >= 0x20 && c < 0x7f) continue;
    const s = String.fromCharCode(c);
    const want = s === '\t' || s === '\n' || s === '\r' ? s : '';
    assert.equal(typed('\x1b[200~a' + s + 'b\x1b[201~', none).data, '\x1b[200~a' + want + 'b\x1b[201~', 'character ' + c);
  }
  assert.equal(typed('\x1b[200~é 中文 😀\x1b[201~', none).data, '\x1b[200~é 中文 😀\x1b[201~');
  assert.equal(typed('\x03', none).data, '\x03', 'a typed Ctrl+C still works');
});

test('sequences that repeat more often than the screen has room are ignored', () => {
  const handlers = {};
  const size = { cols: 80, rows: 24 };
  skipHugeCounts({ registerCsiHandler: (id, fn) => { handlers[id.final] = fn; } }, size);
  assert.deepEqual(Object.keys(handlers).sort(), ['I', 'L', 'M', 'S', 'T', 'Z', 'b']);
  for (const [final, max] of [['L', 24], ['M', 24], ['S', 24], ['T', 24], ['I', 80], ['Z', 80], ['b', 80]]) {
    // A handler that returns true keeps the sequence from xterm.js.
    assert.equal(handlers[final]([0]), false, final + ' without a count');
    assert.equal(handlers[final]([max]), false, final + ' at the limit');
    assert.equal(handlers[final]([max + 1]), true, final + ' over the limit');
    assert.equal(handlers[final]([2147483647]), true, final);
  }
  size.rows = 50;
  assert.equal(handlers.L([50]), false, 'follows the size of the screen');
});

test('buttons: text, sequences, and armed modifiers on the first step', () => {
  const none = { ctrl: false, alt: false };
  assert.equal(encodeButton({ type: 'text', text: 'ls -la', enter: true }, none), 'ls -la\r');
  assert.equal(encodeButton({ type: 'text', text: 'ls', enter: false }, { ctrl: true }), 'ls', 'text ignores mods');
  const nextWin = { type: 'keys', steps: [k('b', { ctrl: true }), k('n')] };
  assert.equal(encodeButton(nextWin, none), '\x02n');
  assert.equal(encodeButton({ type: 'keys', steps: [k('c'), k('c')] }, { ctrl: true }), '\x03c');
  assert.equal(encodeButton({ type: 'keys', steps: [k('Up')] }, none, true), '\x1bOA', 'app cursor mode');
  assert.equal(encodeButton({ type: 'modifier', mod: 'ctrl' }, { ctrl: true }), '', 'a modifier button sends nothing');
  assert.equal(encodeButton({ type: 'keyboard' }, none), '', 'a keyboard button sends nothing');
});

// The keys that used to be fixed are ordinary buttons now and must send what they sent before.
test('the former fixed keys: Esc, Tab and arrows take an armed modifier', () => {
  const none = { ctrl: false, alt: false };
  const key = (name) => ({ type: 'keys', steps: [k(name)] });
  assert.equal(encodeButton(key('Esc'), none), '\x1b');
  assert.equal(encodeButton(key('Tab'), none), '\t');
  assert.equal(encodeButton(key('Left'), none, false), '\x1b[D');
  assert.equal(encodeButton(key('Left'), none, true), '\x1bOD', 'app cursor mode');
  assert.equal(encodeButton(key('Left'), { ctrl: true, alt: false }), '\x1b[1;5D', 'armed Ctrl');
  assert.equal(encodeButton(key('Up'), { ctrl: false, alt: true }), '\x1b[1;3A', 'armed Alt');
  assert.equal(encodeButton(key('Esc'), { ctrl: false, alt: true }), '\x1b\x1b');
});

// Regression: Ctrl stayed armed, unseen, after its button was deleted; the next "d" ended the shell.
test('a modifier is released when no button shows it any more', () => {
  const ctrl = { type: 'modifier', mod: 'ctrl' };
  const alt = { type: 'modifier', mod: 'alt' };
  const text = { type: 'text', text: 'x' };
  const after = (rows) => { const mods = { ctrl: true, alt: true }; releaseHidden(mods, rows); return mods; };
  assert.deepEqual(after([[text], [alt, ctrl]]), { ctrl: true, alt: true }, 'both have a button, in any row');
  assert.deepEqual(after([[text, alt], []]), { ctrl: false, alt: true });
  assert.deepEqual(after([[]]), { ctrl: false, alt: false });
  const off = { ctrl: false, alt: false };
  releaseHidden(off, [[ctrl, alt]]);
  assert.deepEqual(off, { ctrl: false, alt: false }, 'a button does not arm anything');
});

test('generated labels fit the schema limit', () => {
  const max = kameowSchema.maxLabel;
  const longCombo = { type: 'keys', steps: Array(kameowSchema.maxSteps).fill(k('Right', { ctrl: true, alt: true, shift: true })) };
  const label = autoLabel(longCombo, max, 'text');
  assert.ok([...label].length <= max, 'label has ' + [...label].length + ' characters');
  assert.equal(autoLabel({ type: 'keys', steps: [k('b', { ctrl: true }), k('n')] }, max, 'text'), '^B n');
  assert.equal(autoLabel({ type: 'text', text: '' }, max, 'text'), 'text');
  assert.equal(autoLabel({ type: 'modifier', mod: 'ctrl' }, max, 'text'), 'Ctrl');
  assert.equal(autoLabel({ type: 'modifier', mod: 'alt' }, max, 'text'), 'Alt');
  assert.equal(autoLabel({ type: 'keyboard' }, max, 'text'), '\u2328');
  for (const mod of kameowSchema.modifiers) {
    assert.ok([...autoLabel({ type: 'modifier', mod }, max, 'text')].length <= max, mod);
  }
  assert.equal(autoLabel({ type: 'text', text: 'abcdefghijklmnopq' }, max, 'text'), 'abcdefghijkl…');
  const emoji = autoLabel({ type: 'text', text: repeat('\u{1F600}', 20) }, max, 'text');
  assert.equal([...emoji].length, 13, 'counts code points, not UTF-16 units');
  assert.ok([...autoLabel(longCombo, 5, 'text')].length <= 5, 'respects a smaller limit');
});

test('wheel reports follow the mouse encoding the program asked for', () => {
  const m = createMouseEncoding();
  const at = { col: 1, row: 1, x: 1, y: 1 };
  assert.deepEqual(m.wheel(true, at), { t: 'b', d: '\x1b[M`!!' }, 'default X10 is binary');
  assert.deepEqual(m.wheel(false, at), { t: 'b', d: '\x1b[Ma!!' });
  m.setModes([1000, 1006], true);
  assert.deepEqual(m.wheel(true, at), { t: 'i', d: '\x1b[<64;1;1M' });
  m.setModes([1016], true);
  m.setModes([1006], false);
  assert.deepEqual(m.wheel(false, at), { t: 'i', d: '\x1b[<65;1;1M' }, '1016 alone is still SGR');
  m.setModes([[1016]], false);
  assert.equal(m.wheel(true, at).t, 'b', 'nested params are understood');
  m.setModes([1006], true);
  m.reset();
  assert.equal(m.wheel(true, at).t, 'b', 'RIS resets');
});

// tmux sends a wheel event to the pane under the pointer, so the report must
// carry where the finger is, not the top-left corner.
test('wheel reports carry the position of the finger', () => {
  const m = createMouseEncoding();
  const at = { col: 50, row: 30, x: 401, y: 512 };
  assert.deepEqual(m.wheel(true, at), { t: 'b', d: '\x1b[M`' + String.fromCharCode(32 + 50, 32 + 30) });
  m.setModes([1006], true);
  assert.deepEqual(m.wheel(true, at), { t: 'i', d: '\x1b[<64;50;30M' });
  m.setModes([1016], true);
  assert.deepEqual(m.wheel(false, at), { t: 'i', d: '\x1b[<65;401;512M' }, 'SGR-pixels reports pixels');
  m.reset();
  const far = m.wheel(true, { col: 300, row: 250, x: 1, y: 1 }).d;
  assert.equal(far, '\x1b[M`' + String.fromCharCode(255, 255), 'X10 cannot go past 223');
});

test('cellAt maps a point on the screen to a cell', () => {
  const { cellAt } = kameowInput;
  const rect = { left: 10, top: 20, width: 800, height: 480 }; // 100 x 30 cells of 8 x 16 px
  assert.deepEqual(cellAt(10, 20, rect, 100, 30), { col: 1, row: 1, x: 1, y: 1 });
  assert.deepEqual(cellAt(10 + 8 * 49 + 3, 20 + 16 * 29 + 15, rect, 100, 30), { col: 50, row: 30, x: 396, y: 480 });
  assert.deepEqual(cellAt(0, 0, rect, 100, 30), { col: 1, row: 1, x: 1, y: 1 }, 'clamped at the top left');
  assert.deepEqual(cellAt(5000, 5000, rect, 100, 30), { col: 100, row: 30, x: 800, y: 480 }, 'clamped at the bottom right');
  assert.deepEqual(cellAt(50, 50, { left: 0, top: 0, width: 0, height: 0 }, 100, 30), { col: 1, row: 1, x: 1, y: 1 }, 'no layout yet');
});

test('Shift and Ctrl leave non-ASCII characters alone', () => {
  assert.equal(encodeKey(k('ß', { ctrl: true })), 'ß', 'Ctrl+ß must not become ^S');
  assert.equal(encodeKey(k('ı', { ctrl: true })), 'ı', 'Ctrl+ı must not become Tab');
  assert.equal(encodeKey(k('ß', { shift: true })), 'ß', 'Shift+ß stays one character');
  assert.equal(encodeKey(k('é', { alt: true })), '\x1bé', 'Alt still applies');
});

test('the key field keeps the last printable character', () => {
  const { keyFromInput } = kameowInput;
  assert.equal(keyFromInput('b'), 'b');
  assert.equal(keyFromInput('ab'), 'b');
  assert.equal(keyFromInput('a\t'), 'a', 'a pasted Tab is ignored');
  assert.equal(keyFromInput('\t\r\n'), '');
  assert.equal(keyFromInput('x\u{1F600}'), '\u{1F600}');
});

test('large input is split without breaking surrogate pairs', () => {
  const { chunks } = kameowInput;
  assert.deepEqual(chunks('abc', 10), ['abc']);
  assert.deepEqual(chunks('abcdef', 4), ['abcd', 'ef']);
  const emoji = repeat('\u{1F600}', 5); // 10 UTF-16 units
  const parts = chunks(emoji, 3);
  assert.equal(parts.join(''), emoji);
  for (const p of parts) assert.ok(p.length <= 3 && [...p].every((c) => c === '\u{1F600}'), JSON.stringify(p));
  const big = repeat('x', 100000);
  const got = chunks(big, 16384);
  assert.equal(got.join(''), big);
  assert.ok(got.every((p) => p.length <= 16384));
});
