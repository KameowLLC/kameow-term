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

func TestValidateMacros(t *testing.T) {
	long := strings.Repeat("x", 2001)
	cases := []struct {
		name string
		in   []macro
		ok   bool
	}{
		{"empty list", nil, true},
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
		{"too many", make([]macro, maxMacros+1), false},
	}
	for _, c := range cases {
		if err := validateMacros(c.in); (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok = %v", c.name, err, c.ok)
		}
	}
}

func TestDefaultMacrosAreValid(t *testing.T) {
	data, err := fs.ReadFile(web.FS, "macros.default.json")
	if err != nil {
		t.Fatal(err)
	}
	var list []macro
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		t.Fatal("no default macros")
	}
	if err := validateMacros(list); err != nil {
		t.Fatal(err)
	}
}

func TestMacroStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "macros.json")
	s := &macroStore{path: path, defaults: []byte(`[]`)}

	got, err := s.load()
	if err != nil || string(got) != "[]" {
		t.Fatalf("load before save = %q, %v; want defaults", got, err)
	}

	want := []macro{{Label: "^B", Type: "keys", Steps: []keyStep{{Ctrl: true, Key: "b"}}}}
	if _, err := s.save(want, ""); err != nil {
		t.Fatal(err)
	}
	got, err = s.load()
	if err != nil {
		t.Fatal(err)
	}
	var list []macro
	if err := json.Unmarshal(got, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Label != "^B" || list[0].Steps[0].Key != "b" {
		t.Errorf("round trip mismatch: %+v", list)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("macros file should be 0600, got %v, %v", info, err)
	}

	if _, err := s.save(nil, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.load(); strings.TrimSpace(string(got)) != "[]" {
		t.Errorf("saving nil should store an empty list, got %q", got)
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
	s := &macroStore{path: path, defaults: []byte(`[]`)}
	if _, err := s.save([]macro{{Label: "a", Type: "text", Text: "a"}}, ""); err != nil {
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
