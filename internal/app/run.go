// Package app is kameow-term: a mobile-friendly web terminal with
// customizable on-screen key buttons. It is meant to sit behind an
// authenticating reverse proxy such as Cloudflare Access and therefore only
// listens on loopback by default. cmd/kameow-term is the executable.
package app

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

// version is shown by -version and in the usage text; Run sets it.
var version = "dev"

// Run starts kameow-term with the given command-line arguments (without the
// program name) and returns the process exit code. It returns only on a
// startup error or when the HTTP server stops.
func Run(ver string, args []string) int {
	version = ver
	flagsPath := defaultFlagsPath()
	fileFlags, err := readFlagsFile(flagsPath)
	if err != nil {
		log.Printf("reading flags file: %v", err)
		return 1
	}
	cfg, err := parseConfig(fileFlags, args, os.Stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case errors.Is(err, errUsage):
		return 2
	case err != nil:
		log.Print(err)
		return 1
	}
	if cfg.showVersion {
		fmt.Println("kameow-term", version)
		return 0
	}
	if cfg.access == nil && !cfg.noAuth {
		token, created, err := loadOrCreateToken(cfg.tokenPath)
		if err != nil {
			log.Print(err)
			return 1
		}
		cfg.token = token
		if created {
			log.Printf("created the login token in %s", cfg.tokenPath)
		}
	}
	if cfg.loginURL {
		switch {
		case cfg.access != nil:
			fmt.Println("Cloudflare Access verification is on; browsers sign in through Access, no login token is used.")
		case cfg.noAuth:
			fmt.Println("-no-auth is set; no login token is used.")
		default:
			for _, u := range loginURLs(cfg, cfg.token) {
				fmt.Println(u)
			}
		}
		return 0
	}

	for _, w := range cfg.warnings {
		log.Print("warning: " + w)
	}
	if cfg.access != nil {
		log.Printf("Cloudflare Access verification on (issuer %s)", cfg.access.issuer)
	}
	if len(fileFlags) > 0 {
		log.Printf("default flags read from %s", flagsPath)
	}
	if cfg.token != "" {
		// The token itself is never logged: logs are often readable by more
		// people than the token file.
		log.Printf("sign-in required; run `kameow-term -login-url` for the link (token in %s)", cfg.tokenPath)
	}

	httpSrv := newHTTPServer(cfg)
	log.Printf("kameow-term %s listening on http://%s (macros: %s)", version, cfg.addr, cfg.macrosPath)
	if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Print(err)
		return 1
	}
	return 0
}

// newHTTPServer builds the HTTP server with timeouts, so that a client that
// sends a request slowly or leaves a connection idle cannot hold it open: a
// request, body included, must arrive within ReadTimeout. A WebSocket
// connection replaces that deadline with its own ping/pong deadline once it
// is upgraded (see handleWS).
func newHTTPServer(cfg config) *http.Server {
	return &http.Server{
		Addr:              cfg.addr,
		Handler:           newServer(cfg).handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
}
