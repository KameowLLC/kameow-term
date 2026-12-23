# 3. Bundled half-width fonts instead of resized Chinese characters

Date: 2026-12-23 · Status: accepted

## Context

A Chinese character takes two terminal cells. System monospaced fonts (SF Mono,
Menlo, Consolas) have cells of 0.55 to 0.62 em, and Chinese fonts have
characters of 1 em, so each one leaves a gap. The first fix enlarged the
system's Chinese font by about 20% with `size-adjust`. That closed the gap, but
Chinese characters became visibly taller than the Latin ones and than a row.

Fonts drawn for this, such as Sarasa Mono, have letters of 0.5 em. Phones have
none installed, and one with Chinese characters is 10 MB or more.

## Decision

- Bundle only the Latin part of such fonts, regular and bold: Iosevka Charon
  Mono, the default, with box-drawing and Braille characters that serve all of
  them (36 KB), M PLUS 1 Code (19 KB) and Inconsolata (36 KB), all OFL-1.1.
  Chinese characters come from the system's font, unchanged.
- More than one, because Safari hides the fonts a user installed from web
  pages: a phone has no others to choose from. Those not in use are not loaded.
- Copy the files from the `@fontsource` npm packages unmodified, so that CI can
  compare them and no build step is needed.
- Use only the characters a font draws one cell wide (`unicode-range` in
  `web/app.css`). The arrows, ellipsis, dash and most symbols of Iosevka are two
  cells wide and would cover the next character.
- Draw the box-drawing characters 6% larger, so that lines join between rows.
- Offer no font that would need resizing.

## Consequences

- Chinese and Latin characters keep the proportions their designers gave them.
- At the same font size a row has about 20% more columns. With the default font
  it is 18 px high instead of 16 or 17, so slightly fewer rows fit.
- Arrows, symbols, Greek and Cyrillic come from the system's monospaced font,
  about 20% wider than a cell. They can touch the next character.
- Every page load fetches the default font's 36 KB again, and the chosen one's,
  as responses are not cached.
