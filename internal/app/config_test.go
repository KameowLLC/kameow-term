package app

import (
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// kameow-term refuses to start as root (TestRefusesToRunAsRoot). Every other
// test runs as an ordinary user whoever runs go test, such as root in a
// container.
func TestMain(m *testing.M) {
	geteuid = func() int { return 1000 }
	os.Exit(m.Run())
}

// flagsFrom writes content as a flags file and reads it back.
func flagsFrom(t *testing.T, content string) []fileFlag {
	t.Helper()
	path := filepath.Join(t.TempDir(), "flags")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	flags, err := readFlagsFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return flags
}

func TestFlagsFile(t *testing.T) {
	if flags, err := readFlagsFile(filepath.Join(t.TempDir(), "missing")); err != nil || flags != nil {
		t.Errorf("missing file = %v, %v; want nil, nil", flags, err)
	}

	// A file as people write it: BOM, CRLF, comments, both value forms,
	// spaces in values, quotes, and bool flags with and without a value.
	content := "\ufeff# Cloudflare Tunnel\r\n" +
		"-allowed-host term.example.com\r\n" +
		"\r\n" +
		"  --allowed-host=\"other.example\"  \r\n" +
		"-macros=/Users/me/Library/Application Support/kameow-term/m.json\r\n" +
		"-allow-remote true\r\n" +
		"-addr 0.0.0.0:9000\r\n" +
		"-version\r\n"
	cfg, err := parseConfig(flagsFrom(t, content), nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.macrosPath != "/Users/me/Library/Application Support/kameow-term/m.json" {
		t.Errorf("macrosPath = %q", cfg.macrosPath)
	}
	if !cfg.allowedHosts["term.example.com"] || !cfg.allowedHosts["other.example"] {
		t.Errorf("allowedHosts = %v", cfg.allowedHosts)
	}
	if cfg.addr != "0.0.0.0:9000" || !cfg.showVersion {
		t.Errorf("addr %q showVersion %v", cfg.addr, cfg.showVersion)
	}

	// A bool flag set to false in the file keeps the policy in force.
	if _, err := parseConfig(flagsFrom(t, "-allow-remote=false\n-addr 0.0.0.0:1\n"), nil, io.Discard); err == nil ||
		!strings.Contains(err.Error(), "refusing to listen") {
		t.Errorf("-allow-remote=false: err = %v", err)
	}

	// Errors name the file and line.
	for content, want := range map[string]string{
		"\n-nope 1\n":           ":2: unknown flag -nope",
		"-macros\n":             ":1: -macros needs a value",
		"-allow-remote maybe\n": ":1: -allow-remote",
	} {
		_, err := parseConfig(flagsFrom(t, content), nil, io.Discard)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want it to contain %q", content, err, want)
		}
	}
	path := filepath.Join(t.TempDir(), "flags")
	if err := os.WriteFile(path, []byte("access-team myteam\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readFlagsFile(path); err == nil || !strings.Contains(err.Error(), ":1:") {
		t.Errorf("a line without a leading dash: err = %v", err)
	}
}

func TestHostListRejectsPortsAndSchemes(t *testing.T) {
	for _, bad := range []string{"term.example.com:443", "https://term.example.com", "[::1]", "a b"} {
		if err := (hostList{}).Set(bad); err == nil {
			t.Errorf("Set(%q) should fail", bad)
		}
	}
	h := hostList{}
	if err := h.Set("Term.Example.com., other.example"); err != nil || !h["term.example.com"] || !h["other.example"] {
		t.Errorf("Set = %v, list %v", err, h)
	}
}

func TestParseConfigPolicy(t *testing.T) {
	cases := []struct {
		name    string
		file    string // flags file content
		args    []string
		wantErr string // substring; "" means success
		check   func(t *testing.T, c config)
	}{
		{name: "defaults", check: func(t *testing.T, c config) {
			if c.addr != "127.0.0.1:7681" || c.access != nil {
				t.Errorf("defaults: %+v", c)
			}
			if len(c.warnings) != 1 || c.noAuth || c.tokenPath == "" {
				t.Errorf("want only the Host warning and the login token on, got %q noAuth %v tokenPath %q", c.warnings, c.noAuth, c.tokenPath)
			}
		}},
		{name: "remote refused", args: []string{"-addr", "0.0.0.0:7681"}, wantErr: "refusing to listen"},
		{name: "empty host refused", args: []string{"-addr", ":7681"}, wantErr: "refusing to listen"},
		{name: "remote allowed", args: []string{"-addr", "0.0.0.0:7681", "-allow-remote"}},
		{name: "ipv6 loopback", args: []string{"-addr", "[::1]:7681"}},
		{name: "localhost", args: []string{"-addr", "localhost:7681"}},
		{name: "team without aud", args: []string{"-access-team", "myteam"}, wantErr: "together"},
		{name: "aud without team", args: []string{"-access-aud", "x"}, wantErr: "together"},
		{name: "bad team", args: []string{"-access-team", "My Team", "-access-aud", "x"}, wantErr: "invalid Access team"},
		{name: "access on", args: []string{"-access-team", "myteam", "-access-aud", "x"}, check: func(t *testing.T, c config) {
			if c.access == nil || c.access.issuer != "https://myteam.cloudflareaccess.com" {
				t.Errorf("access verifier not built: %+v", c.access)
			}
			if len(c.warnings) != 0 {
				t.Errorf("no warnings expected with Access on, got %q", c.warnings)
			}
		}},
		{name: "allowed host silences host warning", args: []string{"-allowed-host", "term.example.com"}, check: func(t *testing.T, c config) {
			if !c.allowedHosts["term.example.com"] || len(c.warnings) != 0 {
				t.Errorf("hosts %v, warnings %q", c.allowedHosts, c.warnings)
			}
		}},
		{name: "command line overrides file", file: "-macros /from/file\n", args: []string{"-macros", "/from/args"}, check: func(t *testing.T, c config) {
			if c.macrosPath != "/from/args" {
				t.Errorf("macrosPath %q", c.macrosPath)
			}
		}},
		{name: "file policy still enforced", file: "-addr 0.0.0.0:7681\n", wantErr: "refusing to listen"},
		{name: "no-auth on loopback", args: []string{"-no-auth"}, check: func(t *testing.T, c config) {
			if !c.noAuth || len(c.warnings) == 0 || !strings.Contains(c.warnings[0], "-no-auth") {
				t.Errorf("noAuth %v warnings %q", c.noAuth, c.warnings)
			}
		}},
		{name: "no-auth refused off loopback", args: []string{"-no-auth", "-addr", "0.0.0.0:1", "-allow-remote"}, wantErr: "loopback"},
		{name: "no-auth refused with Access", args: []string{"-no-auth", "-access-team", "t", "-access-aud", "x"}, wantErr: "cannot be combined"},
		{name: "no-auth refused with a public host name", args: []string{"-no-auth", "-allowed-host", "term.example.com"}, wantErr: "-allowed-host"},
		{name: "no-auth refused with a host name in the file", file: "-allowed-host term.example.com\n", args: []string{"-no-auth"}, wantErr: "-allowed-host"},
		{name: "positional argument", args: []string{"extra"}, wantErr: errUsage.Error()},
		{name: "unknown flag", args: []string{"-nope"}, wantErr: errUsage.Error()},
		{name: "version skips policy", args: []string{"-version", "-addr", "0.0.0.0:1"}, check: func(t *testing.T, c config) {
			if !c.showVersion {
				t.Error("showVersion not set")
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var file []fileFlag
			if c.file != "" {
				file = flagsFrom(t, c.file)
			}
			cfg, err := parseConfig(file, c.args, io.Discard)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.check != nil {
				c.check(t, cfg)
			}
		})
	}
}

func TestParseConfigHelp(t *testing.T) {
	var out strings.Builder
	if _, err := parseConfig(nil, []string{"-h"}, &out); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("err = %v, want flag.ErrHelp", err)
	}
	if !strings.Contains(out.String(), "-allowed-host") {
		t.Errorf("usage text missing flags:\n%s", out.String())
	}
}

// kameow-term has its own login token now; the remote refusal and the
// -allow-remote help must not claim otherwise.
func TestRemoteTextDoesNotDenyAuthentication(t *testing.T) {
	var help strings.Builder
	_, err := parseConfig(nil, []string{"-addr", "0.0.0.0:7681"}, &help)
	if err == nil {
		t.Fatal("non-loopback address accepted")
	}
	_, _ = parseConfig(nil, []string{"-h"}, &help)
	for _, text := range []string{err.Error(), help.String()} {
		if strings.Contains(strings.ToLower(text), "no built-in authentication") {
			t.Errorf("text still says there is no authentication: %q", text)
		}
	}
}

// A shell handed out by a root process owns the machine, so kameow-term
// refuses to start as root. -version still works.
func TestRefusesToRunAsRoot(t *testing.T) {
	orig := geteuid
	t.Cleanup(func() { geteuid = orig })
	geteuid = func() int { return 0 }

	for _, args := range [][]string{nil, {"-login-url"}, {"-no-auth"}, {"-access-team", "myteam", "-access-aud", "x"}} {
		if _, err := parseConfig(nil, args, io.Discard); err == nil || !strings.Contains(err.Error(), "root") {
			t.Errorf("%q as root: err = %v, want a refusal", args, err)
		}
	}
	if _, err := parseConfig(nil, []string{"-version"}, io.Discard); err != nil {
		t.Errorf("-version as root: %v", err)
	}

	geteuid = func() int { return 1000 }
	if _, err := parseConfig(nil, nil, io.Discard); err != nil {
		t.Errorf("as an ordinary user: %v", err)
	}
}
