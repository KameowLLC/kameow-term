package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

// config is everything kameow-term needs to start, already validated.
// parseConfig is the only way to build one from user input; tests may also
// fill one in directly.
type config struct {
	addr           string
	macrosPath     string
	access         *accessVerifier // nil when Access verification is off
	allowedHosts   hostList        // extra names accepted in the Host header
	allowedClients ipList          // -allow-ip: peer addresses let in; empty allows any
	noAuth         bool            // -no-auth: no login token (loopback only)
	tokenPath      string          // file holding the login token
	token          string          // the login token, filled in by Run when needed
	showVersion    bool
	loginURL       bool // -login-url: print the sign-in URLs and exit
	// warnings are printed at startup; they describe a working but risky setup.
	warnings []string
}

// errUsage reports a flag syntax error. The flag package has already written
// the message and the usage text to the output.
var errUsage = errors.New("usage error")

// geteuid reports the effective user id; tests replace it.
var geteuid = os.Geteuid

// parseConfig applies the flags file, then parses the command line, so the
// command line wins, and enforces the startup policy: a loopback
// listen address unless -allow-remote, -access-team with -access-aud or
// neither, -no-auth only on loopback without Access verification or allowed
// hosts, and never as root. Usage and flag errors are written to out. -h returns flag.ErrHelp.
func parseConfig(fileFlags []fileFlag, args []string, out io.Writer) (config, error) {
	fs := flag.NewFlagSet("kameow-term", flag.ContinueOnError)
	fs.SetOutput(out)
	addr := fs.String("addr", "127.0.0.1:7681", "listen `address`")
	macros := fs.String("macros", defaultMacrosPath(), "`file` that stores the custom key buttons")
	allowRemote := fs.Bool("allow-remote", false, "allow a non-loopback listen address (traffic, including the login token, is then plain HTTP on the network)")
	accessTeam := fs.String("access-team", "", "Cloudflare Zero Trust team `name`; with -access-aud, every request must carry a valid Access JWT")
	accessAud := fs.String("access-aud", "", "Application Audience (AUD) `tag` of the Cloudflare Access application")
	hosts := hostList{}
	fs.Var(hosts, "allowed-host", "extra host `name`s accepted in the Host header, comma separated (for example the public hostname of a Cloudflare Tunnel); localhost and IP addresses are always accepted")
	clients := ipList{}
	fs.Var(&clients, "allow-ip", "only accept connections from these IP `addresses` or ranges, comma separated (for example 192.168.1.0/24,10.0.0.5); checked against the connecting address, never forwarded headers, and in addition to signing in")
	noAuth := fs.Bool("no-auth", false, "do not require the login token (loopback only, not with -allowed-host or behind a proxy; any local user or process can then open a shell)")
	loginURL := fs.Bool("login-url", false, "print the URLs that sign a browser in, creating the login token if needed, and exit")
	showVersion := fs.Bool("version", false, "print version and exit")
	fs.Usage = func() {
		fmt.Fprintf(out, "kameow-term %s - web terminal with customizable key buttons\n\nUsage: kameow-term [flags]\n\n", version)
		fs.PrintDefaults()
	}

	if err := applyFileFlags(fs, fileFlags); err != nil {
		return config{}, err
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return config{}, err
		}
		return config{}, errUsage
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return config{}, errUsage
	}
	cfg := config{
		addr:           *addr,
		macrosPath:     *macros,
		allowedHosts:   hosts,
		allowedClients: clients,
		noAuth:         *noAuth,
		tokenPath:      defaultTokenPath(),
		showVersion:    *showVersion,
		loginURL:       *loginURL,
	}
	if cfg.showVersion {
		return cfg, nil
	}
	// Every terminal session runs as this process's user; as root, whoever
	// signs in owns the machine.
	if geteuid() == 0 {
		return config{}, errors.New("refusing to run as root: every terminal session would be a root shell. " +
			"Run kameow-term as your normal user (for systemd: kameow-term@<user>)")
	}
	if !isLoopback(cfg.addr) && !*allowRemote {
		return config{}, fmt.Errorf("refusing to listen on %s: kameow-term serves plain HTTP, so the login token and "+
			"the terminal would cross the network unencrypted. Keep it on loopback behind an HTTPS proxy "+
			"(such as Cloudflare Tunnel and Access), or pass -allow-remote if you know what you are doing", cfg.addr)
	}
	if len(clients) > 0 && isLoopback(cfg.addr) {
		cfg.warnings = append(cfg.warnings, "-allow-ip cannot tell clients apart on a loopback -addr: every connection comes from this machine "+
			"(behind a local proxy such as cloudflared, the proxy is the client), and is refused unless the list has 127.0.0.1")
	}
	if cfg.noAuth && (*accessTeam != "" || *accessAud != "") {
		return config{}, errors.New("-no-auth cannot be combined with Access verification")
	}
	switch {
	case *accessTeam != "" && *accessAud != "":
		v, err := newAccessVerifier(*accessTeam, *accessAud)
		if err != nil {
			return config{}, err
		}
		cfg.access = v
	case *accessTeam != "" || *accessAud != "":
		return config{}, errors.New("-access-team and -access-aud must be given together")
	case cfg.noAuth:
		if !isLoopback(cfg.addr) {
			return config{}, errors.New("-no-auth is only allowed with a loopback -addr")
		}
		// A host name means a proxy in front: loopback is then no limit.
		if len(hosts) > 0 {
			return config{}, errors.New("-no-auth cannot be combined with -allowed-host: everyone who reaches that host name would get a shell. " +
				"Leave out -no-auth and sign in once (see -login-url), or use -access-team and -access-aud")
		}
		cfg.warnings = append(cfg.warnings, "authentication is off (-no-auth): any local user or process that can reach this port gets a shell")
	default:
		if len(hosts) == 0 {
			cfg.warnings = append(cfg.warnings, "only localhost and IP addresses are accepted in the Host header; behind a proxy, add its public hostname with -allowed-host")
		}
	}
	return cfg, nil
}

func defaultMacrosPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "macros.json"
	}
	return filepath.Join(dir, "kameow-term", "macros.json")
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// hostList collects -allowed-host values; each may hold several names
// separated by commas. Names are stored normalised (see normalizeHost).
type hostList map[string]bool

func (h hostList) String() string {
	names := make([]string, 0, len(h))
	for n := range h {
		names = append(names, n)
	}
	return strings.Join(names, ",")
}

func (h hostList) Set(v string) error {
	for _, name := range strings.Split(v, ",") {
		raw := strings.TrimSpace(name)
		if raw == "" {
			continue
		}
		if !hostRE.MatchString(raw) || strings.ContainsAny(raw, ":[]") {
			return fmt.Errorf("invalid host name %q (give a name such as term.example.com, without scheme or port)", raw)
		}
		h[normalizeHost(raw)] = true
	}
	return nil
}

// ipList collects -allow-ip values: IP addresses or CIDR ranges, each value
// possibly several separated by commas. A single address becomes a range
// holding only that address.
type ipList []netip.Prefix

func (l *ipList) String() string {
	if l == nil {
		return ""
	}
	parts := make([]string, len(*l))
	for i, p := range *l {
		parts[i] = p.String()
	}
	return strings.Join(parts, ",")
}

func (l *ipList) Set(v string) error {
	for _, item := range strings.Split(v, ",") {
		raw := strings.TrimSpace(item)
		if raw == "" {
			continue
		}
		var p netip.Prefix
		var err error
		if strings.Contains(raw, "/") {
			p, err = netip.ParsePrefix(raw)
		} else {
			var a netip.Addr
			a, err = netip.ParseAddr(raw)
			if err == nil && a.Zone() != "" {
				err = errors.New("zone not allowed")
			}
			if err == nil {
				p = netip.PrefixFrom(a, a.BitLen())
			}
		}
		if err != nil {
			return fmt.Errorf("invalid address or range %q (give an IP such as 10.0.0.5 or a range such as 192.168.1.0/24)", raw)
		}
		if p.Addr().Is4In6() && p.Bits() >= 96 {
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		*l = append(*l, p.Masked())
	}
	return nil
}

func defaultFlagsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "kameow-term", "flags")
}

// fileFlag is one line of the flags file.
type fileFlag struct {
	where    string // "path:line", for error messages
	name     string // without the leading dash(es)
	value    string
	hasValue bool
}

// readFlagsFile reads default flags, one per line: "-name value",
// "-name=value" or "-name" (bool flags). Values may contain spaces and may be
// wrapped in matching single or double quotes. Blank lines and lines
// starting with # are skipped; a UTF-8 byte order mark and CRLF line endings
// are accepted. A missing file is not an error. Services that cannot pass
// arguments, such as brew services, are configured this way.
func readFlagsFile(path string) ([]fileFlag, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	var flags []fileFlag
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		where := fmt.Sprintf("%s:%d", path, i+1)
		if !strings.HasPrefix(line, "-") {
			return nil, fmt.Errorf("%s: expected a flag such as -allowed-host term.example.com", where)
		}
		f := fileFlag{where: where}
		body := strings.TrimPrefix(strings.TrimPrefix(line, "-"), "-")
		eq := strings.IndexByte(body, '=')
		ws := strings.IndexAny(body, " \t")
		switch {
		case eq >= 0 && (ws < 0 || eq < ws):
			f.name, f.value, f.hasValue = body[:eq], body[eq+1:], true
		case ws >= 0:
			f.name, f.value, f.hasValue = body[:ws], strings.TrimSpace(body[ws:]), true
		default:
			f.name = body
		}
		if f.hasValue {
			f.value = unquote(f.value)
		}
		flags = append(flags, f)
	}
	return flags, nil
}

func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}

// applyFileFlags sets flags from the flags file on fs. A bool flag without
// a value means true.
func applyFileFlags(fs *flag.FlagSet, flags []fileFlag) error {
	for _, f := range flags {
		fl := fs.Lookup(f.name)
		if fl == nil {
			return fmt.Errorf("%s: unknown flag -%s", f.where, f.name)
		}
		value := f.value
		if !f.hasValue {
			if b, ok := fl.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
				value = "true"
			} else {
				return fmt.Errorf("%s: -%s needs a value", f.where, f.name)
			}
		}
		if err := fs.Set(f.name, value); err != nil {
			return fmt.Errorf("%s: -%s: %v", f.where, f.name, err)
		}
	}
	return nil
}
