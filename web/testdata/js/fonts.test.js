// Tests for web/fonts.js against a fake device that resolves fonts the way a
// browser does: per character, the first font in the family list that has it.
const { findFonts, choose, saved, save, SYSTEM, FALLBACK, WIDE_RANGES } = kameowFonts;

// fakeDevice: installed maps a font name to { latin, wide?, widths? }: the
// width of each Latin character (or per-character widths), and of a wide
// character when the font has them. A wide character no listed font has
// comes from the system Chinese font, systemWide pixels wide. localCJK is
// the width of the Chinese font local() finds (0: none); with
// ignoreSizeAdjust the browser loads faces but does not resize them.
function fakeDevice(installed, opts) {
  opts = opts || {};
  const generic = { monospace: { latin: 8 }, serif: { latin: 7, widths: { i: 3, l: 3 } } };
  const faces = {};
  const loads = [];
  const isWide = (c) => c.charCodeAt(0) >= 0x1100;
  const fontsOf = (fam) => fam.split(',').map((s) => s.trim().replace(/^"|"$/g, ''));
  const lookup = (n) => faces[n] || generic[n] || installed[n];
  function width(fam, c) {
    for (const n of fontsOf(fam)) {
      const f = lookup(n);
      if (!f) continue;
      if (isWide(c)) { if (f.wide) return f.wide; continue; }
      if (f.latin === undefined) continue;
      return f.widths && f.widths[c] !== undefined ? f.widths[c] : f.latin;
    }
    return isWide(c) ? opts.systemWide || 14 : 8;
  }
  return {
    loads,
    measure(fam, text) {
      let w = 0;
      for (const c of text) if (c !== '\n') w += width(fam, c);
      return w;
    },
    loadFace(name, source, desc) {
      loads.push({ name, source, desc });
      if (!opts.localCJK) return Promise.resolve(false);
      const scale = desc.sizeAdjust && !opts.ignoreSizeAdjust ? parseFloat(desc.sizeAdjust) / 100 : 1;
      faces[name] = { wide: opts.localCJK * scale };
      return Promise.resolve(true);
    },
  };
}
const names = (found) => found.map((f) => f.name);
// fitting names the fonts found to be proportional.
const fitting = (found) => names(found.filter((f) => f.fits));
const near = (got, want, msg) => assert.ok(Math.abs(got - want) < 1e-9, (msg ? msg + ': ' : '') + 'got ' + got + ', want ' + want);

test('a Latin-only font gets the system Chinese font resized to two cells', async () => {
  const dev = fakeDevice({ Menlo: { latin: 8.4 } }, { localCJK: 14 });
  const found = await findFonts(dev);
  assert.deepEqual(fitting(found), [SYSTEM, 'Menlo']);
  for (const f of found) {
    assert.equal(dev.measure(f.family, '中'), 16.8, f.name);
    assert.equal(dev.measure(f.family, '中文'), dev.measure(f.family, '0123'), f.name);
  }
  assert.equal(found[0].family, 'ui-monospace, "Menlo", "Consolas", "kameow-cjk-fit-0", monospace');
  const fit = dev.loads.find((l) => l.name === 'kameow-cjk-fit-0');
  assert.equal(fit.desc.sizeAdjust, '120.000%');
  assert.equal(fit.desc.unicodeRange, WIDE_RANGES);
  assert.ok(/^local\("PingFang TC Regular"\), /.test(fit.source), fit.source);
});

test('a font drawn with Chinese characters two letters wide is used as it is', async () => {
  const dev = fakeDevice({ 'Sarasa Mono TC': { latin: 7, wide: 14 } }, { localCJK: 14 });
  const found = await findFonts(dev);
  assert.deepEqual(names(found), [SYSTEM, 'Sarasa Mono TC']);
  assert.equal(found[1].family, '"Sarasa Mono TC", monospace', 'no resized face');
});

test('the system font is offered resized, then the installed fonts in list order', async () => {
  const dev = fakeDevice({
    'JetBrains Mono': { latin: 8.4 }, 'Noto Sans Mono CJK TC': { latin: 7, wide: 14 },
  }, { localCJK: 15 });
  assert.deepEqual(names(await findFonts(dev)), [SYSTEM, 'Noto Sans Mono CJK TC', 'JetBrains Mono']);
});

test('fonts the device does not have are not offered', async () => {
  const found = await findFonts(fakeDevice({}, { localCJK: 14 }));
  assert.deepEqual(names(found), [SYSTEM], 'only the generic monospace font, resized');
});

