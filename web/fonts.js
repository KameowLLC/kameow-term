// Terminal fonts: finds the fonts on this device in which a Chinese
// character is exactly as wide as two Latin characters, so wide characters
// fill their two terminal cells without gaps. No DOM access; the page passes
// in an env that measures text and loads font faces. Tested in
// testdata/js/fonts.test.js. Defines the global kameowFonts.
(function (root) {
  'use strict';

  // Characters xterm.js draws two cells wide (its Unicode 6 width table).
  const WIDE_RANGES = 'U+1100-115F, U+2329-232A, U+2E80-303E, U+3040-A4CF, U+AC00-D7A3, ' +
    'U+F900-FAFF, U+FE10-FE19, U+FE30-FE6F, U+FF00-FF60, U+FFE0-FFE6, U+20000-2FFFD, U+30000-3FFFD';

  // System Chinese fonts, by full and PostScript name as local() needs them,
  // Traditional Chinese first. The first one the device has is resized to
  // fill two cells of a Latin-only monospaced font.
  const CJK_LOCAL = [
    'PingFang TC Regular', 'PingFangTC-Regular', // macOS, iOS
    'Microsoft JhengHei', 'Microsoft JhengHei Regular', 'MicrosoftJhengHeiRegular', // Windows
    'Noto Sans CJK TC Regular', 'NotoSansCJKtc-Regular', 'Noto Sans TC Regular', 'NotoSansTC-Regular',
    'Source Han Sans TC Regular', 'SourceHanSansTC-Regular',
    'Noto Sans CJK SC Regular', 'Noto Sans CJK JP Regular', // Android, Linux
    'PingFang SC Regular', 'Microsoft YaHei',
    'WenQuanYi Zen Hei', 'WenQuanYi Micro Hei', 'Droid Sans Fallback',
  ];
  const LOCAL_SOURCE = CJK_LOCAL.map((n) => `local("${n}")`).join(', ');

  // The first candidate is the system's monospaced font. The others are
  // offered when the device has them: fonts drawn with Chinese characters
  // two letters wide, then Latin-only monospaced fonts.
  const SYSTEM = 'system';
  const CANDIDATES = [
    { name: SYSTEM, fonts: ['ui-monospace', 'Menlo', 'Consolas'] },
    ...[
      'Sarasa Mono TC', 'Sarasa Term TC', 'Sarasa Mono SC', 'Noto Sans Mono CJK TC', 'Source Han Mono TC',
      'MingLiU', 'NSimSun', 'MS Gothic', 'WenQuanYi Zen Hei Mono', 'LXGW WenKai Mono TC',
      'SF Mono', 'Menlo', 'Monaco', 'Consolas', 'Cascadia Mono', 'Courier New', 'DejaVu Sans Mono',
      'Liberation Mono', 'Ubuntu Mono', 'JetBrains Mono', 'Fira Code', 'Source Code Pro', 'Hack',
      'IBM Plex Mono', 'Roboto Mono', 'Droid Sans Mono',
    ].map((n) => ({ name: n, fonts: [n] })),
  ];

  // FALLBACK is the system font as it is, with gaps between Chinese
  // characters: used before the fonts are measured, and when it does not fit.
  const FALLBACK = 'ui-monospace, Menlo, Consolas, "Noto Sans Mono CJK TC", monospace';
  const RAW_FACE = 'kameow-cjk';
  const FIT_FACE = 'kameow-cjk-fit-';
  const STORAGE_KEY = 'kameow-term.font';
  // Text shown in the font preview: ten digits are as wide as five characters.
  const SAMPLE = '0123456789|\n\u4e2d\u6587\u5b57\u5bec\u6e2c|';
  const TOLERANCE = 0.01; // of the expected width

  const GENERIC = new Set(['ui-monospace', 'monospace', 'serif', 'sans-serif']);
  const quote = (n) => (GENERIC.has(n) ? n : `"${n.replace(/["\\]/g, '')}"`);
  // family builds a CSS font-family list ending in the generic monospace.
  const family = (fonts, extra) => [...fonts, ...(extra ? [extra] : []), 'monospace'].map(quote).join(', ');
  const near = (got, want) => Math.abs(got - want) <= want * TOLERANCE;

  // installed reports whether the device has the named font: falling back
  // from it to a generic family changes the width of a probe text.
  function installed(env, name) {
    const probe = 'mmmmmmmmmmlli0\u4e2d';
    return ['monospace', 'serif'].some((g) => env.measure(`${quote(name)}, ${g}`, probe) !== env.measure(g, probe));
  }

  // proportional reports whether wide characters in family are exactly two
  // of its Latin characters wide.
  const proportional = (env, fam, latin) =>
    ['\u4e2d', '\uff0c'].every((c) => near(env.measure(fam, c), 2 * latin));

  // findFonts returns the fonts to choose from, as [{ name, family, fits }]
  // with family a CSS font-family list. fits is true when the font is
  // proportional here. The system font comes first and is always listed, so
  // there is a way back to it; the others are listed only when they fit. env
  // provides:
  //
  //   measure(family, text)             → width in pixels at the terminal's font size
  //   loadFace(name, source, descriptors) → Promise<boolean>, true once a FontFace loaded
  //
  // A Latin-only font is paired with the system Chinese font, resized
  // (size-adjust) so a Chinese character fills two cells. Every font is
  // measured after that; one that is still not proportional does not fit: the
  // browser ignored size-adjust, there is no Chinese font to resize, or the
  // font has narrower Chinese characters of its own, as ui-monospace has in
  // Safari. Putting the resized face first would override those, but Safari
  // then takes the row height from it: 24 px instead of 17.
  async function findFonts(env) {
    const raw = await env.loadFace(RAW_FACE, LOCAL_SOURCE, { unicodeRange: WIDE_RANGES });
    const rawWidth = raw ? env.measure(quote(RAW_FACE), '\u4e2d') : 0;

    // fittingFamily returns the font-family list in which candidate i is
    // proportional, or null.
    async function fittingFamily(c, i) {
      const plain = family(c.fonts);
      const latin = env.measure(plain, '0');
      if (!(latin > 0) || !['i', 'W', 'm'].every((ch) => near(env.measure(plain, ch), latin))) return null;
      if (proportional(env, plain, latin)) return plain;
      if (!(rawWidth > 0)) return null;
      const scale = (200 * latin) / rawWidth;
      const fit = FIT_FACE + i;
      if (!(await env.loadFace(fit, LOCAL_SOURCE, { unicodeRange: WIDE_RANGES, sizeAdjust: `${scale.toFixed(3)}%` }))) return null;
      const resized = family(c.fonts, fit);
      return proportional(env, resized, latin) ? resized : null;
    }

    const found = [];
    for (let i = 0; i < CANDIDATES.length; i++) {
      const c = CANDIDATES[i];
      if (c.name !== SYSTEM && !installed(env, c.name)) continue;
      const fam = await fittingFamily(c, i);
      if (fam) found.push({ name: c.name, family: fam, fits: true });
      else if (c.name === SYSTEM) found.push({ name: SYSTEM, family: FALLBACK, fits: false });
    }
    return found;
  }

  // choose returns the saved font if the device still has it, else the first
  // one that fits, else the first one (the system font).
  const choose = (found, saved) =>
    found.find((f) => f.name === saved) || found.find((f) => f.fits) || found[0] || null;

  // saved and save keep the choice in the browser (localStorage): which
  // fonts exist differs between devices, so the choice is not shared.
  function saved(storage) {
    try { return storage ? storage.getItem(STORAGE_KEY) : null; } catch { return null; }
  }
  function save(storage, name) {
    try { storage.setItem(STORAGE_KEY, name); return true; } catch { return false; }
  }

  root.kameowFonts = { findFonts, choose, saved, save, SYSTEM, FALLBACK, SAMPLE, WIDE_RANGES, LOCAL_SOURCE };
})(globalThis);
