// The stored list client: the page's copy of the key button rows stored on
// the server, and the rules for changing them. No DOM access; tested in
// testdata/js/store.test.js. Defines the global kameowStore.
(function (root) {
  'use strict';

  // X-Macros-ETag survives proxies that drop or rewrite ETag.
  const tagOf = (r) => r.headers.get('X-Macros-ETag') || r.headers.get('ETag') || '';
  const failure = async (r) => `${r.status} ${(await r.text()).trim()}`;
  const isLayout = (d) => !!d && Array.isArray(d.rows) && !!d.rows.length && d.rows.every(Array.isArray);

  // createButtonStore keeps the rows of key buttons (an array of arrays of
  // buttons, stored as { rows }) and their version tag. shown is what to
  // draw: the stored rows, or fallback until they have been loaded once. The
  // fallback is never saved.
  //
  //   load()          → { ok: true } | { ok: false, error }
  //   commit(update)  → { status: 'saved' | 'conflict' | 'stale' | 'busy' | 'error', error? }
  //   edit(pos, row)  → an edit of one button, see below
  //
  // commit applies update to a copy of the stored rows and saves it with
  // If-Match, adopting what the server stored only when it accepts. It never
  // writes a list that failed to load: it loads first and applies update to
  // what it got. update returns null when the list no longer holds what the
  // caller meant to change (it was reloaded in the background); commit then
  // reports 'stale' without saving. On a conflict (another device saved in
  // between) it reloads the list and reports 'conflict'. While a commit is in
  // progress another one reports 'busy' (a double tap). A failed load keeps
  // the previous list, and so does one that a save or a later load has overtaken.
  function createButtonStore(fetchFn, fallback) {
    let rows = [];
    let tag = '';
    let loaded = false;
    let committing = false;
    let asked = 0; // counts loads and saves
    let adopted = 0; // the one that rows came from

    // adopt takes over rows that load or save number n got from the server,
    // unless a later one was faster.
    function adopt(n, newRows, newTag) {
      if (n < adopted) return;
      adopted = n;
      rows = newRows;
      tag = newTag;
      loaded = true;
    }

    async function load() {
      const n = ++asked;
      try {
        const r = await fetchFn('/api/macros');
        if (!r.ok) throw new Error(await failure(r));
        const data = await r.json();
        if (!isLayout(data)) throw new Error('unexpected response');
        adopt(n, data.rows, tagOf(r));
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
        // Not from the server but, for example, a proxy's sign-in page.
        if (!tagOf(r)) return { status: 'error', error: 'unexpected response' };
        const n = ++asked; // a load asked for before now may have read the old rows
        // The server's own spelling of the buttons, so that the next load does
        // not make them look changed. The save counts even if this is lost.
        const stored = await r.json().catch(() => null);
        adopt(n, isLayout(stored) ? stored.rows : next, tagOf(r));
        return { status: 'saved' };
      } catch (e) {
        return { status: 'error', error: e.message };
      }
    }

    // edit starts an edit of the button at pos ({ row, index }), or of a new
    // one for row when pos is null. Its save, remove and move are commits
    // that apply only while the button is still where the edit found or moved
    // it; otherwise they report 'stale'. Every edit keeps its own position, so
    // one that is still being saved cannot affect the next.
    //
    //   button            the button as it was, or null for a new one
    //   save(button, to)  stores button, in row to if given
    //   remove()
    //   move(delta)       swaps places within the row; 'unchanged' at its end
    function edit(pos, row) {
      const button = pos ? rows[pos.row][pos.index] : null;
      const original = JSON.stringify(button);
      const inPlace = (rs) => holds(rs, pos, original);
      return {
        button,
        save: (b, to = row) => commit((rs) => (!pos || inPlace(rs) ? putButton(rs, pos, to, b) : null)),
        remove: () => commit((rs) => (inPlace(rs) ? removeButton(rs, pos) : null)),
        async move(delta) {
          const to = pos && { row: pos.row, index: pos.index + delta };
          if (inPlace(rows) && !rows[to.row][to.index]) return { status: 'unchanged' };
          const r = await commit((rs) => (inPlace(rs) ? swapButtons(rs, pos, to) : null));
          if (r.status === 'saved') pos = to;
          return r;
        },
      };
    }

    return {
      get rows() { return rows; },
      get shown() { return loaded ? rows : fallback; },
      get loaded() { return loaded; },
      load,
      commit,
      edit,
    };
  }

  // Changes for commit's update. Each takes the copy of the rows that commit
  // passes, changes it and returns it, or returns null when the change no
  // longer applies. A position is { row, index }. The page uses addRow and
  // removeRow; the button changes are for edit.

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

  // swapButtons swaps the buttons at a and b, two positions in the same row.
  function swapButtons(rows, a, b) {
    const row = rows[a.row];
    if (!row[b.index]) return null;
    [row[a.index], row[b.index]] = [row[b.index], row[a.index]];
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

  root.kameowStore = { createButtonStore, addRow, removeRow };
})(globalThis);
