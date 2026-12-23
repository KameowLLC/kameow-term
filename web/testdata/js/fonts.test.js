// Tests for web/fonts.js against a fake device that resolves fonts the way a
// browser does: per character, the first font in the family list that has it.
const { findFonts, choose, load, saved, save, savedSize, saveSize, SIZES, DEFAULT_SIZE, SYSTEM, BUNDLED, FALLBACK } = kameowFonts;
const DEFAULT = BUNDLED[0];

// fakeDevice: installed maps a font name to { latin, wide?, widths? }: the
// width of each Latin character (or per-character widths), and of a wide
// character when the font has them. A wide character no listed font has
// comes from the system Chinese font, systemWide pixels wide. A bundled font,
// half as wide as the font size (14), exists once it is loaded; those named in
// broken never load. loads lists the ones asked for.
function fakeDevice(installed, opts) {
  opts = opts || {};
  const generic = { monospace: { latin: 8 }, serif: { latin: 7, widths: { i: 3, l: 3 } } };
  const fonts = Object.assign({}, generic, installed);
  const isWide = (c) => c.charCodeAt(0) >= 0x1100;
  const fontsOf = (fam) => fam.split(',').map((s) => s.trim().replace(/^"|"$/g, ''));
  function width(fam, c) {
    for (const n of fontsOf(fam)) {
      const f = fonts[n];
      if (!f) continue;
      if (isWide(c)) { if (f.wide) return f.wide; continue; }
      return f.widths && f.widths[c] !== undefined ? f.widths[c] : f.latin;
    }
    return isWide(c) ? opts.systemWide || 14 : 8;
  }
  const loads = [];
  return {
    loads,
    measure(fam, text) {
      let w = 0;
      for (const c of text) if (c !== '\n') w += width(fam, c);
      return w;
    },
    load(fam) {
      const name = fontsOf(fam)[0];
      loads.push(name);
      if ((opts.broken || []).includes(name)) return Promise.resolve(false);
      fonts[name] = { latin: 7 };
      return Promise.resolve(true);
    },
  };
}
const names = (found) => found.map((f) => f.name);

test('the bundled font is the default: two letters are as wide as a Chinese character at its own size', async () => {
  const dev = fakeDevice({ Menlo: { latin: 8.4 } });
  const found = await findFonts(dev);
  assert.deepEqual(names(found), [...BUNDLED, SYSTEM]);
  const f = await choose(dev, found, null);
  assert.equal(f.name, DEFAULT);
  assert.equal(f.fits, true);
  assert.equal(dev.measure(f.family, '中'), 14, 'not resized');
  assert.equal(dev.measure(f.family, '中文'), dev.measure(f.family, '0123'));
});

test('the bundled font is followed by its symbols, then the system fonts, Traditional Chinese first', async () => {
  const [f] = await findFonts(fakeDevice({}));
  assert.ok(/^"Iosevka Charon Mono", "kameow-symbols", monospace, "PingFang TC", /.test(f.family), f.family);
});

test('without the default bundled font, none is offered', async () => {
  const dev = fakeDevice({ MingLiU: { latin: 7, wide: 14 } }, { broken: BUNDLED });
  const found = await findFonts(dev);
  assert.deepEqual(names(found), [SYSTEM, 'MingLiU']);
  assert.equal((await choose(dev, found, null)).name, 'MingLiU', 'a font without gaps by default');
});

test('the other bundled fonts are loaded only when they are used', async () => {
  const dev = fakeDevice({});
  const found = await findFonts(dev);
  assert.deepEqual(dev.loads, [DEFAULT]);
  const f = await choose(dev, found, BUNDLED[1]);
  assert.equal(f.name, BUNDLED[1]);
  assert.ok(dev.loads.includes(BUNDLED[1]) && !dev.loads.includes(BUNDLED[2]), String(dev.loads));
  assert.equal(dev.measure(f.family, '中文'), dev.measure(f.family, '0123'));
});

test('a saved bundled font that does not load gives way to the default', async () => {
  const dev = fakeDevice({}, { broken: [BUNDLED[1]] });
  assert.equal((await choose(dev, await findFonts(dev), BUNDLED[1])).name, DEFAULT);
});

test('only bundled fonts have to be loaded', async () => {
  const dev = fakeDevice({});
  assert.equal(await load(dev, { name: SYSTEM, family: FALLBACK, fits: false }), true);
  assert.deepEqual(dev.loads, []);
});

