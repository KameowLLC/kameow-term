// Tests for web/store.js against a fake /api/macros.
const { createButtonStore } = kameowStore;
const btn = (label) => ({ label: label, type: 'text', text: label });
const add = (b) => (list) => { list.push(b); return list; };

test('load, then save with the version tag', async () => {
  const srv = fakeServer([btn('a')]);
  const store = createButtonStore(srv.fetch);
  assert.deepEqual(await store.load(), { ok: true });
  assert.ok(store.loaded);
  const r = await store.commit(add(btn('b')));
  assert.equal(r.status, 'saved');
  assert.equal(srv.puts[0].headers['If-Match'], '"v1"');
  assert.deepEqual(store.list.map((b) => b.label), ['a', 'b']);
  assert.deepEqual(srv.list.map((b) => b.label), ['a', 'b']);
  assert.equal((await store.commit(add(btn('c')))).status, 'saved', 'uses the new tag');
  assert.equal(srv.puts[1].headers['If-Match'], '"v2"');
});

// Regression: a save after a failed load must not overwrite the stored buttons.
test('a save after a failed load applies the change to the stored list', async () => {
  const srv = fakeServer([btn('a'), btn('b')]);
  const store = createButtonStore(srv.fetch);
  srv.down = true;
  assert.equal((await store.load()).ok, false);
  assert.deepEqual(store.list, []);
  srv.down = false; // the server comes back while the editor is open
  const r = await store.commit(add(btn('new')));
  assert.equal(r.status, 'saved');
  assert.deepEqual(srv.list.map((b) => b.label), ['a', 'b', 'new'], 'stored buttons survive');
});

test('nothing is written while the list cannot be loaded', async () => {
  const srv = fakeServer([btn('a')]);
  const store = createButtonStore(srv.fetch);
  srv.down = true;
  const r = await store.commit(add(btn('new')));
  assert.equal(r.status, 'error');
  assert.equal(srv.puts.length, 0);
});

test('a stale save is refused and the list reloaded', async () => {
  const srv = fakeServer([btn('a')]);
  const phone = createButtonStore(srv.fetch);
  const laptop = createButtonStore(srv.fetch);
  await phone.load();
  await laptop.load();
  assert.equal((await laptop.commit(add(btn('from laptop')))).status, 'saved');
  const r = await phone.commit(add(btn('from phone')));
  assert.equal(r.status, 'conflict');
  assert.deepEqual(srv.list.map((b) => b.label), ['a', 'from laptop'], 'laptop edit kept');
  assert.deepEqual(phone.list.map((b) => b.label), ['a', 'from laptop'], 'phone reloaded');
  assert.equal((await phone.commit(add(btn('from phone')))).status, 'saved', 'retry works');
});

test('the version survives a proxy that drops ETag', async () => {
  const srv = fakeServer([btn('a')]);
  srv.dropETag = true;
  const store = createButtonStore(srv.fetch);
  await store.load();
  await store.commit(add(btn('b')));
  assert.equal(srv.puts[0].headers['If-Match'], '"v1"');
});

test('a rejected save keeps the stored list and reports why', async () => {
  const srv = fakeServer([btn('a')]);
  const store = createButtonStore(srv.fetch);
  await store.load();
  srv.rejectWith = 'macro 1: label too long';
  const r = await store.commit(add(btn('b')));
  assert.equal(r.status, 'error');
  assert.ok(r.error.indexOf('label too long') >= 0, r.error);
  assert.deepEqual(store.list.map((b) => b.label), ['a']);
});

test('a failed reload keeps the list already loaded', async () => {
  const srv = fakeServer([btn('a')]);
  const store = createButtonStore(srv.fetch);
  await store.load();
  srv.down = true;
  assert.equal((await store.load()).ok, false);
  assert.ok(store.loaded);
  assert.deepEqual(store.list.map((b) => b.label), ['a']);
});

test('a second commit while one is in progress reports busy, not a conflict', async () => {
  const srv = fakeServer([btn('a')]);
  const store = createButtonStore(srv.fetch);
  await store.load();
  const first = store.commit(add(btn('b')));
  const second = store.commit(add(btn('c')));
  assert.equal((await second).status, 'busy');
  assert.equal((await first).status, 'saved');
  assert.deepEqual(srv.list.map((b) => b.label), ['a', 'b']);
  assert.equal((await store.commit(add(btn('c')))).status, 'saved', 'free again afterwards');
});

test('an update that no longer matches the list is not saved', async () => {
  const srv = fakeServer([btn('a'), btn('b')]);
  const store = createButtonStore(srv.fetch);
  await store.load();
  const r = await store.commit(() => null);
  assert.equal(r.status, 'stale');
  assert.equal(srv.puts.length, 0);
});
