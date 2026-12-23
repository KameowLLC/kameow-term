// Tests for web/copy.js against a fake terminal buffer.
const { bufferText, fitCells, fitSize, copyText } = kameowCopy;

// fakeBuffer imitates term.buffer.active. A row that starts with '>' is the
// continuation of the row above (isWrapped). As in xterm.js,
// translateToString(true) leaves out cells never written, not written spaces.
// Characters from U+1100 on take two cells, the second one empty.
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
      const cells = [];
      for (const c of s) {
        const wide = c.codePointAt(0) >= 0x1100 && !'→─│'.includes(c);
        cells.push([c, wide ? 2 : 1]);
        if (wide) cells.push(['', 0]);
      }
      return {
        isWrapped: wrapped,
        length: cells.length,
        translateToString: (trim) => (trim ? s : s + '   '),
        getCell: (x) => cells[x] && { getChars: () => cells[x][0], getWidth: () => cells[x][1] },
      };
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

// They can show a command in another order than it is copied.
test('characters that change the direction of text are made visible', () => {
  for (const c of [0x202a, 0x202b, 0x202c, 0x202d, 0x202e, 0x2066, 0x2067, 0x2068, 0x2069]) {
    assert.equal(text(['echo #' + String.fromCharCode(c) + 'hs']), 'echo #\u{fffd}hs', c.toString(16));
  }
  assert.equal(text(['שלום \u{200f}عربي']), 'שלום \u{200f}عربي', 'text written from right to left is kept');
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

test('bufferText tells how many cells each character outside ASCII takes', () => {
  assert.deepEqual(bufferText(fakeBuffer(['ab → 中', 'plain', '> （x'])).cells, { '→': 1, '中': 2, '（': 2 });
});

// A font 7 pixels wide in which arrows and lines are not.
const measure = (c) => ({ '→': 8.4, '─': 7.42, '│': 7.42, '中': 14, '😀': 17.5 }[c] || 7);

test('characters that do not fill their cells are spaced to do so', () => {
  const cells = { '→': 1, '─': 1, '│': 1, '中': 2, '😀': 2 };
  assert.deepEqual(fitCells('a→b', cells, measure), [{ text: 'a', spacing: 0 }, { text: '→', spacing: -1.4 }, { text: 'b', spacing: 0 }]);
  assert.deepEqual(fitCells('│──│ 中😀', cells, measure),
    [{ text: '│──│', spacing: -0.42 }, { text: ' 中', spacing: 0 }, { text: '😀', spacing: -3.5 }], 'neighbors with the same spacing stay together');
});

test('fitCells keeps the text as it is', () => {
  const s = 'a→b\n\n中文😀 e' + String.fromCharCode(0x301) + ' ─ end\n';
  const runs = fitCells(s, { '→': 1, '中': 2, '文': 2, '😀': 2, '─': 1 }, measure);
  assert.equal(runs.map((r) => r.text).join(''), s);
  assert.deepEqual(fitCells('', {}, measure), []);
});

test('the text is as large as in the terminal when a full row fits, else smaller', () => {
  assert.equal(fitSize(14, 371, 400), 14);
  assert.equal(fitSize(14, 371, 371), 14);
  assert.equal(fitSize(14, 371, 350), 13.2);
  assert.equal(fitSize(14, 371, 0), 14, 'nothing to go by');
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
