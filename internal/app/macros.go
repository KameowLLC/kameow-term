package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/KameowLLC/kameow-term/web"
)

const (
	maxRows = 3
	// maxMacros counts the buttons in all rows together. It leaves room for a
	// full list from 0.1.x (200 buttons) plus the nine keys that were fixed
	// then and that upgrading adds.
	maxMacros     = 210
	maxSteps      = 20
	maxLabelRunes = 40
	maxTextRunes  = 2000
	// maxMacrosBytes bounds a PUT body. It is large enough for the largest
	// list the limits above allow, with every rune JSON-escaped as \uXXXX.
	maxMacrosBytes = 4 << 20
)

// keyNames is the vocabulary of named keys a key step may use; any other
// key must be a single printable character. The front end's encoder
// (web/input.js) has an escape sequence for every name, which
// web/testdata/js/input.test.js checks.
var keyNames = []string{
	"Esc", "Tab", "Enter", "Space", "Backspace",
	"Up", "Down", "Right", "Left", "Home", "End",
	"PgUp", "PgDn", "Insert", "Delete",
	"F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12",
}

// modifierNames are the sticky modifiers a modifier button may arm.
var modifierNames = []string{"ctrl", "alt"}

// validKey reports whether a key step's key is a named key or one printable character.
func validKey(k string) bool {
	if slices.Contains(keyNames, k) {
		return true
	}
	r, size := utf8.DecodeRuneInString(k)
	return size > 0 && size == len(k) && r != utf8.RuneError && !unicode.IsControl(r)
}

// buttonSchema is the part of the key button rules the front end needs. It
// is served as /schema.js so the page never keeps its own copy of the limits.
// FallbackRow is what the page shows while it has no stored buttons, so a
// list that cannot be loaded does not leave a phone without Esc or Ctrl.
type buttonSchema struct {
	MaxRows    int      `json:"maxRows"`
	MaxButtons int      `json:"maxButtons"`
	MaxSteps   int      `json:"maxSteps"`
	MaxLabel   int      `json:"maxLabel"`
	MaxText    int      `json:"maxText"`
	KeyNames   []string `json:"keyNames"`
	Modifiers  []string `json:"modifiers"`

	FallbackRow []macro `json:"fallbackRow"`
}

var schema = buttonSchema{
	MaxRows:    maxRows,
	MaxButtons: maxMacros,
	MaxSteps:   maxSteps,
	MaxLabel:   maxLabelRunes,
	MaxText:    maxTextRunes,
	KeyNames:   keyNames,
	Modifiers:  modifierNames,

	FallbackRow: defaultLayout().Rows[0],
}

// defaultLayout is the built-in button set. Its first row holds the keys
// that were fixed before rows existed.
func defaultLayout() layout {
	data, err := web.FS.ReadFile("macros.default.json")
	if err != nil {
		panic(err)
	}
	var l layout
	if err := json.Unmarshal(data, &l); err != nil {
		panic(err)
	}
	return l
}

// SchemaJS is the script served as /schema.js; it defines the global
// kameowSchema. Exported for the front-end tests in web/.
func SchemaJS() []byte {
	data, err := json.Marshal(schema)
	if err != nil {
		panic(err)
	}
	return []byte("var kameowSchema = " + string(data) + ";\n")
}

func serveSchema(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write(SchemaJS())
}

var (
	errMacrosChanged = errors.New("macros changed since they were loaded")
	// errBadMacros wraps what is wrong with the content of the stored file.
	errBadMacros = errors.New("the key button file is not valid")
)

