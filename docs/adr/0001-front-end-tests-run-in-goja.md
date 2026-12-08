# 1. Front-end tests run in goja under `go test`

Date: 2026-12-08 · Status: accepted

## Context

The page logic with the most bugs (saving the stored list, input encoding)
had no tests. The front end must stay plain JavaScript with no build step
(AGENTS.md), the development machine has no Node.js, and CI only runs Go.

## Decision

The DOM-free parts of the page live in their own scripts (`web/input.js`,
`web/store.js`, plus the generated `/schema.js`) that define one global each.
`web/js_test.go` loads them, exactly as served, into
[goja](https://github.com/dop251/goja), a JavaScript engine written in Go, and
runs `web/testdata/js/*.test.js`. `go test ./...` therefore covers the front end
with no extra tool.

goja is pinned to `cfe4039cb6d7` (2026-06-03), the last commit that supports
Go 1.23; newer commits require Go 1.26. It is imported only by a `_test.go`
file, so it is not linked into the binary.

## Consequences

- Code that touches the DOM, xterm.js or the WebSocket (`web/app.js`) is not
  covered; keep logic out of it and in the tested scripts.
- Test scripts may use what goja supports (ES2020-level syntax, promises,
  async/await), not browser APIs. Fakes such as `fakeServer` live in the
  harness in `web/js_test.go`.
- Raising the minimum Go version would allow a newer goja.
- goja is not a browser engine and has quirks. Known: `String.prototype.repeat`
  breaks characters outside the BMP; test files use the harness's `repeat()`
  instead. When a test fails only in goja, check the same code in
  JavaScriptCore (`osascript -l JavaScript`) before changing page code.
