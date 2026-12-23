package web_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/dop251/goja"

	"github.com/KameowLLC/kameow-term/internal/app"
	"github.com/KameowLLC/kameow-term/web"
)

// TestJS runs the front-end tests in testdata/js/*.test.js. Each file runs
// in a fresh goja runtime with the page's DOM-free scripts loaded exactly as
// the browser gets them: schema.js (from app.SchemaJS), input.js, store.js,
// fonts.js, lang.js, copy.js and the vendored addon-unicode11.js.
// A test file calls test(name, fn); fn may be async. See
// docs/adr/0001-front-end-tests-run-in-goja.md.
func TestJS(t *testing.T) {
	files, err := filepath.Glob("testdata/js/*.test.js")
	if err != nil || len(files) == 0 {
		t.Fatalf("no JS test files found: %v", err)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) { runJSTestFile(t, f) })
	}
}

func runJSTestFile(t *testing.T, path string) {
	vm := goja.New()
	run := func(name, src string) {
		t.Helper()
		if _, err := vm.RunScript(name, src); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	run("schema.js", string(app.SchemaJS()))
	for _, name := range []string{"input.js", "store.js", "fonts.js", "lang.js", "copy.js", "vendor/addon-unicode11.js"} {
		src, err := fs.ReadFile(web.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		run(name, string(src))
	}
	run("harness", jsHarness)
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	run(path, string(src))

	var tests []map[string]any
	if err := vm.ExportTo(vm.Get("__tests"), &tests); err != nil {
		t.Fatal(err)
	}
	if len(tests) == 0 {
		t.Fatalf("%s defines no tests", path)
	}
	runOne, ok := goja.AssertFunction(vm.Get("__run"))
	if !ok {
		t.Fatal("harness has no __run")
	}
	for i, tc := range tests {
		t.Run(tc["name"].(string), func(t *testing.T) {
			// goja drains the promise job queue when the outermost call
			// returns, so a test whose awaits are all on already-resolved
			// fakes has settled by then.
			v, err := runOne(goja.Undefined(), vm.ToValue(i))
			if err != nil {
				t.Fatal(err)
			}
			p, ok := v.Export().(*goja.Promise)
			if !ok {
				t.Fatal("__run did not return a promise")
			}
			switch p.State() {
			case goja.PromiseStateRejected:
				t.Fatal(p.Result().String())
			case goja.PromiseStatePending:
				t.Fatal("test did not settle; it waits on something the fakes never resolve")
			}
		})
	}
}

// jsHarness gives test files test(), assert and a fake server for store tests.
const jsHarness = `
var __tests = [];
function test(name, fn) { __tests.push({ name: name, fn: fn }); }
function __run(i) { return Promise.resolve().then(function () { return __tests[i].fn(); }); }

var show = function (v) { return JSON.stringify(v); };
// repeat builds s n times. Use it instead of String.prototype.repeat, which in
// goja breaks characters outside the BMP ('\u{1F600}'.repeat(2) has length 3).
function repeat(s, n) { var out = ''; for (var i = 0; i < n; i++) out += s; return out; }
var assert = {
  equal: function (got, want, msg) {
    if (got !== want) throw new Error((msg ? msg + ': ' : '') + 'got ' + show(got) + ', want ' + show(want));
  },
  deepEqual: function (got, want, msg) {
    if (show(got) !== show(want)) throw new Error((msg ? msg + ': ' : '') + 'got ' + show(got) + ', want ' + show(want));
  },
  ok: function (v, msg) { if (!v) throw new Error(msg || 'expected a truthy value'); },
};

// fakeServer imitates /api/macros: GET returns the stored configuration
// (data, { rows }) and its version tag, PUT honours If-Match (412 on a stale
// tag). Like the server it stores buttons in its own spelling (field order,
// no empty fields) and answers a PUT with what it stored. Set down to fail
// every request, or dropETag to leave out the ETag header as some proxies do.
function fakeServer(data) {
  var srv = { data: data, version: 1, down: false, dropETag: false, rejectWith: null, puts: [] };
  srv.tag = function () { return '"v' + srv.version + '"'; };
  function respond(status, body, withTag) {
    var headers = {};
    if (withTag) {
      headers['X-Macros-ETag'] = srv.tag();
      if (!srv.dropETag) headers['ETag'] = srv.tag();
    }
    return Promise.resolve({
      ok: status >= 200 && status < 300,
      status: status,
      headers: { get: function (n) { return headers[n] === undefined ? null : headers[n]; } },
      json: function () { return Promise.resolve(JSON.parse(body)); },
      text: function () { return Promise.resolve(body); },
    });
  }
  function spell(button) {
    var out = {};
    ['label', 'type', 'steps', 'text', 'enter', 'mod'].forEach(function (k) {
      if (k === 'label' || k === 'type' || (button[k] && button[k].length !== 0)) out[k] = button[k];
    });
    return out;
  }
  srv.fetch = function (url, opts) {
    if (srv.down) return Promise.reject(new Error('network down'));
    if (!opts || !opts.method || opts.method === 'GET') return respond(200, JSON.stringify(srv.data), true);
    srv.puts.push(opts);
    if (srv.rejectWith) return respond(400, srv.rejectWith, false);
    var ifMatch = opts.headers['If-Match'];
    if (ifMatch && ifMatch !== srv.tag()) return respond(412, 'changed elsewhere', false);
    srv.data = { rows: JSON.parse(opts.body).rows.map(function (row) { return row.map(spell); }) };
    srv.version++;
    return respond(200, JSON.stringify(srv.data), true);
  };
  return srv;
}
`
