package app

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KameowLLC/kameow-term/web"
)

// oneRow is a layout with the given buttons in a single row.
func oneRow(list ...macro) layout { return layout{Rows: [][]macro{list}} }

func TestValidateMacro(t *testing.T) {
	long := strings.Repeat("x", 2001)
	cases := []struct {
		name string
		in   []macro
		ok   bool
	}{
		{"empty row", nil, true},
		{"keys", []macro{{Label: "^C", Type: "keys", Steps: []keyStep{{Ctrl: true, Key: "c"}}}}, true},
		{"two steps", []macro{{Type: "keys", Steps: []keyStep{{Ctrl: true, Key: "b"}, {Key: "n"}}}}, true},
		{"named key", []macro{{Type: "keys", Steps: []keyStep{{Shift: true, Key: "Tab"}}}}, true},
		{"cjk label", []macro{{Label: "\u4e0b\u500b\u8996\u7a97", Type: "text", Text: "ls"}}, true},
		{"text", []macro{{Label: "ls", Type: "text", Text: "ls -la", Enter: true}}, true},
		{"unknown type", []macro{{Type: "exec"}}, false},
		{"no steps", []macro{{Type: "keys"}}, false},
		{"empty key", []macro{{Type: "keys", Steps: []keyStep{{Ctrl: true}}}}, false},
		{"long key", []macro{{Type: "keys", Steps: []keyStep{{Key: "ThisIsNotAKeyName"}}}}, false},
		{"unknown key name", []macro{{Type: "keys", Steps: []keyStep{{Key: "PageUp"}}}}, false},
		{"two characters", []macro{{Type: "keys", Steps: []keyStep{{Key: "ab"}}}}, false},
		{"control character", []macro{{Type: "keys", Steps: []keyStep{{Key: "\x01"}}}}, false},
		{"invalid utf-8", []macro{{Type: "keys", Steps: []keyStep{{Key: "\xff"}}}}, false},
		{"emoji key", []macro{{Type: "keys", Steps: []keyStep{{Key: "\U0001F600"}}}}, true},
		{"every key name", []macro{{Type: "keys", Steps: func() []keyStep {
			var steps []keyStep
			for _, n := range keyNames[:maxSteps] {
				steps = append(steps, keyStep{Key: n})
			}
			return steps
		}()}}, true},
		{"empty text", []macro{{Type: "text"}}, false},
		{"long text", []macro{{Type: "text", Text: long}}, false},
		{"long label", []macro{{Label: long, Type: "text", Text: "x"}}, false},
		{"ctrl modifier", []macro{{Label: "Ctrl", Type: "modifier", Mod: "ctrl"}}, true},
		{"alt modifier", []macro{{Type: "modifier", Mod: "alt"}}, true},
		{"shift modifier", []macro{{Type: "modifier", Mod: "shift"}}, false},
		{"modifier without mod", []macro{{Type: "modifier"}}, false},
		{"modifier with keys", []macro{{Type: "modifier", Mod: "ctrl", Steps: []keyStep{{Key: "c"}}}}, false},
		{"modifier with text", []macro{{Type: "modifier", Mod: "ctrl", Text: "rm -rf ~"}}, false},
		{"keyboard", []macro{{Label: "\u2328", Type: "keyboard"}}, true},
		{"keyboard with text", []macro{{Type: "keyboard", Text: "x", Enter: true}}, false},
		{"keyboard with enter", []macro{{Type: "keyboard", Enter: true}}, false},
		{"mod on a text button", []macro{{Type: "text", Text: "x", Mod: "ctrl"}}, false},
		{"too many", make([]macro, maxMacros+1), false},
	}
	for _, c := range cases {
		if err := validateLayout(oneRow(c.in...)); (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok = %v", c.name, err, c.ok)
		}
	}
}

func TestValidateLayoutRows(t *testing.T) {
	b := macro{Type: "text", Text: "x"}
	many := make([]macro, maxMacros/2+1)
	for i := range many {
		many[i] = b
	}
	cases := []struct {
		name string
		rows [][]macro
		ok   bool
	}{
		{"no rows", nil, false},
		{"one empty row", [][]macro{{}}, true},
		{"three rows", [][]macro{{b}, {}, {b}}, true},
		{"four rows", [][]macro{{b}, {b}, {b}, {b}}, false},
		{"limit counts every row", [][]macro{many, many}, false},
		{"bad button in a later row", [][]macro{{b}, {{Type: "exec"}}}, false},
	}
	for _, c := range cases {
		if err := validateLayout(layout{Rows: c.rows}); (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok = %v", c.name, err, c.ok)
		}
	}
}

func TestDefaultMacrosAreValid(t *testing.T) {
	data, err := fs.ReadFile(web.FS, "macros.default.json")
	if err != nil {
		t.Fatal(err)
	}
	var l layout
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatal(err)
	}
	if err := validateLayout(l); err != nil {
		t.Fatal(err)
	}
	// The first row holds the keys that were fixed before rows existed;
	// upgrade puts it above an old file's buttons.
	var first []string
	for _, m := range l.Rows[0] {
		first = append(first, m.Label)
	}
	if got, want := strings.Join(first, " "), "Esc Tab Ctrl Alt \u2190 \u2193 \u2191 \u2192 \u2328"; got != want {
		t.Errorf("default first row = %q, want %q", got, want)
	}
	if len(l.Rows) < 2 || len(l.Rows[1]) == 0 {
		t.Error("no default key buttons below the first row")
	}
}

// readLayout loads s and decodes it.
func readLayout(t *testing.T, s *macroStore) layout {
	t.Helper()
	data, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	var l layout
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatalf("stored configuration is not a layout: %v\n%s", err, data)
	}
	return l
}

func TestMacroStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "macros.json")
	defaults := `{"rows":[[]]}`
	s := &macroStore{path: path, defaults: []byte(defaults)}

	got, err := s.load()
	if err != nil || string(got) != defaults {
		t.Fatalf("load before save = %q, %v; want defaults", got, err)
	}

	want := oneRow(macro{Label: "^B", Type: "keys", Steps: []keyStep{{Ctrl: true, Key: "b"}}})
	want.Rows = append(want.Rows, []macro{{Label: "Ctrl", Type: "modifier", Mod: "ctrl"}})
	if _, err := s.save(want, ""); err != nil {
		t.Fatal(err)
	}
	l := readLayout(t, s)
	if len(l.Rows) != 2 || len(l.Rows[0]) != 1 || l.Rows[0][0].Label != "^B" || l.Rows[0][0].Steps[0].Key != "b" ||
		len(l.Rows[1]) != 1 || l.Rows[1][0].Mod != "ctrl" {
		t.Errorf("round trip mismatch: %+v", l)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("macros file should be 0600, got %v, %v", info, err)
	}

	if _, err := s.save(layout{Rows: [][]macro{nil}}, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.load(); !strings.Contains(string(got), `"rows": [
    []
  ]`) {
		t.Errorf("saving a nil row should store an empty row, got %q", got)
	}
}

// A file written before rows existed is a flat list shown below the fixed
// keys: it must come back as the default first row plus that list.
func TestMacroStoreUpgradesFlatList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "macros.json")
	old := `[{"label":"^B","type":"keys","steps":[{"ctrl":true,"key":"b"}]},{"label":"ls","type":"text","text":"ls"}]`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	defaults := `{"rows":[[{"label":"Esc","type":"keys","steps":[{"key":"Esc"}]}],[{"label":"x","type":"text","text":"x"}]]}`
	s := &macroStore{path: path, defaults: []byte(defaults)}

	l := readLayout(t, s)
	if len(l.Rows) != 2 || len(l.Rows[0]) != 1 || l.Rows[0][0].Label != "Esc" ||
		len(l.Rows[1]) != 2 || l.Rows[1][0].Label != "^B" || l.Rows[1][1].Text != "ls" {
		t.Fatalf("upgraded layout = %+v", l)
	}
	if err := validateLayout(l); err != nil {
		t.Errorf("upgraded layout is not valid: %v", err)
	}

	// The upgraded version is what a save must match, and the save writes the new format.
	data, _ := s.load()
	if _, err := s.save(l, etag(data)); err != nil {
		t.Fatalf("save on top of the upgraded layout: %v", err)
	}
	if raw, _ := os.ReadFile(path); !strings.HasPrefix(string(raw), "{") {
		t.Errorf("file not rewritten in the new format: %q", raw)
	}

}

// A full 0.1.x list gets the former fixed keys on top. The result must stay
// within the limit, or the server would refuse every later save, even one
// that deletes a button.
func TestMacroStoreUpgradesFullFlatList(t *testing.T) {
	const oldLimit = 200 // the most buttons 0.1.x stored
	old := make([]macro, oldLimit)
	for i := range old {
		old[i] = macro{Label: "x", Type: "text", Text: "x"}
	}
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "macros.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	defaults, err := fs.ReadFile(web.FS, "macros.default.json")
	if err != nil {
		t.Fatal(err)
	}
	l := readLayout(t, &macroStore{path: path, defaults: defaults})
	if len(l.Rows) != 2 || len(l.Rows[1]) != oldLimit {
		t.Fatalf("upgrade lost buttons: %d rows", len(l.Rows))
	}
	if err := validateLayout(l); err != nil {
		t.Errorf("a full old list cannot be saved after the upgrade: %v", err)
	}
}

// The page draws whatever load returns, so a file someone edited by hand
// must be a valid layout or be reported, never served as it is.
func TestMacroStoreChecksTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "macros.json")
	s := &macroStore{path: path, defaults: []byte(`{"rows":[[]]}`)}
	for _, c := range []struct{ name, file, want string }{
		{"not json", "not json", "invalid character"},
		{"empty file", "", "unexpected end"},
		{"no rows", "{}", "needs 1-3 rows"},
		{"null button", `{"rows":[[null]]}`, "row 1, button 1"},
		{"modifier without mod", `{"rows":[[],[{"type":"modifier"}]]}`, "row 2, button 1"},
		{"bad button in a flat list", `[{"type":"keys"}]`, "row 2, button 1"},
	} {
		if err := os.WriteFile(path, []byte(c.file), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := s.load(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: load = %q, %v; want an error with %q", c.name, got, err, c.want)
		}
	}

	// What is served is what was checked: Go matches names in any case and
	// reads a null row as an empty one, the page does neither.
	if err := os.WriteFile(path, []byte(`{"Rows":[null,[{"Type":"text","Text":"ls"}]]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	var plain struct {
		Rows [][]map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(got, &plain); err != nil {
		t.Fatal(err)
	}
	if len(plain.Rows) != 2 || plain.Rows[0] == nil || plain.Rows[1][0]["type"] != "text" {
		t.Errorf("served %s", got)
	}
}

// A symlink planted at the old fixed temp name must not be written through.
func TestMacroStoreIgnoresPlantedTempFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "macros.json")
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, path+".tmp"); err != nil {
		t.Fatal(err)
	}
	s := &macroStore{path: path, defaults: []byte(`{"rows":[[]]}`)}
	if _, err := s.save(oneRow(macro{Label: "a", Type: "text", Text: "a"}), ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(victim); string(got) != "keep" {
		t.Errorf("victim overwritten: %q", got)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") && e.Name() != "macros.json.tmp" {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}
