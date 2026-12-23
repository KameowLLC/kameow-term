// Package web holds the front end: the page, its scripts and styles, the
// default key buttons and the vendored xterm.js. They are embedded into the
// binary; the JavaScript itself has no build step.
package web

import "embed"

// FS contains the files served to the browser, at the root of the file system.
//
//go:embed index.html login.html login.js app.css app.js input.js store.js fonts.js lang.js copy.js macros.default.json vendor
var FS embed.FS