test('only the system font, as it is, is offered when nothing lines up', async () => {
  const dev = fakeDevice({ Menlo: { latin: 8.4 } }, { broken: BUNDLED });
  const found = await findFonts(dev);
  assert.deepEqual(found, [{ name: SYSTEM, family: FALLBACK, fits: false }]);
  assert.equal((await choose(dev, found, null)).name, SYSTEM);
});

test('the bundled fonts are left out where the system Chinese font is not twice as wide', async () => {
  assert.deepEqual(names(await findFonts(fakeDevice({}, { systemWide: 13 }))), [SYSTEM]);
});

test('installed fonts that line up are offered in list order', async () => {
  const dev = fakeDevice({
    'Ubuntu Mono': { latin: 7 }, // no Chinese characters: the system's are used
    'Sarasa Mono TC': { latin: 7, wide: 14 },
  });
  assert.deepEqual(names(await findFonts(dev)), [...BUNDLED, SYSTEM, 'Sarasa Mono TC', 'Ubuntu Mono']);
});

test('a font whose Chinese characters are not two letters wide is left out', async () => {
  const dev = fakeDevice({ 'MS Gothic': { latin: 7, wide: 13 }, 'Ubuntu Mono': { latin: 8.4 } });
  assert.deepEqual(names(await findFonts(dev)), [...BUNDLED, SYSTEM]);
});

test('a font that is not monospaced is left out', async () => {
  const dev = fakeDevice({ 'Ubuntu Mono': { latin: 7, widths: { i: 4 } } });
  assert.deepEqual(names(await findFonts(dev)), [...BUNDLED, SYSTEM]);
});

test('the system font is always offered, and marked when it has gaps', async () => {
  // Safari: ui-monospace has narrower Chinese characters of its own.
  const dev = fakeDevice({ 'ui-monospace': { latin: 8.65, wide: 13.89 } });
  const found = await findFonts(dev);
  assert.deepEqual(found[BUNDLED.length], { name: SYSTEM, family: FALLBACK, fits: false });
  assert.equal((await choose(dev, found, SYSTEM)).name, SYSTEM, 'the user can choose it');
  const lined = await findFonts(fakeDevice({ Consolas: { latin: 7 } }));
  assert.equal(lined[BUNDLED.length].name, SYSTEM);
  assert.equal(lined[BUNDLED.length].fits, true);
});

test('choose keeps the saved font while the device has it', async () => {
  const dev = fakeDevice({ MingLiU: { latin: 7, wide: 14 } });
  const found = await findFonts(dev);
  assert.equal((await choose(dev, found, 'MingLiU')).name, 'MingLiU');
  assert.equal((await choose(dev, found, 'Menlo')).name, DEFAULT, 'saved before, no longer offered');
  assert.equal(await choose(dev, [], 'MingLiU'), null);
});

test('the choice is kept in storage, and broken storage is ignored', () => {
  const data = {};
  const storage = { getItem: (k) => (k in data ? data[k] : null), setItem: (k, v) => { data[k] = String(v); } };
  assert.equal(saved(storage), null);
  assert.ok(save(storage, 'MingLiU'));
  assert.equal(saved(storage), 'MingLiU');
  const broken = { getItem: () => { throw new Error('denied'); }, setItem: () => { throw new Error('denied'); } };
  assert.equal(saved(broken), null);
  assert.equal(save(broken, 'MingLiU'), false);
  assert.equal(saved(null), null);
  assert.equal(save(null, 'MingLiU'), false);
});

test('the font size is kept in storage; anything not on the list is ignored', () => {
  const data = {};
  const storage = { getItem: (k) => (k in data ? data[k] : null), setItem: (k, v) => { data[k] = String(v); } };
  assert.ok(SIZES.includes(DEFAULT_SIZE));
  assert.equal(savedSize(storage), DEFAULT_SIZE);
  assert.ok(saveSize(storage, 18));
  assert.equal(savedSize(storage), 18);
  assert.equal(saved(storage), null, 'kept apart from the font');
  for (const bad of ['', '0', '-3', '9999', '14px', 'NaN']) {
    for (const k of Object.keys(data)) data[k] = bad;
    assert.equal(savedSize(storage), DEFAULT_SIZE, bad);
  }
  assert.equal(savedSize(null), DEFAULT_SIZE);
  assert.equal(saveSize(null, 18), false);
});
