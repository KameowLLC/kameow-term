package app

import (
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
)

const (
	maxMacros     = 200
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
type buttonSchema struct {
	MaxButtons int      `json:"maxButtons"`
	MaxSteps   int      `json:"maxSteps"`
	MaxLabel   int      `json:"maxLabel"`
	MaxText    int      `json:"maxText"`
	KeyNames   []string `json:"keyNames"`
}

var schema = buttonSchema{
	MaxButtons: maxMacros,
	MaxSteps:   maxSteps,
	MaxLabel:   maxLabelRunes,
	MaxText:    maxTextRunes,
	KeyNames:   keyNames,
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

var errMacrosChanged = errors.New("macros changed since they were loaded")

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

// macro is one custom button: either a sequence of key presses ("keys") or a
// piece of text that is typed into the terminal ("text").
type macro struct {
	Label string    `json:"label"`
	Type  string    `json:"type"`
	Steps []keyStep `json:"steps,omitempty"`
	Text  string    `json:"text,omitempty"`
	Enter bool      `json:"enter,omitempty"`
}

func validateMacros(list []macro) error {
	if len(list) > maxMacros {
		return fmt.Errorf("too many macros (max %d)", maxMacros)
	}
	for i, m := range list {
		if utf8.RuneCountInString(m.Label) > maxLabelRunes {
			return fmt.Errorf("macro %d: label too long", i)
		}
		switch m.Type {
		case "text":
			if m.Text == "" || utf8.RuneCountInString(m.Text) > maxTextRunes {
				return fmt.Errorf("macro %d: text must be 1-%d characters", i, maxTextRunes)
			}
		case "keys":
			if len(m.Steps) < 1 || len(m.Steps) > maxSteps {
				return fmt.Errorf("macro %d: needs 1-%d steps", i, maxSteps)
			}
			for j, s := range m.Steps {
				if !validKey(s.Key) {
					return fmt.Errorf("macro %d step %d: unknown key %q", i, j, s.Key)
				}
			}
		default:
			return fmt.Errorf("macro %d: unknown type %q", i, m.Type)
		}
	}
	return nil
}

// macroStore keeps the button configuration in a JSON file. Until the user
// saves for the first time, the built-in defaults are served.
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
	return data, err
}

// save stores list and returns the new ETag. When ifMatch is not empty it
// must equal the ETag of the stored configuration, or errMacrosChanged is
// returned and nothing is written.
func (s *macroStore) save(list []macro, ifMatch string) (string, error) {
	if list == nil {
		list = []macro{}
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	if ifMatch != "" {
		cur, err := s.loadLocked()
		if err != nil {
			return "", err
		}
		// Proxies such as Cloudflare weaken ETags when they compress a
		// response, so a W/ prefix is ignored.
		if etag(cur) != strings.TrimPrefix(strings.TrimSpace(ifMatch), "W/") {
			return "", errMacrosChanged
		}
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return "", err
	}
	if err := writeFileAtomic(s.path, data); err != nil {
		return "", err
	}
	return etag(data), nil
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
