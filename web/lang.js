// Interface language: decides which of the page's languages to show, from the
// user's choice on this device or, without one, from the browser. No DOM
// access; the texts themselves are in app.js (STRINGS). Tested in
// testdata/js/lang.test.js. Defines the global kameowLang.
(function (root) {
  'use strict';

  // The choice to follow the browser.
  const AUTO = 'auto';

  // The languages of the page. Each is named in its own language, so its
  // speakers find it whatever language the page is in.
  const LANGUAGES = [
    { code: 'en', name: 'English' },
    { code: 'zh-Hant', name: '\u7e41\u9ad4\u4e2d\u6587' },
  ];

  const STORAGE_KEY = 'kameow-term.lang';

  const isLanguage = (code) => LANGUAGES.some((l) => l.code === code);

  // resolve returns the language to show for a choice (a language code, or
  // AUTO). browserLang is navigator.language, the browser's first language:
  // any Chinese gets Traditional Chinese, everything else English.
  const resolve = (choice, browserLang) =>
    isLanguage(choice) ? choice : /^zh\b/i.test(browserLang || '') ? 'zh-Hant' : 'en';

  // saved and save keep the choice in the browser (localStorage), so each
  // device has its own. A missing or unknown value counts as AUTO.
  function saved(storage) {
    try {
      const v = storage.getItem(STORAGE_KEY);
      return isLanguage(v) ? v : AUTO;
    } catch { return AUTO; }
  }
  function save(storage, choice) {
    try { storage.setItem(STORAGE_KEY, choice); return true; } catch { return false; }
  }

  root.kameowLang = { AUTO, LANGUAGES, resolve, saved, save };
})(globalThis);
