// Command kameow-term serves a mobile-friendly web terminal with
// customizable on-screen key buttons. See internal/app.
package main

import (
	"os"

	"github.com/KameowLLC/kameow-term/internal/app"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(app.Run(version, os.Args[1:]))
}
