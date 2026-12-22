// Tests for web/store.js against a fake /api/macros.
const { createButtonStore, holds, putButton, removeButton, swapButtons, addRow, removeRow } = kameowStore;
const btn = (label) => ({ label: label, type: 'text', text: label });
// one stores buttons in a single row, as the server does.
const one = (...buttons) => ({ rows: [buttons] });
const add = (b) => (rows) => { rows[0].push(b); return rows; };
const labels = (row) => row.map((b) => b.label);

test('load, then save with the version tag', async () => {
  const srv = fakeServer(one(btn('a')));
  const store = createButtonStore(srv.fetch);
  assert.deepEqual(await store.load(), { ok: true });
  assert.ok(store.loaded);
  const r = await store.commit(add(btn('b')));
  assert.equal(r.status, 'saved');
  assert.equal(srv.puts[0].headers['If-Match'], '"v1"');
  assert.deepEqual(labels(store.rows[0]), ['a', 'b']);
  assert.deepEqual(labels(srv.data.rows[0]), ['a', 'b']);
  assert.equal((await store.commit(add(btn('c')))).status, 'saved', 'uses the new tag');
  assert.equal(srv.puts[1].headers['If-Match'], '"v2"');
});

// Regression: a save after a failed load must not overwrite the stored buttons.
test('a save after a failed load applies the change to the stored list', async () => {
  const srv = fakeServer(one(btn('a'), btn('b')));
  const store = createButtonStore(srv.fetch);
  srv.down = true;
  assert.equal((await store.load()).ok, false);
  assert.deepEqual(store.rows, []);
  srv.down = false; // the server comes back while the editor is open
  const r = await store.commit(add(btn('new')));
  assert.equal(r.status, 'saved');
  assert.deepEqual(labels(srv.data.rows[0]), ['a', 'b', 'new'], 'stored buttons survive');
});

test('nothing is written while the list cannot be loaded', async () => {
  const srv = fakeServer(one(btn('a')));
  const store = createButtonStore(srv.fetch);
  srv.down = true;
  const r = await store.commit(add(btn('new')));
  assert.equal(r.status, 'error');
  assert.equal(srv.puts.length, 0);
});

test('a stale save is refused and the list reloaded', async () => {
  const srv = fakeServer(one(btn('a')));
  const phone = createButtonStore(srv.fetch);
  const laptop = createButtonStore(srv.fetch);
  await phone.load();
  await laptop.load();
  assert.equal((await laptop.commit(add(btn('from laptop')))).status, 'saved');
  const r = await phone.commit(add(btn('from phone')));
  assert.equal(r.status, 'conflict');
  assert.deepEqual(labels(srv.data.rows[0]), ['a', 'from laptop'], 'laptop edit kept');
  assert.deepEqual(labels(phone.rows[0]), ['a', 'from laptop'], 'phone reloaded');
  assert.equal((await phone.commit(add(btn('from phone')))).status, 'saved', 'retry works');
});

test('the version survives a proxy that drops ETag', async () => {
  const srv = fakeServer(one(btn('a')));
  srv.dropETag = true;
  const store = createButtonStore(srv.fetch);
  await store.load();
  await store.commit(add(btn('b')));
  assert.equal(srv.puts[0].headers['If-Match'], '"v1"');
});

test('a rejected save keeps the stored list and reports why', async () => {
  const srv = fakeServer(one(btn('a')));
  const store = createButtonStore(srv.fetch);
  await store.load();
  srv.rejectWith = 'row 1, button 2: label too long';
  const r = await store.commit(add(btn('b')));
  assert.equal(r.status, 'error');
  assert.ok(r.error.indexOf('label too long') >= 0, r.error);
  assert.deepEqual(labels(store.rows[0]), ['a']);
});

test('a failed reload keeps the list already loaded', async () => {
  const srv = fakeServer(one(btn('a')));
  const store = createButtonStore(srv.fetch);
  await store.load();
  srv.down = true;
  assert.equal((await store.load()).ok, false);
  assert.ok(store.loaded);
  assert.deepEqual(labels(store.rows[0]), ['a']);
});

test('a second commit while one is in progress reports busy, not a conflict', async () => {
  const srv = fakeServer(one(btn('a')));
  const store = createButtonStore(srv.fetch);
  await store.load();
  const first = store.commit(add(btn('b')));
  const second = store.commit(add(btn('c')));
  assert.equal((await second).status, 'busy');
  assert.equal((await first).status, 'saved');
  assert.deepEqual(labels(srv.data.rows[0]), ['a', 'b']);
  assert.equal((await store.commit(add(btn('c')))).status, 'saved', 'free again afterwards');
});

test('an update that no longer matches the list is not saved', async () => {
  const srv = fakeServer(one(btn('a'), btn('b')));
  const store = createButtonStore(srv.fetch);
  await store.load();
  const r = await store.commit(() => null);
  assert.equal(r.status, 'stale');
  assert.equal(srv.puts.length, 0);
});

test('the stored rows are sent and adopted as { rows }', async () => {
  const srv = fakeServer({ rows: [[btn('a')], [btn('b')]] });
  const store = createButtonStore(srv.fetch);
  await store.load();
  assert.deepEqual(store.rows.map(labels), [['a'], ['b']]);
  const r = await store.commit((rows) => { rows[1].push(btn('c')); return rows; });
  assert.equal(r.status, 'saved');
  assert.deepEqual(JSON.parse(srv.puts[0].body), { rows: [[btn('a')], [btn('b'), btn('c')]] });
  assert.deepEqual(store.rows.map(labels), [['a'], ['b', 'c']]);
});

