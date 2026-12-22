// The stored list client: the page's copy of the key button rows stored on
// the server, and the rules for changing them. No DOM access; tested in
// testdata/js/store.test.js. Defines the global kameowStore.
(function (root) {
  'use strict';

  // X-Macros-ETag survives proxies that drop or rewrite ETag.
  const tagOf = (r) => r.headers.get('X-Macros-ETag') || r.headers.get('ETag') || '';
  const failure = async (r) => `${r.status} ${(await r.text()).trim()}`;

  // createButtonStore keeps the rows of key buttons (an array of arrays of
  // buttons, stored as { rows }) and their version tag. shown is what to
  // draw: the stored rows, or fallback until they have been loaded once. The
  // fallback is never saved.
  //
  //   load()          → { ok: true } | { ok: false, error }
  //   commit(update)  → { status: 'saved' | 'conflict' | 'stale' | 'busy' | 'error', error? }
  //
  // commit applies update to a copy of the stored rows and saves it with
  // If-Match, adopting the result only when the server accepts it. It never
  // writes a list that failed to load: it loads first and applies update to
  // what it got. update returns null when the list no longer holds what the
  // caller meant to change (it was reloaded in the background); commit then
  // reports 'stale' without saving. On a conflict (another device saved in
  // between) it reloads the list and reports 'conflict'. While a commit is in
  // progress another one reports 'busy' (a double tap). A failed load keeps
  // the previous list.
  function createButtonStore(fetchFn, fallback) {
    let rows = [];
    let tag = '';
    let loaded = false;
    let committing = false;

    async function load() {
      try {
        const r = await fetchFn('/api/macros');
        if (!r.ok) throw new Error(await failure(r));
        const data = await r.json();
        if (!data || !Array.isArray(data.rows) || !data.rows.length || !data.rows.every(Array.isArray)) throw new Error('unexpected response');
        rows = data.rows;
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
      const next = update(rows.map((row) => row.slice()));
      if (next === null) return { status: 'stale' };
      try {
        const headers = { 'Content-Type': 'application/json' };
        if (tag) headers['If-Match'] = tag;
        const r = await fetchFn('/api/macros', { method: 'PUT', headers, body: JSON.stringify({ rows: next }) });
        if (r.status === 412) {
          await load();
          return { status: 'conflict' };
        }
        if (!r.ok) return { status: 'error', error: await failure(r) };
        rows = next;
        tag = tagOf(r);
        return { status: 'saved' };
      } catch (e) {
        return { status: 'error', error: e.message };
      }
    }

    return {
      get rows() { return rows; },
      get shown() { return loaded ? rows : fallback; },
      get loaded() { return loaded; },
      load,
      commit,
    };
  }

  // Row edits for commit's update. Each takes the copy of the rows that
  // commit passes, changes it and returns it, or returns null when the
  // change no longer applies. A position is { row, index }.

  // holds reports whether rows still has, at pos, the button that was there
  // as original (its JSON): a background reload may have changed the rows.
  const holds = (rows, pos, original) =>
    !!pos && pos.row < rows.length && pos.index < rows[pos.row].length &&
    JSON.stringify(rows[pos.row][pos.index]) === original;

  // putButton stores button in row: in place of the one at from, or at the
  // end of row when it is new (from is null) or moves to another row.
  function putButton(rows, from, row, button) {
    if (row < 0 || row >= rows.length) return null;
    if (from && from.row === row) {
      rows[row][from.index] = button;
      return rows;
    }
    if (from) rows[from.row].splice(from.index, 1);
    rows[row].push(button);
    return rows;
  }

  function removeButton(rows, pos) {
    rows[pos.row].splice(pos.index, 1);
    return rows;
  }

  // swapButtons swaps the button at pos with its neighbour delta places away in the same row.
  function swapButtons(rows, pos, delta) {
    const row = rows[pos.row];
    const j = pos.index + delta;
    if (j < 0 || j >= row.length) return null;
    [row[pos.index], row[j]] = [row[j], row[pos.index]];
    return rows;
  }

  // addRow appends an empty row, up to maxRows.
  function addRow(rows, maxRows) {
    if (rows.length >= maxRows) return null;
    rows.push([]);
    return rows;
  }

  // removeRow removes row r but keeps its buttons: they join the end of the
  // row above, or the start of the next row when r is the first. The last
  // remaining row cannot be removed.
  function removeRow(rows, r) {
    if (rows.length <= 1 || r < 0 || r >= rows.length) return null;
    if (r === 0) rows[1] = rows[0].concat(rows[1]);
    else rows[r - 1] = rows[r - 1].concat(rows[r]);
    rows.splice(r, 1);
    return rows;
  }

  root.kameowStore = { createButtonStore, holds, putButton, removeButton, swapButtons, addRow, removeRow };
})(globalThis);
