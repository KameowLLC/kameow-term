// The page: terminal, key rows, the button editor, the settings and the copy
// view. Input encoding lives in input.js, the stored list client in store.js,
// the choice of font and language in fonts.js and lang.js, the text to copy in
// copy.js, and the key button rules (limits, key names) come from the server
// as schema.js.
(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  const schema = kameowSchema;
  const { typed, encodeButton, releaseHidden, autoLabel: makeLabel, createMouseEncoding, skipHugeCounts, cellAt, keyFromInput, chunks } = kameowInput;

  // What the user chooses for this device only; null when the browser blocks it.
  const storage = (() => { try { return window.localStorage; } catch { return null; } })();

  // ---------- i18n: which language is shown is decided in lang.js ----------
  const STRINGS = {
    en: {
      addKey: 'Add key', editKey: 'Edit key', keyCombo: 'Key combo', text: 'Text',
      stepsLabel: 'Keys (add steps for a sequence, e.g. Ctrl+B then n)', addStep: '+ Add step',
      textLabel: 'Text to send', autoEnter: 'Press Enter after sending',
      nameLabel: 'Button label (leave empty to generate one)',
      moveLeft: '\u2190 Left', moveRight: 'Right \u2192', del: 'Delete', cancel: 'Cancel', save: 'Save',
      done: 'Done', preview: 'Preview: ', char: 'Char \u2192', textFallback: 'text',
      saveFailed: 'could not save key buttons', loadFailed: 'could not load key buttons',
      conflict: 'key buttons were changed on another device and have been reloaded; please try again',
      stale: 'this button changed in the meantime; the list has been reloaded, please try again',
      signedOut: 'not signed in any more; reload the page to sign in again',
      lost: 'connection lost (code {code}); this is a new shell',
      openLink: 'Open {host}?',
      settings: 'Settings', language: 'Language', langAuto: 'Automatic (browser language)',
      font: 'Font', fontSize: 'Font size', fontSystem: 'System', fontSystemGaps: 'System (gaps between Chinese characters)',
      fontHint: 'Besides the system font, only fonts in which a Chinese character is exactly two letters wide are listed.',
      fontNone: 'No font on this device has Chinese characters exactly two letters wide; the terminal uses the system font.',
      special: 'Special key', specialLabel: 'What the button does',
      stickyCtrl: 'Ctrl (sticky: applies to the next key)', stickyAlt: 'Alt (sticky: applies to the next key)',
      keyboardToggle: 'Show or hide the keyboard',
      rowLabel: 'Row', rowN: 'Row {n}', addRow: '+ Row', removeRow: 'Remove row',
      copy: 'Copy', copyTitle: 'Copy text', copyAll: 'Copy all', close: 'Close',
      copyHint: 'Select text (on a touch screen, hold your finger on it), then tap Copy.',
      copyNone: 'No text is selected.', copied: 'Copied ({n} characters).',
      copyFailed: 'The browser did not allow copying. Select the text and use the browser\'s own Copy command.',
    },
    'zh-Hant': {
      addKey: '\u65b0\u589e\u6309\u9375', editKey: '\u7de8\u8f2f\u6309\u9375', keyCombo: '\u6309\u9375\u7d44\u5408', text: '\u6587\u5b57\u6307\u4ee4',
      stepsLabel: '\u6309\u9375\uff08\u53ef\u52a0\u591a\u6b65\uff0c\u4f8b\u5982 Ctrl+B \u4e4b\u5f8c\u518d\u6309 n\uff09', addStep: '+ \u52a0\u4e00\u6b65',
      textLabel: '\u8981\u9001\u51fa\u7684\u6587\u5b57', autoEnter: '\u9001\u51fa\u5f8c\u81ea\u52d5\u6309 Enter',
      nameLabel: '\u6309\u9215\u540d\u7a31\uff08\u7559\u7a7a\u81ea\u52d5\u7522\u751f\uff09',
      moveLeft: '\u2190 \u5de6\u79fb', moveRight: '\u53f3\u79fb \u2192', del: '\u522a\u9664', cancel: '\u53d6\u6d88', save: '\u5132\u5b58',
      done: '\u5b8c\u6210', preview: '\u9810\u89bd\uff1a', char: '\u5b57\u5143 \u2192', textFallback: '\u6587\u5b57',
      saveFailed: '\u6309\u9375\u8a2d\u5b9a\u5132\u5b58\u5931\u6557', loadFailed: '\u6309\u9375\u8a2d\u5b9a\u8f09\u5165\u5931\u6557',
      conflict: '\u6309\u9375\u8a2d\u5b9a\u5df2\u5728\u5176\u4ed6\u88dd\u7f6e\u4e0a\u8b8a\u66f4\uff0c\u5df2\u91cd\u65b0\u8f09\u5165\uff0c\u8acb\u518d\u8a66\u4e00\u6b21',
      stale: '\u9019\u500b\u6309\u9375\u525b\u525b\u88ab\u8b8a\u66f4\u904e\uff0c\u5df2\u91cd\u65b0\u8f09\u5165\uff0c\u8acb\u518d\u8a66\u4e00\u6b21',
      lost: '\u9023\u7dda\u4e2d\u65b7\uff08\u4ee3\u78bc {code}\uff09\uff0c\u9019\u662f\u65b0\u7684 shell',
      signedOut: '\u767b\u5165\u5df2\u5931\u6548\uff0c\u8acb\u91cd\u65b0\u6574\u7406\u9801\u9762\u4ee5\u91cd\u65b0\u767b\u5165',
      openLink: '\u8981\u958b\u555f {host} \u55ce\uff1f',
      settings: '\u8a2d\u5b9a', language: '\u8a9e\u8a00', langAuto: '\u81ea\u52d5\uff08\u4f9d\u700f\u89bd\u5668\u8a9e\u8a00\uff09',
      font: '\u5b57\u578b', fontSize: '\u5b57\u578b\u5927\u5c0f', fontSystem: '\u7cfb\u7d71\u9810\u8a2d', fontSystemGaps: '\u7cfb\u7d71\u9810\u8a2d\uff08\u4e2d\u6587\u5b57\u4e4b\u9593\u6709\u9593\u9699\uff09',
      fontHint: '\u9664\u4e86\u7cfb\u7d71\u9810\u8a2d\uff0c\u53ea\u5217\u51fa\u4e2d\u6587\u5b57\u5bec\u525b\u597d\u7b49\u65bc\u5169\u500b\u82f1\u6587\u5b57\u7684\u5b57\u578b\u3002',
      fontNone: '\u9019\u53f0\u88dd\u7f6e\u4e0a\u6c92\u6709\u4e2d\u6587\u5b57\u5bec\u525b\u597d\u7b49\u65bc\u5169\u500b\u82f1\u6587\u5b57\u7684\u5b57\u578b\uff0c\u7d42\u7aef\u6a5f\u4f7f\u7528\u7cfb\u7d71\u5b57\u578b\u3002',
      special: '\u7279\u6b8a\u9375', specialLabel: '\u6309\u9215\u529f\u80fd',
      stickyCtrl: 'Ctrl\uff08\u9396\u5b9a\uff1a\u5957\u7528\u5230\u4e0b\u4e00\u500b\u6309\u9375\uff09', stickyAlt: 'Alt\uff08\u9396\u5b9a\uff1a\u5957\u7528\u5230\u4e0b\u4e00\u500b\u6309\u9375\uff09',
      keyboardToggle: '\u986f\u793a\u6216\u96b1\u85cf\u9375\u76e4',
      copy: '\u8907\u88fd', copyTitle: '\u8907\u88fd\u6587\u5b57', copyAll: '\u5168\u90e8\u8907\u88fd', close: '\u95dc\u9589',
      copyHint: '\u5148\u9078\u53d6\u6587\u5b57\uff08\u89f8\u63a7\u87a2\u5e55\u8acb\u9577\u6309\u6587\u5b57\uff09\uff0c\u518d\u6309\u300c\u8907\u88fd\u300d\u3002',
      copyNone: '\u6c92\u6709\u9078\u53d6\u6587\u5b57\u3002', copied: '\u5df2\u8907\u88fd\uff08{n} \u500b\u5b57\u5143\uff09\u3002',
      copyFailed: '\u700f\u89bd\u5668\u4e0d\u5141\u8a31\u8907\u88fd\u3002\u8acb\u9078\u53d6\u6587\u5b57\u5f8c\uff0c\u6539\u7528\u700f\u89bd\u5668\u9078\u55ae\u88e1\u7684\u300c\u8907\u88fd\u300d\u3002',
      rowLabel: '\u6392', rowN: '\u7b2c {n} \u6392', addRow: '\uff0b \u65b0\u589e\u4e00\u6392', removeRow: '\u79fb\u9664\u9019\u6392',
    },
  };
  let langChoice; // a language code or kameowLang.AUTO
  let lang; // the language shown
  const t = (key) => STRINGS[lang][key] || STRINGS.en[key];
  // applyLanguage sets the language and the texts in the markup. The key rows
  // need a renderRows() after it; all other texts are looked up when shown.
  function applyLanguage(choice) {
    langChoice = choice;
    lang = kameowLang.resolve(choice, navigator.language);
    document.documentElement.lang = lang;
    document.querySelectorAll('[data-i18n]').forEach((el) => { el.textContent = t(el.dataset.i18n); });
  }
  applyLanguage(kameowLang.saved(storage));

  const autoLabel = (m) => makeLabel(m, schema.maxLabel, t('textFallback'));

  // ---------- terminal ----------
  const term = new Terminal({
    fontSize: kameowFonts.savedSize(storage), cursorBlink: true, scrollback: 5000, allowProposedApi: true,
    // macOS: when a program has the mouse, hold Option while dragging to select text, then Cmd+C.
    macOptionClickForcesSelection: true,
    fontFamily: kameowFonts.FALLBACK, // replaced once the fonts are measured (see below)
    theme: { background: '#101418', foreground: '#e6e9ee' },
    // A program can put any address behind a link (OSC 8). The real host comes
    // first, as "https://github.com...@evil.test" is easy to misread. xterm.js
    // passes on only http and https addresses.
    linkHandler: {
      activate(_, uri) {
        const url = new URL(uri);
        if (confirm(`${t('openLink').replace('{host}', () => url.host)}\n\n${url.href}`)) window.open(url.href, '_blank', 'noopener');
      },
    },
  });
  skipHugeCounts(term.parser, term);
  const fit = new FitAddon.FitAddon();
  term.loadAddon(fit);
  // xterm.js counts an emoji as one cell, tmux and other programs as two.
  term.loadAddon(new Unicode11Addon.Unicode11Addon());
  term.unicode.activeVersion = '11';
  term.open($('term'));

  // ---------- font: wide characters exactly two cells wide (fonts.js) ----------
  const measureCtx = document.createElement('canvas').getContext('2d');
  const fontEnv = {
    measure(family, text) {
      measureCtx.font = `${kameowFonts.DEFAULT_SIZE}px ${family}`;
      return measureCtx.measureText(text).width;
    },
    // Regular and bold: xterm.js measures its cells once, so a face that came
    // later would be drawn at the wrong width. One that never comes must not
    // hold up the font list.
    async load(family, text) {
      const faces = Promise.all(['', 'bold '].map((w) => document.fonts.load(`${w}${kameowFonts.DEFAULT_SIZE}px ${family}`, text)));
      try {
        const got = await Promise.race([faces, new Promise((_, fail) => setTimeout(fail, 10000))]);
        return got.every((l) => l.length > 0);
      } catch {
        return false;
      }
    },
  };
  let fonts = []; // [{ name, family, fits }] to choose from on this device
  let font = null; // the one in use; null means kameowFonts.FALLBACK
  function applyFont(f) {
    font = f;
    term.options.fontFamily = f ? f.family : kameowFonts.FALLBACK;
    layout();
  }
  const fontsReady = kameowFonts.findFonts(fontEnv)
    .catch(() => [])
    .then(async (found) => {
      fonts = found;
      applyFont(await kameowFonts.choose(fontEnv, found, kameowFonts.saved(storage)));
    });

  let ws = null;
  let retry = null;
  let delay = 2000; // reconnect delay; doubles up to 30 s while connecting fails
  let authWarned = false;
  let lostCode = null; // close code of the last connection that dropped
  const dot = document.createElement('span');
  dot.id = 'dot';

  const wsSend = (obj) => ws && ws.readyState === 1 && ws.send(JSON.stringify(obj));
  // Large pastes go out in pieces that stay under the server's message limit.
  const sendInput = (d) => { for (const part of chunks(d, 16384)) wsSend({ t: 'i', d: part }); };
  // xterm.js emits X10 mouse reports as binary strings (one character per byte).
  const sendBinary = (d) => wsSend({ t: 'b', d });
  const sendResize = () => wsSend({ t: 'r', cols: term.cols, rows: term.rows });

  // FRESH undoes what a program can change: modes, colors (which RIS leaves
  // alone in xterm.js), cursor and line feed mode.
  const FRESH = '\x1bc\x1b[?25h\x1b[20l\x1b[0 q\x1b]104\x07\x1b]110\x07\x1b]111\x07\x1b]112\x07';
  let fresh = false; // whether that is done for this connection

  function connect() {
    clearTimeout(retry);
    if (ws && ws.readyState <= 1) return;
    // Handlers ignore events from an older socket that is still closing.
    const sock = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws');
    let opened = false;
    ws = sock;
    sock.binaryType = 'arraybuffer';
    sock.onopen = () => {
      if (ws !== sock) return;
      opened = true;
      delay = 2000;
      authWarned = false;
      // Every connection is a fresh shell: drop what the previous program left
      // behind (alternate screen, mouse tracking, colors, ...). Not with
      // term.reset(): output of the old shell can still be waiting to be drawn.
      fresh = false;
      term.write(FRESH, () => { if (ws === sock) fresh = true; });
      // Say why the previous shell went away; the reset would erase it earlier.
      if (lostCode !== null) report(t('lost').replace('{code}', lostCode));
      lostCode = null;
      dot.classList.add('ok');
      sendResize();
      if (!store.loaded && !dlg.open) loadMacros();
    };
    sock.onmessage = (e) => {
      if (ws === sock) term.write(typeof e.data === 'string' ? e.data : new Uint8Array(e.data));
    };
    sock.onclose = (e) => {
      if (ws !== sock) return;
      dot.classList.remove('ok');
      if (opened) lostCode = e.code;
      if (!opened) checkSession();
      retry = setTimeout(connect, delay);
      delay = Math.min(delay * 2, 30000);
    };
  }

  // checkSession runs when a connection could not be opened: a lost sign-in
  // (expired login cookie or Access session) needs the user, not retries.
  async function checkSession() {
    try {
      const r = await fetch('/api/session', { redirect: 'manual', cache: 'no-store' });
      if (r.status === 401) { location.href = '/login'; return; }
      if ((r.type === 'opaqueredirect' || r.status === 403) && !authWarned) {
        authWarned = true;
        report(t('signedOut'));
      }
    } catch { /* offline: keep retrying */ }
  }
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) return;
    connect();
    if (!dlg.open) loadMacros(); // pick up edits made on another device
  });

  // ---------- sticky modifiers ----------
  // Armed by modifier buttons; the rows may hold any number of them, or none.
  const mods = { ctrl: false, alt: false };
  let modBtns = { ctrl: [], alt: [] }; // the modifier buttons on screen, rebuilt by renderRows
  function setMod(name, on) {
    mods[name] = on;
    for (const b of modBtns[name]) b.classList.toggle('on', on);
  }
  function clearMods() { setMod('ctrl', false); setMod('alt', false); }

  // Typed input: an armed Ctrl/Alt applies to the next character, then releases.
  term.onData((d) => {
    if (!fresh) return; // xterm.js answers a question the old shell asked
    const r = typed(d, mods);
    sendInput(r.data);
    if (r.usedMods) clearMods();
  });
  term.onBinary(sendBinary);
  term.onResize(sendResize);

  // ---------- buttons (must not steal focus, or the soft keyboard closes) ----------
  // Safari on iOS shows :active only when the page listens for touches.
  document.addEventListener('touchstart', () => {}, { passive: true });

  // confirmTap shows that a tap landed: a short flash, and a short vibration
  // where the browser allows it (not Safari on iOS).
  function confirmTap(b) {
    b.classList.remove('pressed');
    void b.offsetWidth; // restart the flash on a quick second tap
    b.classList.add('pressed');
    clearTimeout(b.pressedTimer);
    b.pressedTimer = setTimeout(() => b.classList.remove('pressed'), 160);
    if (navigator.vibrate) navigator.vibrate(10);
  }
  function makeKey(label, onTap, cls = '') {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 'key ' + cls;
    b.textContent = label;
    b.addEventListener('mousedown', (e) => e.preventDefault());
    b.addEventListener('click', (e) => { confirmTap(b); onTap(e); });
    return b;
  }

  // ---------- key buttons ----------
  const store = kameowStore.createButtonStore((url, opts) => fetch(url, opts), [schema.fallbackRow]);
  let editing = false;

  function toggleKeyboard() {
    if (document.activeElement === term.textarea) term.blur(); else term.focus();
  }

  // runButton: an armed Ctrl/Alt is added to the first key of a key button;
  // either way it releases.
  function runButton(m) {
    if (m.type === 'modifier') { setMod(m.mod, !mods[m.mod]); return; }
    if (m.type === 'keyboard') { toggleKeyboard(); return; }
    sendInput(encodeButton(m, mods, term.modes.applicationCursorKeysMode));
    clearMods();
  }

  // setEditing turns edit mode on or off. There is nothing to edit until the
  // stored rows are loaded, so turning it on tries that again first.
  async function setEditing(on) {
    if (on && !store.loaded) await loadMacros();
    editing = on && store.loaded;
    document.body.classList.toggle('editing', editing);
    renderRows();
    const last = $('rows').lastElementChild; // the tools are at its end
    last.scrollLeft = last.scrollWidth;
  }

  // renderRows draws the stored rows (or the fallback row while there are
  // none). The connection dot starts the first row. The tools (copy, add,
  // edit, settings) end the last row and are not stored, so no edit can take
  // away the way to edit.
  function renderRows() {
    const box = $('rows');
    const scrolled = [...box.children].map((el) => el.scrollLeft);
    box.textContent = '';
    modBtns = { ctrl: [], alt: [] };
    const rows = store.shown;
    releaseHidden(mods, rows);
    // Row changes apply to the rows as drawn; a reload in between makes them stale.
    const rowEdit = (fn) => () => commit((rs) => (rs.length === rows.length ? fn(rs) : null));
    rows.forEach((row, r) => {
      const el = document.createElement('div');
      el.className = 'row';
      if (r === 0) el.append(dot);
      row.forEach((m, i) => {
        const b = makeKey(m.label || autoLabel(m), () => (editing ? openEditor({ row: r, index: i }, r) : runButton(m)), 'macro');
        if (m.type === 'modifier' && modBtns[m.mod]) {
          modBtns[m.mod].push(b);
          b.classList.toggle('on', mods[m.mod]);
        }
        el.append(b);
      });
      const last = r === rows.length - 1;
      if (last && !editing) el.append(makeKey(t('copy'), openCopy, 'tool'));
      if (editing || last) el.append(makeKey('\uff0b', () => openEditor(null, r), 'tool'));
      if (editing && rows.length > 1) el.append(makeKey(t('removeRow'), rowEdit((rs) => kameowStore.removeRow(rs, r)), 'tool'));
      if (last) {
        if (editing && rows.length < schema.maxRows) el.append(makeKey(t('addRow'), rowEdit((rs) => kameowStore.addRow(rs, schema.maxRows)), 'tool'));
        el.append(makeKey(editing ? t('done') : '\u270e', () => setEditing(!editing), 'tool' + (editing ? ' on' : '')));
        const gear = makeKey('\u2699\ufe0e', openSettings, 'tool');
        gear.setAttribute('aria-label', t('settings'));
        el.append(gear);
      }
      box.append(el);
      el.scrollLeft = scrolled[r] || 0;
    });
    layout(); // the number of rows sets the terminal's height
  }

  // report shows a message in the editor, or in the terminal.
  function report(msg, inEditor = dlg.open) {
    msg = msg.replace(/[\x00-\x1f\x7f]/g, ' ').trim();
    if (inEditor) $('edError').textContent = msg;
    else term.write(`\r\n\x1b[31m[${msg}]\x1b[0m\r\n`);
  }

  async function loadMacros() {
    const wasLoaded = store.loaded;
    const r = await store.load();
    // A failed reload keeps the rows we have; only a first failure is worth a message.
    if (!r.ok && !wasLoaded) report(`${t('loadFailed')}: ${r.error}`);
    renderRows();
  }

  // commit saves a change to the rows and shows the outcome.
  async function commit(update) { showOutcome(await store.commit(update), null); }

  // showOutcome draws the rows after a commit and reports a failure. of is the
  // edit it belongs to, if any. A slow save can end when the editor is closed or
  // shows another edit: that one is left alone. Returns true when of was saved
  // and is still in the editor.
  function showOutcome(r, of) {
    // busy is a double tap: the first one is still saving.
    if (r.status === 'busy' || r.status === 'unchanged') return false;
    renderRows();
    const inEditor = dlg.open && of === edit;
    if (inEditor) $('edError').textContent = '';
    if (r.status === 'saved') return inEditor;
    if (r.status === 'conflict' || r.status === 'stale') {
      if (inEditor) dlg.close();
      report(t(r.status), false);
    } else {
      report(`${t('saveFailed')}: ${r.error}`, inEditor);
    }
    return false;
  }

  // ---------- editor ----------
  const dlg = $('editor');
  let edit = null; // what the editor is editing (store.edit); a new one each time it opens
  let edType = 'keys'; // 'keys', 'text' or 'special' (a modifier or keyboard button)
  let edSteps = [];

  const specialNames = { ctrl: 'stickyCtrl', alt: 'stickyAlt' };

  function setType(type) {
    edType = type;
    for (const [pane, tab, name] of [['paneKeys', 'tabKeys', 'keys'], ['paneText', 'tabText', 'text'], ['paneSpecial', 'tabSpecial', 'special']]) {
      $(pane).hidden = type !== name;
      $(tab).classList.toggle('primary', type === name);
    }
    updatePreview();
  }

  function draft() {
    if (edType === 'text') return { type: 'text', text: $('edText').value, enter: $('edEnter').checked };
    if (edType === 'special') {
      const v = $('edSpecial').value;
      return v === 'keyboard' ? { type: 'keyboard' } : { type: 'modifier', mod: v };
    }
    return { type: 'keys', steps: edSteps.filter((s) => s.key) };
  }
  const isEmpty = (d) => (d.type === 'text' ? !d.text : d.type === 'keys' ? !d.steps.length : false);

  function updatePreview() {
    const d = draft();
    $('preview').textContent = isEmpty(d) ? '' : t('preview') + autoLabel(d);
  }

  function renderSteps() {
    const box = $('steps');
    box.textContent = '';
    edSteps.forEach((s, i) => {
      const row = document.createElement('div');
      row.className = 'step';
      for (const mod of ['ctrl', 'alt', 'shift']) {
        const lab = document.createElement('label');
        lab.className = 'mod';
        const cb = document.createElement('input');
        cb.type = 'checkbox';
        cb.checked = !!s[mod];
        cb.addEventListener('change', () => { s[mod] = cb.checked; updatePreview(); });
        lab.append(cb, mod[0].toUpperCase() + mod.slice(1));
        row.append(lab);
      }
      const sel = document.createElement('select');
      sel.add(new Option(t('char'), ''));
      schema.keyNames.forEach((n) => sel.add(new Option(n, n)));
      const isNamed = schema.keyNames.includes(s.key);
      sel.value = isNamed ? s.key : '';
      const ch = document.createElement('input');
      ch.type = 'text';
      ch.maxLength = 2; // one code point, which may be two UTF-16 units
      ch.autocapitalize = 'off';
      ch.setAttribute('autocorrect', 'off');
      ch.placeholder = 'b';
      ch.value = isNamed ? '' : s.key;
      ch.hidden = isNamed;
      sel.addEventListener('change', () => {
        ch.hidden = sel.value !== '';
        s.key = sel.value || ch.value;
        updatePreview();
      });
      ch.addEventListener('input', () => {
        ch.value = keyFromInput(ch.value);
        s.key = ch.value;
        updatePreview();
      });
      row.append(sel, ch);
      if (edSteps.length > 1) {
        const rm = document.createElement('button');
        rm.type = 'button';
        rm.className = 'btn small';
        rm.textContent = '\u2715';
        rm.addEventListener('click', () => { edSteps.splice(i, 1); renderSteps(); updatePreview(); });
        row.append(rm);
      }
      box.append(row);
    });
    $('addStep').hidden = edSteps.length >= schema.maxSteps;
  }

  // openEditor edits the button at pos, or adds one to row when pos is null.
  function openEditor(pos, row) {
    edit = store.edit(pos, row);
    const m = edit.button;
    $('edTitle').textContent = m ? t('editKey') : t('addKey');
    edSteps = m && m.type === 'keys' ? m.steps.map((s) => ({ ...s })) : [{ ctrl: true, key: '' }];
    $('edText').value = m && m.type === 'text' ? m.text : '';
    $('edEnter').checked = m && m.type === 'text' ? !!m.enter : true;
    const specialSel = $('edSpecial');
    specialSel.textContent = '';
    schema.modifiers.forEach((mod) => specialSel.add(new Option(t(specialNames[mod]) || mod, mod)));
    specialSel.add(new Option(t('keyboardToggle'), 'keyboard'));
    specialSel.value = m && m.type === 'modifier' ? m.mod : m && m.type === 'keyboard' ? 'keyboard' : schema.modifiers[0];
    $('edLabel').value = m && m.label !== autoLabel(m) ? m.label : '';
    const rowSel = $('edRow');
    rowSel.textContent = '';
    store.rows.forEach((_, i) => rowSel.add(new Option(t('rowN').replace('{n}', i + 1), String(i))));
    rowSel.value = String(row);
    $('edRowWrap').hidden = store.rows.length < 2;
    for (const id of ['moveL', 'moveR', 'del']) $(id).hidden = !m;
    $('edError').textContent = '';
    renderSteps();
    setType(!m ? 'keys' : m.type === 'keys' || m.type === 'text' ? m.type : 'special');
    dlg.showModal();
  }

  $('tabKeys').addEventListener('click', () => setType('keys'));
  $('tabText').addEventListener('click', () => setType('text'));
  $('tabSpecial').addEventListener('click', () => setType('special'));
  $('edSpecial').addEventListener('change', updatePreview);
  $('edText').addEventListener('input', updatePreview);
  $('addStep').addEventListener('click', () => {
    if (edSteps.length < schema.maxSteps) edSteps.push({ key: '' });
    renderSteps();
  });
  $('cancel').addEventListener('click', () => dlg.close());

  // submit runs change on the edit in the editor; with close, the editor
  // closes once that is saved.
  async function submit(change, close) {
    const e = edit;
    if (showOutcome(await change(e), e) && close) dlg.close();
  }

  $('save').addEventListener('click', () => {
    const d = draft();
    if (isEmpty(d)) return;
    d.label = $('edLabel').value.trim() || autoLabel(d);
    const row = $('edRow').value; // empty while the stored rows are not loaded
    submit((e) => e.save(d, row === '' ? undefined : Number(row)), true);
  });
  $('del').addEventListener('click', () => submit((e) => e.remove(), true));
  $('moveL').addEventListener('click', () => submit((e) => e.move(-1)));
  $('moveR').addEventListener('click', () => submit((e) => e.move(1)));

  // ---------- settings ----------
  const setDlg = $('settings');
  const langSel = $('langSel');
  const fontSel = $('fontSel');
  const sizeSel = $('sizeSel');
  const fontLabel = (f) => (f.name === kameowFonts.SYSTEM ? t(f.fits ? 'fontSystem' : 'fontSystemGaps') : f.name);
  function previewFont() {
    const f = fonts[fontSel.selectedIndex];
    $('fontPreview').style.fontFamily = f ? f.family : kameowFonts.FALLBACK;
    $('fontPreview').style.fontSize = `${sizeSel.value}px`;
  }
  async function openSettings() {
    await fontsReady;
    langSel.textContent = '';
    for (const l of [{ code: kameowLang.AUTO, name: t('langAuto') }, ...kameowLang.LANGUAGES]) {
      langSel.add(new Option(l.name, l.code, false, l.code === langChoice));
    }
    fontSel.textContent = '';
    fonts.forEach((f) => fontSel.add(new Option(fontLabel(f), f.name, false, f === font)));
    fontSel.disabled = !fonts.length;
    sizeSel.textContent = '';
    kameowFonts.SIZES.forEach((n) => sizeSel.add(new Option(n, n, false, n === term.options.fontSize)));
    $('fontHint').textContent = t(fonts.some((f) => f.fits) ? 'fontHint' : 'fontNone');
    $('fontPreview').textContent = kameowFonts.SAMPLE;
    previewFont();
    setDlg.showModal();
  }
  fontSel.addEventListener('change', previewFont);
  sizeSel.addEventListener('change', previewFont);
  $('setCancel').addEventListener('click', () => setDlg.close());
  $('setSave').addEventListener('click', async () => {
    setDlg.close();
    // Only what changed is saved: a font menu left alone may show this
    // device's default, which is not a choice.
    const f = fonts[fontSel.selectedIndex];
    const size = Number(sizeSel.value);
    if (langSel.value !== langChoice) {
      kameowLang.save(storage, langSel.value);
      applyLanguage(langSel.value);
      renderRows();
    }
    if (size !== term.options.fontSize) {
      kameowFonts.saveSize(storage, size);
      term.options.fontSize = size;
      layout();
    }
    if (f && f !== font && await kameowFonts.load(fontEnv, f)) {
      kameowFonts.save(storage, f.name);
      applyFont(f);
    }
  });

  // ---------- copy view (copy.js) ----------
  // The terminal's text as it is now, scrollback included, as page text: a
  // touch screen can select that, while in the terminal a swipe scrolls.
  const copyDlg = $('copy');
  const copyPre = $('copyText');

  function copyStatus(msg, failed) {
    $('copyStatus').textContent = msg;
    $('copyStatus').classList.toggle('error', !!failed);
  }
  const showCopied = (text) => copyStatus(t('copied').replace('{n}', [...text].length));

  // It looks like the terminal: same font, row height and columns.
  function openCopy() {
    const { text, at, cells } = kameowCopy.bufferText(term.buffer.active);
    const { fontFamily, fontSize } = term.options;
    const widthAt = (size) => (c) => {
      measureCtx.font = `${size}px ${fontFamily}`;
      return measureCtx.measureText(c).width;
    };
    copyStatus(t('copyHint'));
    copyDlg.showModal(); // first, as a closed dialog has no width

    const pad = parseFloat(getComputedStyle(copyPre).paddingLeft);
    const room = copyPre.clientWidth - 2 * pad - 1; // 1 for rounding
    const size = kameowCopy.fitSize(fontSize, term.cols * widthAt(fontSize)('0'), room);
    const rowHeight = term.element.querySelector('.xterm-screen').clientHeight / term.rows;
    copyPre.style.fontFamily = fontFamily;
    copyPre.style.fontSize = `${size}px`;
    copyPre.style.lineHeight = `${Math.floor(rowHeight * size / fontSize)}px`; // whole, so box borders join

    const all = document.createDocumentFragment();
    const add = (s) => kameowCopy.fitCells(s, cells, widthAt(size)).forEach((run) => {
      if (!run.spacing) { all.append(run.text); return; }
      const span = document.createElement('span');
      span.style.letterSpacing = `${run.spacing}px`;
      span.textContent = run.text;
      all.append(span);
    });
    const mark = document.createElement('span'); // where the view opens
    add(text.slice(0, at));
    all.append(mark);
    add(text.slice(at));
    copyPre.replaceChildren(all);
    copyPre.scrollTop = mark.offsetTop - copyPre.offsetTop;
  }

  function allText() {
    const r = document.createRange();
    r.selectNodeContents(copyPre);
    return r;
  }
  // selectedText returns the part of the selection inside the text, or null.
  function selectedText() {
    const sel = window.getSelection();
    if (!sel.rangeCount || !sel.getRangeAt(0).intersectsNode(copyPre)) return null;
    const r = sel.getRangeAt(0).cloneRange();
    const all = allText();
    if (r.compareBoundaryPoints(Range.START_TO_START, all) < 0) r.setStart(all.startContainer, all.startOffset);
    if (r.compareBoundaryPoints(Range.END_TO_END, all) > 0) r.setEnd(all.endContainer, all.endOffset);
    return r.toString() ? r : null;
  }

  async function copyRange(r) {
    const text = r ? r.toString() : '';
    if (!text) { copyStatus(t('copyNone'), true); return; }
    const clip = navigator.clipboard;
    const ok = await kameowCopy.copyText(text, {
      write: clip && clip.writeText ? (s) => clip.writeText(s) : null,
      legacy() {
        const sel = window.getSelection();
        sel.removeAllRanges();
        sel.addRange(r);
        return document.execCommand('copy'); // fires the copy event below
      },
    });
    if (ok) showCopied(text); else copyStatus(t('copyFailed'), true);
  }

  // The browser's own Copy command, and execCommand above: plain text only,
  // without the colors of the page.
  copyDlg.addEventListener('copy', (e) => {
    const r = selectedText();
    if (!r || !e.clipboardData) return;
    e.clipboardData.setData('text/plain', r.toString());
    e.preventDefault();
    showCopied(r.toString());
  });

  // A tap on a button can clear the selection before the click arrives (iOS),
  // so it is read when the finger goes down.
  let pressed = null;
  $('copySel').addEventListener('pointerdown', () => { pressed = selectedText(); });
  $('copySel').addEventListener('click', () => { copyRange(pressed || selectedText()); pressed = null; });
  $('copyAll').addEventListener('click', () => copyRange(allText()));
  for (const id of ['copySel', 'copyAll']) $(id).addEventListener('mousedown', (e) => e.preventDefault());
  $('copyClose').addEventListener('click', () => copyDlg.close());
  copyDlg.addEventListener('close', () => { copyPre.textContent = ''; });

  // ---------- swipe to scroll ----------
  // Without mouse tracking, xterm.js scrolls its own scrollback on touch.
  // When a program has asked for the mouse (vim, less, ...), swipes are sent
  // to it as wheel events instead.
  // xterm.js does not expose the mouse report encoding, so the DECSET/DECRST
  // sequences are fed to a shadow copy; the handlers return false so xterm.js
  // still processes them.
  const mouse = createMouseEncoding();
  term.parser.registerCsiHandler({ prefix: '?', final: 'h' }, (p) => { mouse.setModes(p, true); return false; });
  term.parser.registerCsiHandler({ prefix: '?', final: 'l' }, (p) => { mouse.setModes(p, false); return false; });
  term.parser.registerEscHandler({ final: 'c' }, () => { mouse.reset(); return false; }); // RIS

  const termEl = $('term');
  let lastY = null;
  let acc = 0;
  termEl.addEventListener('touchstart', (e) => {
    lastY = e.touches.length === 1 ? e.touches[0].clientY : null;
    acc = 0;
  }, { passive: true });
  termEl.addEventListener('touchmove', (e) => {
    if (lastY === null || e.touches.length !== 1 || term.modes.mouseTrackingMode === 'none') return;
    e.preventDefault();
    const touch = e.touches[0];
    const y = touch.clientY;
    acc += y - lastY;
    lastY = y;
    const lineH = termEl.clientHeight / term.rows;
    const screen = termEl.querySelector('.xterm-screen') || termEl;
    const at = cellAt(touch.clientX, touch.clientY, screen.getBoundingClientRect(), term.cols, term.rows);
    while (Math.abs(acc) >= lineH) {
      const up = acc > 0;
      wsSend(mouse.wheel(up, at));
      acc -= up ? lineH : -lineH;
    }
  }, { passive: false });

  // ---------- layout: follow the soft keyboard ----------
  const app = $('app');
  function layout() {
    const vv = window.visualViewport;
    app.style.height = (vv ? vv.height : window.innerHeight) + 'px';
    app.style.transform = vv ? `translateY(${vv.offsetTop}px)` : '';
    try { fit.fit(); } catch { /* not ready yet */ }
  }
  if (window.visualViewport) {
    visualViewport.addEventListener('resize', layout);
    visualViewport.addEventListener('scroll', layout);
  }
  window.addEventListener('resize', layout);

  // Limits come from the server's schema, never from copies in the markup.
  $('edLabel').maxLength = schema.maxLabel;
  $('edText').maxLength = schema.maxText;

  renderRows(); // the fallback row, until the stored rows arrive
  loadMacros().then(layout);
  connect();
})();