// etag is the strong validator of a stored configuration.
func etag(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// keyStep is one key press, optionally combined with modifiers.
type keyStep struct {
	Ctrl  bool   `json:"ctrl,omitempty"`
	Alt   bool   `json:"alt,omitempty"`
	Shift bool   `json:"shift,omitempty"`
	Key   string `json:"key"`
}

// macro is one key button:
//
//   - "keys": a sequence of key presses (Steps);
//   - "text": a piece of text typed into the terminal, then Enter if Enter is set;
//   - "modifier": a sticky modifier (Mod, one of modifierNames) that applies
//     to the next key;
//   - "keyboard": shows or hides the on-screen keyboard.
type macro struct {
	Label string    `json:"label"`
	Type  string    `json:"type"`
	Steps []keyStep `json:"steps,omitempty"`
	Text  string    `json:"text,omitempty"`
	Enter bool      `json:"enter,omitempty"`
	Mod   string    `json:"mod,omitempty"`
}

// layout is the stored key button configuration: 1 to maxRows rows of
// buttons, shown top to bottom above the on-screen keyboard.
type layout struct {
	Rows [][]macro `json:"rows"`
}

func validateLayout(l layout) error {
	if len(l.Rows) < 1 || len(l.Rows) > maxRows {
		return fmt.Errorf("needs 1-%d rows of key buttons", maxRows)
	}
	n := 0
	for _, row := range l.Rows {
		n += len(row)
	}
	if n > maxMacros {
		return fmt.Errorf("too many key buttons (max %d)", maxMacros)
	}
	for i, row := range l.Rows {
		for j, m := range row {
			if err := validateMacro(m); err != nil {
				return fmt.Errorf("row %d, button %d: %w", i+1, j+1, err)
			}
		}
	}
	return nil
}

func validateMacro(m macro) error {
	if utf8.RuneCountInString(m.Label) > maxLabelRunes {
		return errors.New("label too long")
	}
	if m.Mod != "" && m.Type != "modifier" {
		return errors.New("only a modifier button has a modifier")
	}
	switch m.Type {
	case "text":
		if m.Text == "" || utf8.RuneCountInString(m.Text) > maxTextRunes {
			return fmt.Errorf("text must be 1-%d characters", maxTextRunes)
		}
	case "keys":
		if len(m.Steps) < 1 || len(m.Steps) > maxSteps {
			return fmt.Errorf("needs 1-%d steps", maxSteps)
		}
		for j, s := range m.Steps {
			if !validKey(s.Key) {
				return fmt.Errorf("step %d: unknown key %q", j+1, s.Key)
			}
		}
	case "modifier", "keyboard":
		if len(m.Steps) > 0 || m.Text != "" || m.Enter {
			return fmt.Errorf("a %s button has no keys or text", m.Type)
		}
		if m.Type == "modifier" && !slices.Contains(modifierNames, m.Mod) {
			return fmt.Errorf("unknown modifier %q", m.Mod)
		}
	default:
		return fmt.Errorf("unknown type %q", m.Type)
	}
	return nil
}

// marshalLayout is the stored form of l; a missing row is stored as an empty one.
func marshalLayout(l layout) ([]byte, error) {
	rows := make([][]macro, len(l.Rows))
	for i, row := range l.Rows {
		rows[i] = row
		if rows[i] == nil {
			rows[i] = []macro{}
		}
	}
	data, err := json.MarshalIndent(layout{Rows: rows}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// macroStore keeps the button configuration (a layout) in a JSON file.
// Until the user saves for the first time, the built-in defaults are served.
type macroStore struct {
	mu       sync.Mutex
	path     string
	defaults []byte
}

func (s *macroStore) load() ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *macroStore) loadLocked() ([]byte, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s.defaults, nil
	}
	if err != nil {
		return nil, err
	}
	l, err := s.parse(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errBadMacros, err)
	}
	// Serve what was checked, not the file's own spelling of it.
	return marshalLayout(l)
}

// parse decodes and checks a stored file; people may edit it by hand. A file
// written before rows existed is a flat list of the buttons shown below a
// fixed key row. It becomes the default first row (the old fixed keys)
// followed by that list, so no button is lost. The file itself is rewritten
// by the next save.
func (s *macroStore) parse(data []byte) (layout, error) {
	var l layout
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		var old []macro
		if err := json.Unmarshal(data, &old); err != nil {
			return layout{}, err
		}
		if err := json.Unmarshal(s.defaults, &l); err != nil {
			return layout{}, err
		}
		l.Rows = [][]macro{l.Rows[0], old}
	} else if err := json.Unmarshal(data, &l); err != nil {
		return layout{}, err
	}
	return l, validateLayout(l)
}

// save stores l and returns its stored form. When ifMatch is not empty it
// must equal the ETag of the stored configuration, or errMacrosChanged is
// returned and nothing is written.
func (s *macroStore) save(l layout, ifMatch string) ([]byte, error) {
	data, err := marshalLayout(l)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ifMatch != "" {
		cur, err := s.loadLocked()
		if err != nil {
			return nil, err
		}
		// Proxies such as Cloudflare weaken ETags when they compress a
		// response, so a W/ prefix is ignored.
		if etag(cur) != strings.TrimPrefix(strings.TrimSpace(ifMatch), "W/") {
			return nil, errMacrosChanged
		}
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(s.path, data); err != nil {
		return nil, err
	}
	return data, nil
}

// writeFileAtomic replaces path with data. The temporary file gets a random
// name and is created exclusively with mode 0600, so a file or symlink that
// someone else placed in the directory is never written through.
func writeFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op after a successful rename
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
