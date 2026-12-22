// Tests for web/lang.js: which language the page is shown in.
const { AUTO, LANGUAGES, resolve, saved, save } = kameowLang;

// fakeStorage imitates localStorage.
function fakeStorage(data) {
  data = data || {};
  return {
    data,
    getItem: (k) => (k in data ? data[k] : null),
    setItem: (k, v) => { data[k] = String(v); },
  };
}

test('automatic follows the first language of the browser', () => {
  for (const [browser, want] of [
    ['en-TW', 'en'], ['en', 'en'], ['ja-JP', 'en'], ['', 'en'], [undefined, 'en'],
    ['zh-TW', 'zh-Hant'], ['zh-Hant-TW', 'zh-Hant'], ['zh', 'zh-Hant'], ['ZH-hk', 'zh-Hant'], ['zh-CN', 'zh-Hant'],
    ['zhx', 'en'],
  ]) assert.equal(resolve(AUTO, browser), want, String(browser));
});

test('a chosen language wins over the browser', () => {
  assert.equal(resolve('zh-Hant', 'en-TW'), 'zh-Hant');
  assert.equal(resolve('en', 'zh-TW'), 'en');
});

test('every language in the menu can be chosen, saved and read back', () => {
  assert.deepEqual(LANGUAGES.map((l) => l.code), ['en', 'zh-Hant']);
  for (const l of [...LANGUAGES, { code: AUTO }]) {
    const st = fakeStorage();
    assert.equal(save(st, l.code), true);
    assert.equal(saved(st), l.code);
    if (l.code !== AUTO) assert.equal(resolve(saved(st), 'ja'), l.code);
  }
});

test('nothing saved, or an unknown language, counts as automatic', () => {
  assert.equal(saved(fakeStorage()), AUTO);
  for (const v of ['', 'fr', 'zh-hant', 'constructor']) {
    const st = fakeStorage();
    save(st, v);
    assert.equal(saved(st), AUTO, v);
    assert.equal(resolve(v, 'zh-TW'), 'zh-Hant', v);
    assert.equal(resolve(v, 'en'), 'en', v);
  }
});

test('storage that is missing or blocked is ignored', () => {
  const blocked = { getItem() { throw new Error('denied'); }, setItem() { throw new Error('denied'); } };
  for (const st of [null, blocked]) {
    assert.equal(saved(st), AUTO);
    assert.equal(save(st, 'en'), false);
  }
});

test('the language and the font are saved under different names', () => {
  const st = fakeStorage();
  save(st, 'zh-Hant');
  kameowFonts.save(st, 'Menlo');
  assert.equal(saved(st), 'zh-Hant');
  assert.equal(kameowFonts.saved(st), 'Menlo');
});
