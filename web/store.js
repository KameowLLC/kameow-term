// The stored list client: the page's copy of the key buttons stored on the
// server, and the rules for changing them. No DOM access; tested in
// testdata/js/store.test.js. Defines the global kameowStore.
(function (root) {
  'use strict';

  // X-Macros-ETag survives proxies that drop or rewrite ETag.
  const tagOf = (r) => r.headers.get('X-Macros-ETag') || r.headers.get('ETag') || '';
  const failure = async (r) => `${r.status} ${(await r.text()).trim()}`;

  // createButtonStore keeps the list and its version tag.
  //
  //   load()          → { ok: true } | { ok: false, error }
  //   commit(update)  → { status: 'saved' | 'conflict' | 'stale' | 'busy' | 'error', error? }
  //
  // commit applies update to a copy of the stored list and saves it with
  // If-Match, adopting the result only when the server accepts it. It never
  // writes a list that failed to load: it loads first and applies update to
  // what it got. update returns null when the list no longer holds what the
  // caller meant to change (it was reloaded in the background); commit then
  // reports 'stale' without saving. On a conflict (another device saved in
  // between) it reloads the list and reports 'conflict'. While a commit is in
  // progress another one reports 'busy' (a double tap). A failed load keeps
  // the previous list.
  function createButtonStore(fetchFn) {
    let list = [];
    let tag = '';
    let loaded = false;
    let committing = false;

    async function load() {
      try {
        const r = await fetchFn('/api/macros');
        if (!r.ok) throw new Error(await failure(r));
        const data = await r.json();
        if (!Array.isArray(data)) throw new Error('unexpected response');
        list = data;
        tag = tagOf(r);
        loaded = true;
        return { ok: true };
      } catch (e) {
        return { ok: false, error: e.message };
      }
    }

    async function commit(update) {
      if (committing) return { status: 'busy' };
      committing = true;
      try {
        return await save(update);
      } finally {
        committing = false;
      }
    }

    async function save(update) {
      if (!loaded) {
        const l = await load();
        if (!l.ok) return { status: 'error', error: l.error };
      }
      const next = update(list.slice());
      if (next === null) return { status: 'stale' };
      try {
        const headers = { 'Content-Type': 'application/json' };
        if (tag) headers['If-Match'] = tag;
        const r = await fetchFn('/api/macros', { method: 'PUT', headers, body: JSON.stringify(next) });
        if (r.status === 412) {
          await load();
          return { status: 'conflict' };
        }
        if (!r.ok) return { status: 'error', error: await failure(r) };
        list = next;
        tag = tagOf(r);
        return { status: 'saved' };
      } catch (e) {
        return { status: 'error', error: e.message };
      }
    }

    return {
      get list() { return list; },
      get loaded() { return loaded; },
      load,
      commit,
    };
  }

  root.kameowStore = { createButtonStore };
})(globalThis);
