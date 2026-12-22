// Tests for web/copy.js against a fake terminal buffer.
const { bufferText, copyText } = kameowCopy;

// fakeBuffer imitates term.buffer.active. A row that starts with '>' is the
// continuation of the row above (isWrapped). As in xterm.js,
// translateToString(true) leaves out cells never written, not written spaces.
function fakeBuffer(rows, opts) {
  opts = opts || {};
  const baseY = opts.baseY || 0;
  return {
    type: opts.type || 'normal',
    length: rows.length,
    baseY,
    viewportY: opts.viewportY === undefined ? baseY : opts.viewportY,
    getLine(i) {
      if (i < 0 || i >= rows.length) return undefined;
      const wrapped = rows[i].startsWith('>');
      const s = wrapped ? rows[i].slice(1) : rows[i];
      return { isWrapped: wrapped, translateToString: (trim) => (trim ? s : s + '   ') };
    },
  };
}
const text = (rows, opts) => bufferText(fakeBuffer(rows, opts)).text;
// shown is the text from where the view opens.
const shown = (rows, opts) => { const r = bufferText(fakeBuffer(rows, opts)); return r.text.slice(r.at); };

test('every row of the scrollback and the screen is a line', () => {
  assert.equal(text(['$ ls', 'a  b', '$'], { baseY: 1 }), '$ ls\na  b\n$');
});

test('a line wrapped by the terminal is copied as one line', () => {
  assert.equal(text(['$ echo https://exam', '>ple.com/a/very/lon', '>g/path', '$']), '$ echo https://example.com/a/very/long/path\n$');
  assert.equal(text(['one two ', '>three']), 'one two three', 'a space at the wrap is kept');
});

test('a scrollback that starts in the middle of a wrapped line keeps what is left of it', () => {
  assert.equal(text(['>tail of a trimmed line', 'next']), 'tail of a trimmed line\nnext');
});

test('padding is left out, blank lines between text are kept', () => {
  assert.equal(text(['a   ', '', '  b', '', '   ', '']), 'a\n\n  b');
  assert.equal(text(['', '', '']), '');
  assert.equal(text([]), '');
});

test('non-breaking spaces become spaces, as in a copy from xterm.js', () => {
  assert.equal(text(['ls\u00a0-la']), 'ls -la');
});

test('wide characters and emoji are kept', () => {
  assert.equal(text(['中文', '>字😀 x']), '中文字😀 x');
});

test('the view opens where the terminal is scrolled to', () => {
  const rows = ['one', 'two', '>two more', 'three', 'four'];
  assert.equal(shown(rows, { baseY: 3, viewportY: 0 }), 'one\ntwotwo more\nthree\nfour');
  assert.equal(shown(rows, { baseY: 4, viewportY: 3 }), 'three\nfour');
  assert.equal(shown(rows, { baseY: 4, viewportY: 2 }), 'twotwo more\nthree\nfour', 'from the start of a wrapped line');
});

test('the view opens at the end when the terminal is not scrolled back', () => {
  assert.equal(shown(['one', 'two', 'three', ''], { baseY: 2 }), '');
  assert.equal(shown(['one', '', ''], { baseY: 2, viewportY: 1 }), '', 'only blank lines from there');
});

test('of a full-screen program only its screen is copied', () => {
  // A resize leaves old rows above the screen of the alternate buffer.
  assert.equal(text(['old', '', 'one', 'two', ':'], { type: 'alternate', baseY: 2 }), 'one\ntwo\n:');
  assert.equal(text(['old', '>rest', 'two'], { type: 'alternate', baseY: 1 }), 'rest\ntwo');
});

test('copyText uses the clipboard API when the browser has it', async () => {
  const got = [];
  const ok = await copyText('hi', { write: (s) => { got.push(s); return Promise.resolve(); }, legacy() { throw new Error('not needed'); } });
  assert.equal(ok, true);
  assert.deepEqual(got, ['hi']);
});

test('copyText falls back when there is no clipboard API or it refuses', async () => {
  const refuse = () => Promise.reject(new Error('NotAllowedError'));
  for (const write of [null, refuse]) {
    assert.equal(await copyText('hi', { write, legacy: () => true }), true);
    assert.equal(await copyText('hi', { write, legacy: () => false }), false, 'a refusal is reported');
    assert.equal(await copyText('hi', { write, legacy() { throw new Error('unsupported'); } }), false);
  }
});

test('without a clipboard API the fallback runs before copyText returns', () => {
  // Browsers allow it only while the tap is being handled.
  let ran = false;
  copyText('hi', { write: null, legacy() { ran = true; return true; } });
  assert.ok(ran);
});