test('an update cannot change the loaded rows before the save succeeds', async () => {
  const srv = fakeServer({ rows: [[btn('a')], [btn('b')]] });
  const store = createButtonStore(srv.fetch);
  await store.load();
  srv.rejectWith = 'no';
  await store.commit((rows) => { rows[1].push(btn('x')); rows.pop(); return rows; });
  assert.deepEqual(store.rows.map(labels), [['a'], ['b']], 'every row was copied');
});

test('a response that is not rows of buttons does not load', async () => {
  for (const data of [[btn('a')], {}, { rows: [btn('a')] }, { rows: [] }, null]) {
    const store = createButtonStore(fakeServer(data).fetch);
    const r = await store.load();
    assert.equal(r.ok, false, JSON.stringify(data));
    assert.equal(store.loaded, false);
  }
});

// Regression: without the stored list the page had no Esc, Tab, Ctrl, Alt or arrows.
test('until a load succeeds the server\'s fallback row is shown, but never saved', async () => {
  const fallback = [kameowSchema.fallbackRow];
  assert.deepEqual(labels(fallback[0]), ['Esc', 'Tab', 'Ctrl', 'Alt', '←', '↓', '↑', '→', '⌨']);
  const srv = fakeServer(one(btn('a')));
  const store = createButtonStore(srv.fetch, fallback);
  assert.deepEqual(store.shown, fallback, 'before the first load');
  srv.down = true;
  await store.load();
  assert.deepEqual(store.shown, fallback, 'after a failed load');
  assert.deepEqual(store.rows, []);
  srv.down = false;
  assert.equal((await store.commit(add(btn('new')))).status, 'saved');
  assert.deepEqual(labels(srv.data.rows[0]), ['a', 'new'], 'the fallback row is not stored');
  assert.deepEqual(store.shown, store.rows);
  srv.down = true;
  await store.load();
  assert.deepEqual(labels(store.shown[0]), ['a', 'new'], 'a failed reload keeps the stored rows');
});

// Row edits. rowsOf builds rows of labelled buttons: rowsOf(['a', 'b'], ['c']).
const rowsOf = (...rows) => rows.map((r) => r.map(btn));
const shape = (rows) => rows && rows.map(labels);

test('putButton replaces in place, moves to the end of another row, or appends', () => {
  assert.deepEqual(shape(putButton(rowsOf(['a', 'b'], ['c']), { row: 0, index: 0 }, 0, btn('A'))), [['A', 'b'], ['c']]);
  assert.deepEqual(shape(putButton(rowsOf(['a', 'b'], ['c']), { row: 0, index: 0 }, 1, btn('A'))), [['b'], ['c', 'A']]);
  assert.deepEqual(shape(putButton(rowsOf(['a'], []), null, 1, btn('n'))), [['a'], ['n']]);
  assert.equal(putButton(rowsOf(['a']), null, 1, btn('n')), null, 'no such row');
});

test('removeButton and swapButtons stay within the row', () => {
  assert.deepEqual(shape(removeButton(rowsOf(['a', 'b'], ['c']), { row: 0, index: 1 })), [['a'], ['c']]);
  assert.deepEqual(shape(swapButtons(rowsOf(['a', 'b', 'c']), { row: 0, index: 1 }, -1)), [['b', 'a', 'c']]);
  assert.deepEqual(shape(swapButtons(rowsOf(['a', 'b', 'c']), { row: 0, index: 1 }, 1)), [['a', 'c', 'b']]);
  assert.equal(swapButtons(rowsOf(['a', 'b'], ['c']), { row: 0, index: 1 }, 1), null, 'not into the next row');
  assert.equal(swapButtons(rowsOf(['a']), { row: 0, index: 0 }, -1), null);
});

test('rows can be added up to the limit', () => {
  const max = kameowSchema.maxRows;
  let rows = rowsOf(['a']);
  for (let n = 1; n < max; n++) rows = addRow(rows, max);
  assert.equal(rows.length, max);
  assert.deepEqual(rows[max - 1], []);
  assert.equal(addRow(rows, max), null);
});

test('removing a row keeps its buttons, and the last row stays', () => {
  assert.deepEqual(shape(removeRow(rowsOf(['a'], ['b', 'c'], ['d']), 1)), [['a', 'b', 'c'], ['d']], 'into the row above');
  assert.deepEqual(shape(removeRow(rowsOf(['a'], ['b']), 0)), [['a', 'b']], 'the first row goes to the start of the next');
  assert.deepEqual(shape(removeRow(rowsOf([], ['b']), 0)), [['b']]);
  assert.equal(removeRow(rowsOf(['a']), 0), null, 'at least one row');
  assert.equal(removeRow(rowsOf(['a'], ['b']), 2), null);
});

test('holds notices a button that moved or changed', () => {
  const rows = rowsOf(['a', 'b'], ['c']);
  const b = JSON.stringify(btn('b'));
  assert.ok(holds(rows, { row: 0, index: 1 }, b));
  assert.ok(!holds(rows, { row: 0, index: 0 }, b));
  assert.ok(!holds(rows, { row: 3, index: 0 }, b));
  assert.ok(!holds(rows, { row: 0, index: 5 }, b));
  assert.ok(!holds(rows, null, b));
});
