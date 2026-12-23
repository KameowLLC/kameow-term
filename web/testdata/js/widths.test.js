// Tests for the character widths the terminal uses (the vendored
// addon-unicode11). They must be those of tmux and other programs, or a row
// with such a character moves out of line.
function widths() {
  let table = null;
  new Unicode11Addon.Unicode11Addon().activate({ unicode: { register(p) { table = p; } } });
  assert.equal(table.version, '11', 'the version app.js turns on');
  return (s) => [...s].map((c) => table.wcwidth(c.codePointAt(0)));
}
const all = (s, n) => assert.deepEqual(widths()(s), [...s].map(() => n), s);

test('an emoji is two cells wide', () => {
  all('✅❌⭐⚡❓⏰😀👍🎉🔥🚀💡📁🔒🟢', 2);
});

test('Chinese characters and full-width punctuation are two cells wide', () => {
  all('中文（）「」，。！ＡあアㄅＢ한', 2);
});

test('letters, lines and symbols are one cell wide', () => {
  all('aZ09éПΩ─│┌█░←→✓✗●○★①…—⠋⏺⎿✻', 1);
});