test('a font whose Chinese characters are not two letters wide is left out', async () => {
  // The CJK part of this font is too narrow, and it has its own, so resizing the system one does not help.
  const dev = fakeDevice({ 'MS Gothic': { latin: 7, wide: 13 } }, { localCJK: 14 });
  assert.deepEqual(names(await findFonts(dev)), [SYSTEM]);
});

test('a font that is not monospaced is left out', async () => {
  const dev = fakeDevice({ 'Courier New': { latin: 8, widths: { i: 4 } } }, { localCJK: 14 });
  assert.deepEqual(names(await findFonts(dev)), [SYSTEM]);
});

test('without size-adjust only fonts that are already two letters wide are offered', async () => {
  const dev = fakeDevice({
    Menlo: { latin: 8.4 }, 'WenQuanYi Zen Hei Mono': { latin: 7, wide: 14 },
  }, { localCJK: 14, ignoreSizeAdjust: true });
  const found = await findFonts(dev);
  assert.deepEqual(fitting(found), ['WenQuanYi Zen Hei Mono']);
  assert.deepEqual(names(found), [SYSTEM, 'WenQuanYi Zen Hei Mono'], 'the system font can still be chosen');
});

test('without a Chinese font to resize only fonts already two letters wide are offered', async () => {
  const dev = fakeDevice({ Menlo: { latin: 8.4 }, MingLiU: { latin: 7, wide: 14 } }, { localCJK: 0 });
  assert.deepEqual(fitting(await findFonts(dev)), ['MingLiU']);
  assert.equal(dev.loads.length, 1, 'no resized face is tried once the Chinese font is missing');
});

test('only the system font, as it is, is offered when no font can be made proportional', async () => {
  const found = await findFonts(fakeDevice({ Menlo: { latin: 8.4 } }));
  assert.deepEqual(found, [{ name: SYSTEM, family: FALLBACK, fits: false }]);
  assert.equal(choose(found, null).name, SYSTEM);
});

// Regression: in Safari ui-monospace has Chinese characters of its own, so
// the resized ones are never used. The system font was dropped from the menu
// and there was no way back from the font that replaced it.
test('a system font with its own narrow Chinese characters stays in the menu, but is not the default', async () => {
  const dev = fakeDevice({ 'ui-monospace': { latin: 8.65, wide: 13.89 }, Menlo: { latin: 8.43 } }, { localCJK: 14 });
  const found = await findFonts(dev);
  assert.deepEqual(names(found), [SYSTEM, 'Menlo']);
  assert.deepEqual(found[0], { name: SYSTEM, family: FALLBACK, fits: false });
  assert.equal(choose(found, null).name, 'Menlo', 'a font without gaps by default');
  assert.equal(choose(found, SYSTEM).name, SYSTEM, 'the user can go back');
});

test('choose keeps the saved font while the device has it', () => {
  const found = [{ name: SYSTEM, family: 'a', fits: true }, { name: 'Menlo', family: 'b', fits: true }];
  assert.equal(choose(found, 'Menlo').name, 'Menlo');
  assert.equal(choose(found, 'Gone Mono').name, SYSTEM);
  assert.equal(choose(found, null).name, SYSTEM);
  assert.equal(choose([], 'Menlo'), null);
});

test('the choice is kept in storage, and broken storage is ignored', () => {
  const data = {};
  const storage = { getItem: (k) => (k in data ? data[k] : null), setItem: (k, v) => { data[k] = String(v); } };
  assert.equal(saved(storage), null);
  assert.ok(save(storage, 'Menlo'));
  assert.equal(saved(storage), 'Menlo');
  const broken = { getItem: () => { throw new Error('denied'); }, setItem: () => { throw new Error('denied'); } };
  assert.equal(saved(broken), null);
  assert.equal(save(broken, 'Menlo'), false);
  assert.equal(saved(null), null);
  assert.equal(save(null, 'Menlo'), false);
});

test('the resized face covers exactly the characters xterm.js draws two cells wide', () => {
  const ranges = WIDE_RANGES.split(', ').map((r) => r.slice(2).split('-').map((h) => parseInt(h, 16)));
  const inRange = (cp) => ranges.some(([lo, hi]) => cp >= lo && cp <= hi);
  for (const cp of [0x1100, 0x2329, 0x3000, 0x3001, 0x3042, 0x4e2d, 0xac00, 0xff0c, 0xffe5, 0x20000]) {
    assert.ok(inRange(cp), cp.toString(16) + ' is wide');
  }
  for (const cp of [0x41, 0x7e, 0xe9, 0x2500, 0x303f, 0xff61, 0xff9f, 0x1f600]) {
    assert.ok(!inRange(cp), cp.toString(16) + ' is narrow');
  }
});
