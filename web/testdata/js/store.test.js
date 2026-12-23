// Tests for web/store.js against a fake /api/macros.
const { createButtonStore, addRow, removeRow } = kameowStore;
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

// slowServer leaves every request waiting until the test answers it:
// requests[n].answer(body, tag).
function slowServer() {
  const requests = [];
  const fetch = () => new Promise((resolve) => requests.push({
    answer: (body, tag) => resolve({
      ok: true, status: 200, headers: { get: () => tag }, json: () => Promise.resolve(body),
    }),
  }));
  return { fetch, requests };
}

// Regression: the page went back to the buttons from before the save.
test('a reload that arrives after a save does not undo it', async () => {
  const { fetch, requests } = slowServer();
  const store = createButtonStore(fetch);
  const first = store.load();
  requests[0].answer(one(btn('a')), 'v1');
  await first;
  const reload = store.load();
  const save = store.commit(add(btn('b')));
  requests[2].answer({ ok: true }, 'v2');
  assert.equal((await save).status, 'saved');
  requests[1].answer(one(btn('a')), 'v1'); // read before the save, arrives after it
  assert.deepEqual(await reload, { ok: true });
  assert.deepEqual(labels(store.rows[0]), ['a', 'b']);
});

test('of two loads the later one counts, whichever arrives first', async () => {
  const { fetch, requests } = slowServer();
  const store = createButtonStore(fetch);
  const loads = [store.load(), store.load()];
  requests[1].answer(one(btn('new')), 'v2');
  await loads[1];
  requests[0].answer(one(btn('old')), 'v1');
  await loads[0];
  assert.deepEqual(labels(store.rows[0]), ['new']);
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

// An edit of one button, as the editor does it.
async function loaded(...rows) {
  const srv = fakeServer({ rows: rowsOf(...rows) });
  const store = createButtonStore(srv.fetch);
  await store.load();
  return { srv, store, stored: () => shape(srv.data.rows) };
}

test('an edit replaces its button in place, or moves it to the end of another row', async () => {
  let s = await loaded(['a', 'b'], ['c']);
  const edit = s.store.edit({ row: 0, index: 0 }, 0);
  assert.equal(edit.button.label, 'a');
  assert.equal((await edit.save(btn('A'))).status, 'saved');
  assert.deepEqual(s.stored(), [['A', 'b'], ['c']]);
  s = await loaded(['a', 'b'], ['c']);
  await s.store.edit({ row: 0, index: 0 }, 0).save(btn('A'), 1);
  assert.deepEqual(s.stored(), [['b'], ['c', 'A']]);
});

test('an edit of a new button appends it', async () => {
  const s = await loaded(['a'], []);
  const edit = s.store.edit(null, 1);
  assert.equal(edit.button, null);
  assert.equal((await edit.save(btn('n'), 5)).status, 'stale', 'no such row');
  assert.equal((await edit.save(btn('n'))).status, 'saved');
  assert.deepEqual(s.stored(), [['a'], ['n']]);
});

test('an edit removes its button', async () => {
  const s = await loaded(['a', 'b'], ['c']);
  assert.equal((await s.store.edit({ row: 0, index: 1 }, 0).remove()).status, 'saved');
  assert.deepEqual(s.stored(), [['a'], ['c']]);
  assert.equal((await s.store.edit(null, 0).remove()).status, 'stale', 'a new button is not stored yet');
});

test('an edit follows its button when it moves, and stays within the row', async () => {
  const s = await loaded(['a', 'b', 'c'], ['d']);
  const edit = s.store.edit({ row: 0, index: 0 }, 0);
  assert.equal((await edit.move(-1)).status, 'unchanged', 'nothing to the left');
  await edit.move(1);
  await edit.move(1);
  assert.deepEqual(s.stored(), [['b', 'c', 'a'], ['d']]);
  assert.equal((await edit.move(1)).status, 'unchanged', 'not into the next row');
  assert.equal(s.srv.puts.length, 2, 'nothing sent for those');
  await edit.save(btn('A'));
  assert.deepEqual(s.stored(), [['b', 'c', 'A'], ['d']]);
});

// Regression: a move that was saved late pointed the open editor at the moved
// button, so the next save overwrote that one instead.
test('an edit that finishes late does not affect the next one', async () => {
  const s = await loaded(['a', 'b', 'c']);
  const first = s.store.edit({ row: 0, index: 0 }, 0).move(1);
  const second = s.store.edit({ row: 0, index: 2 }, 0); // opened while the move is being saved
  assert.equal((await first).status, 'saved');
  assert.equal((await second.save(btn('C'))).status, 'saved');
  assert.deepEqual(s.stored(), [['b', 'a', 'C']]);
});

// Regression: the page kept its own spelling of a saved button, so the next
// reload made an open edit of it look changed on another device.
test('a reload that brings nothing new does not make an edit stale', async () => {
  const s = await loaded(['a', 'b']);
  await s.store.edit({ row: 0, index: 0 }, 0).save({ type: 'text', text: 'A', enter: false, label: 'A' });
  const edit = s.store.edit({ row: 0, index: 0 }, 0);
  await s.store.load();
  assert.equal((await edit.save(btn('AA'))).status, 'saved');
  assert.deepEqual(s.stored(), [['AA', 'b']]);
});

test('a save counts even when its answer cannot be read', async () => {
  const s = await loaded(['a']);
  const put = s.srv.fetch;
  const store = createButtonStore(async (url, opts) => {
    const r = await put(url, opts);
    return opts ? { ...r, json: () => Promise.reject(new Error('cut off')) } : r;
  });
  await store.load();
  assert.equal((await store.commit(add(btn('b')))).status, 'saved');
  assert.deepEqual(shape(store.rows), [['a', 'b']]);
  assert.equal((await store.commit(add(btn('c')))).status, 'saved', 'with the new tag');
});

// A proxy can answer with its own page, for example to sign in again.
test('an answer that is not from the server does not count as a save', async () => {
  const s = await loaded(['a']);
  const get = s.srv.fetch;
  let proxy = true;
  const store = createButtonStore((url, opts) => (opts && proxy ? Promise.resolve({
    ok: true, status: 200, headers: { get: () => null },
    json: () => Promise.reject(new Error('not JSON')), text: () => Promise.resolve('<html>'),
  }) : get(url, opts)));
  await store.load();
  assert.deepEqual(await store.commit(add(btn('b'))), { status: 'error', error: 'unexpected response' });
  assert.deepEqual(shape(store.rows), [['a']]);
  proxy = false;
  assert.equal((await store.commit(add(btn('b')))).status, 'saved');
  assert.equal(s.srv.puts[0].headers['If-Match'], '"v1"', 'still with the version it knows');
});

test('an edit applies only while its button is where it was', async () => {
  const elsewhere = [rowsOf(['b', 'a'], ['c']), rowsOf(['a', 'x'], ['c']), rowsOf(['a']), rowsOf(['a'], ['b'])];
  for (const rows of elsewhere) {
    const s = await loaded(['a', 'b'], ['c']);
    const edit = s.store.edit({ row: 0, index: 1 }, 0);
    s.srv.data = { rows }; // changed on another device
    s.srv.version++;
    await s.store.load(); // and reloaded in the background
    for (const r of [await edit.save(btn('B')), await edit.remove(), await edit.move(-1), await edit.move(1)]) {
      assert.equal(r.status, 'stale', JSON.stringify(shape(rows)));
    }
    assert.equal(s.srv.puts.length, 0);
  }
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
