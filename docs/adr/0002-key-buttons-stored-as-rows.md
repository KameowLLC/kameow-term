# 2. Key buttons are stored as rows; every key is a button

Date: 2026-12-10 · Status: accepted

## Context

Up to 0.1.x the page had a fixed key row (Esc, Tab, sticky Ctrl and Alt,
arrows, keyboard toggle) built into `web/app.js`, and one row of key buttons
stored on the server as a flat JSON list. Users want to change every key,
the fixed ones included, and to have up to three rows.

## Decision

- The stored configuration is a *layout*: `{"rows": [[button, ...], ...]}`
  with 1 to `maxRows` (3) rows. `maxMacros` limits the buttons in all rows
  together. It goes from 200 to 210: a full old list plus the nine former
  fixed keys must stay within it, or no change to it could be saved. The
  request size limit is unchanged.
- The former fixed keys are ordinary key buttons. Esc, Tab and the arrows are
  key combos. Two button types are added for what they did that a key combo
  cannot: `modifier` (a sticky Ctrl or Alt, `mod` one of `modifierNames`) and
  `keyboard` (show or hide the on-screen keyboard). Neither sends anything to
  the shell, and the server rejects them with keys, text or Enter. So the new
  types cannot be used to type commands.
- The connection dot and the tool buttons (＋, ✎, ⚙) are not stored. They
  are always drawn, so no saved layout can take away the way to edit it.
- The former fixed keys are in the stored list now, so a list that cannot be
  loaded would leave a phone without Esc or Ctrl. `/schema.js` therefore
  carries the default first row, and the page shows it until a load succeeds.
  It is never saved.
- The stored file is checked when it is read, and an invalid one is reported
  instead of served: one button the page cannot draw would take the whole bar
  with it, the tools included.
- A file in the old format is upgraded when it is read (`macroStore.parse`):
  the default layout's first row (the former fixed keys), then the old list.
  The ETag is computed from the upgraded bytes, so a page that loaded the
  upgraded layout can save on top of it. The file is rewritten in the new
  format by the next save.
- `PUT /api/macros` rejects a flat list with a message asking for a reload:
  a page loaded before the upgrade would otherwise save a list that no
  longer means the same thing.

## Consequences

- No button is lost on upgrade, and the first view after it looks as before.
- A page left open across the upgrade can neither load nor save buttons until
  it is reloaded; it reports the error instead of overwriting anything.
- Downgrading to 0.1.x after saving leaves a file that 0.1.x does not read as
  a list. Its page reports that the buttons cannot be loaded.
