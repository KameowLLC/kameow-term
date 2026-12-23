package web_test

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/KameowLLC/kameow-term/web"
)

// TestBundledFonts checks that the font files and family names in app.css
// match the files in vendor/ and the names in fonts.js. A mistake there would
// go unnoticed: the page would quietly use another font.
func TestBundledFonts(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		data, err := fs.ReadFile(web.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	css, script := read("app.css"), read("fonts.js")

	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`url\("/([^"]+)"\)`).FindAllStringSubmatch(css, -1) {
		used[m[1]] = true
		if data := read(m[1]); !strings.HasPrefix(data, "wOF2") {
			t.Errorf("%s is not a WOFF2 font", m[1])
		}
	}
	files, err := fs.Glob(web.FS, "vendor/*.woff2")
	if err != nil || len(files) == 0 {
		t.Fatalf("no bundled fonts: %v", err)
	}
	for _, f := range files {
		if !used[f] {
			t.Errorf("%s is not used in app.css", f)
		}
	}
	for _, m := range regexp.MustCompile(`@font-face \{ font-family:"([^"]+)"`).FindAllStringSubmatch(css, -1) {
		if !strings.Contains(script, "'"+m[1]+"'") {
			t.Errorf("fonts.js does not name the font family %q", m[1])
		}
	}
}
