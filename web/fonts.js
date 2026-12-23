// Terminal fonts: finds the fonts on this device in which a Chinese
// character is exactly as wide as two Latin characters, so wide characters
// fill their two terminal cells without gaps. No DOM access; the page passes
// in an env that measures text and loads the bundled fonts. Also the font
// size. Tested in testdata/js/fonts.test.js. Defines the global kameowFonts.
(function (root) {
  'use strict';

  // The bundled fonts (web/vendor/, declared in app.css), the default first.
  // Their characters are half as wide as the font size and the system's
  // Chinese characters are as wide as the font size, so the two line up
  // without resizing either.
  const BUNDLED = ['Iosevka Charon Mono', 'M PLUS 1 Code', 'Inconsolata'];
  const SYMBOLS = 'kameow-symbols'; // box-drawing and Braille characters for all of them

  // The system's monospaced font is always offered. The installed fonts are
  // offered when they are there and line up: fonts with Chinese characters of
  // their own, then Latin fonts half as wide as their size.
  const SYSTEM = 'system';
  const SYSTEM_FONTS = ['ui-monospace', 'Menlo', 'Consolas'];
  const INSTALLED = [
    'Sarasa Mono TC', 'Sarasa Term TC', 'Sarasa Mono SC', 'Noto Sans Mono CJK TC', 'LXGW WenKai Mono TC',
    'MingLiU', 'NSimSun', 'MS Gothic', 'BIZ UDGothic', 'Osaka-Mono', 'WenQuanYi Zen Hei Mono',
    'Iosevka', 'Iosevka Term', 'Ubuntu Mono',
  ];

  // Where the characters a font lacks come from: symbols from the system's
  // monospaced font, Chinese ones from its Traditional Chinese font.
  const REST = ['monospace', 'PingFang TC', 'Microsoft JhengHei', 'Noto Sans CJK TC', 'Noto Sans TC'];

  // FALLBACK is the system font as it is, with gaps between Chinese
  // characters: used before the fonts are measured, and when it does not fit.
  const FALLBACK = 'ui-monospace, Menlo, Consolas, "Noto Sans Mono CJK TC", monospace';
  const FONT_KEY = 'kameow-term.font';
  const SIZE_KEY = 'kameow-term.fontSize';
  const SIZES = [10, 11, 12, 13, 14, 15, 16, 17, 18, 20, 22, 24]; // in CSS pixels
  const DEFAULT_SIZE = 14;
  // Text shown in the font preview: ten digits are as wide as five characters.
  const SAMPLE = '0123456789|\n\u4e2d\u6587\u5b57\u5bec\u6e2c|';
  const TOLERANCE = 0.01; // of the expected width

  const GENERIC = new Set(['ui-monospace', 'monospace', 'serif', 'sans-serif']);
  const quote = (n) => (GENERIC.has(n) ? n : `"${n.replace(/["\\]/g, '')}"`);
  // family builds the CSS font-family list for fonts.
  const family = (fonts) => [...fonts, ...REST].map(quote).join(', ');
  const near = (got, want) => Math.abs(got - want) <= want * TOLERANCE;

  // installed reports whether the device has the named font: falling back
  // from it to a generic family changes the width of a probe text.
  function installed(env, name) {
    const probe = 'mmmmmmmmmmlli0\u4e2d';
    return ['monospace', 'serif'].some((g) => env.measure(`${quote(name)}, ${g}`, probe) !== env.measure(g, probe));
  }

  // proportional reports whether fam is monospaced and its wide characters
  // are exactly two of its Latin characters wide.
  function proportional(env, fam) {
    const latin = env.measure(fam, '0');
    return latin > 0 &&
      ['i', 'W', 'm'].every((c) => near(env.measure(fam, c), latin)) &&
      ['\u4e2d', '\uff0c'].every((c) => near(env.measure(fam, c), 2 * latin));
  }

  // load resolves to whether font, an entry of findFonts, can be used. Only the
  // bundled ones have to be loaded first.
  const load = (env, font) => (font.bundled ? env.load(font.family, 'M\u2500\u2801') : Promise.resolve(true));

  // findFonts returns the fonts to choose from, as [{ name, family, fits }]
  // with family a CSS font-family list, plus bundled: true for the bundled
  // ones. fits is true when the font is proportional here. The system font is
  // always listed, so there is a way back to it; the others are listed only
  // when they fit. env provides:
  //
  //   measure(family, text) → width in pixels at a fixed font size
  //   load(family, text)    → Promise<boolean>, true once the bundled fonts in
  //                           family that have the characters of text are loaded
  async function findFonts(env) {
    const found = [];
    // All bundled fonts are equally wide, so the default one stands for the
    // others here. They are loaded when they are used.
    const bundled = BUNDLED.map((n) => ({ name: n, family: family([n, SYMBOLS]), fits: true, bundled: true }));
    if (await load(env, bundled[0]) && proportional(env, bundled[0].family)) found.push(...bundled);
    const system = family(SYSTEM_FONTS);
    const fits = proportional(env, system);
    found.push({ name: SYSTEM, family: fits ? system : FALLBACK, fits });
    for (const n of INSTALLED) {
      const fam = family([n]);
      if (installed(env, n) && proportional(env, fam)) found.push({ name: n, family: fam, fits: true });
    }
    return found;
  }

  // choose resolves to the saved font if it is still offered, else the first
  // one that fits, else the system font. A font that does not load is passed
  // over.
  async function choose(env, found, saved) {
    for (const f of [...found.filter((f) => f.name === saved), ...found.filter((f) => f.fits), ...found]) {
      if (await load(env, f)) return f;
    }
    return null;
  }

  // The choices are kept in the browser (localStorage): which fonts exist and
  // which size is comfortable differ between devices, so they are not shared.
  function get(storage, key) {
    try { return storage ? storage.getItem(key) : null; } catch { return null; }
  }
  function put(storage, key, value) {
    try { storage.setItem(key, String(value)); return true; } catch { return false; }
  }
  const saved = (storage) => get(storage, FONT_KEY);
  const save = (storage, name) => put(storage, FONT_KEY, name);
  const savedSize = (storage) => SIZES.find((n) => String(n) === get(storage, SIZE_KEY)) || DEFAULT_SIZE;
  const saveSize = (storage, size) => put(storage, SIZE_KEY, size);

  root.kameowFonts = {
    findFonts, choose, load, saved, save, savedSize, saveSize, SIZES, DEFAULT_SIZE, SYSTEM, BUNDLED, FALLBACK, SAMPLE,
  };
})(globalThis);
