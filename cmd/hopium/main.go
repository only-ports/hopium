// Hopium runs your own proxy servers from one file, from the browser or from the terminal.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/programs"
)

const usage = `Hopium runs your own proxy servers from one file, hopium.yaml.

In the browser:
  hopium serve                         the panel at http://localhost:8737  [--listen ADDRESS:PORT] ($HOPIUM_LISTEN)
                                       [--demo to look around with made-up servers]
  hopium code                          its address and the one-time code of a new panel
  hopium reset-password                when the password is lost
  hopium reset-code                    turn codes off when the phone with them is lost

Start in the terminal:
  hopium init                          make hopium.yaml and the secrets in this folder
  hopium add server NAME ADDRESS       [--protocol PROTOCOL] [--site SITE] [--port PORT] [--ssh USER@HOST:PORT]
  hopium add profile NAME              give somebody access  [--until 2027-03-01] [--group GROUP] [--traffic "100 GB a month"]
  hopium apply [SERVER]                bring servers to what the file says

Every day:
  hopium link [PROFILE]                links for the app     [--qr] [--phone NUMBER] [--files FOLDER]
  hopium status [SERVER]               how servers are and who has access
  hopium plan [SERVER]                 what apply would do
  hopium check                         look for mistakes in the file
  hopium remove profile NAME           take access away
  hopium replace-keys PROFILE          a new link instead of a leaked one

Less often:
  hopium add entry SERVER PROTOCOL     vless-xhttp, vless, placebo or amneziawg  [--port PORT] [--set FIELD=VALUE]
  hopium remove entry SERVER ENTRY
  hopium remove server NAME            take Hopium off a server  [--gone when the machine is lost]
  hopium where ROUTE SITE              which rule fits a site and where it comes out
  hopium history                       what has changed in the file
  hopium back [VERSION]                make an older version the present one, without a name the last one that was applied
  hopium lists                         renew the lists of sites that come from the network
  hopium backup FILE                   everything in one encrypted file
  hopium restore FILE                  the same back into this folder
  hopium trust SERVER                  confirm the key of a server that was installed again
  hopium version

Everywhere:
  --dir FOLDER                         where hopium.yaml is, this folder by default ($HOPIUM_DIR)
  --yes                                do not ask
`

// errUsage means that the command was not understood.
var errUsage = errors.New("see: hopium help")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	switch {
	case err == nil:
	case errors.Is(err, flag.ErrHelp):
		fmt.Print(usage)
	case errors.Is(err, app.ErrNo):
		fmt.Println("Nothing was changed.")
		os.Exit(1)
	default:
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, errUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

// fields collects --set name=value.
type fields map[string]string

func (f fields) String() string { return "" }
func (f fields) Set(s string) error {
	name, value, ok := strings.Cut(s, "=")
	if !ok {
		return errors.New("it has to look like name=value")
	}
	f[name] = value
	return nil
}

func run(ctx context.Context, args []string) error {
	var x struct {
		dir, ssh, protocol, site, group, until, limit, files string
		port, phone                                          int
		yes, qr, gone, demo                                  bool
		listen                                               string
	}
	set := fields{}
	flags := flag.NewFlagSet("hopium", flag.ContinueOnError)
	flags.SetOutput(new(strings.Builder)) // the error says the same
	dir := os.Getenv("HOPIUM_DIR")
	if dir == "" {
		dir = "."
	}
	flags.StringVar(&x.dir, "dir", dir, "")
	flags.BoolVar(&x.yes, "yes", false, "")
	// Every command takes only its own options: one in a wrong place must not be ignored silently.
	own := map[string]func(){
		"add server": func() {
			flags.StringVar(&x.ssh, "ssh", "", "")
			flags.StringVar(&x.protocol, "protocol", "", "")
			flags.StringVar(&x.site, "site", "", "")
			flags.IntVar(&x.port, "port", 0, "")
		},
		"add profile": func() {
			flags.StringVar(&x.group, "group", "", "")
			flags.StringVar(&x.until, "until", "", "")
			flags.StringVar(&x.limit, "traffic", "", "")
		},
		"add entry": func() {
			flags.IntVar(&x.port, "port", 0, "")
			flags.Var(set, "set", "")
		},
		"serve": func() {
			flags.StringVar(&x.listen, "listen", "", "")
			flags.BoolVar(&x.demo, "demo", false, "")
		},
		"code":          func() { flags.StringVar(&x.listen, "listen", "", "") },
		"remove server": func() { flags.BoolVar(&x.gone, "gone", false, "") },
		"link": func() {
			flags.BoolVar(&x.qr, "qr", false, "")
			flags.IntVar(&x.phone, "phone", 0, "")
			flags.StringVar(&x.files, "files", "", "")
		},
	}

	command, args := name(args)
	if add := own[command]; add != nil {
		add()
	}
	// Options may stand before and after names.
	var names []string
	for {
		if err := flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return err
			}
			return fmt.Errorf("%w. %w", err, errUsage)
		}
		if flags.NArg() == 0 {
			break
		}
		names, args = append(names, flags.Arg(0)), flags.Args()[1:]
	}
	need := func(low, high int) error {
		if len(names) < low || len(names) > high {
			return fmt.Errorf("%q does not look like that, %w", "hopium "+command, errUsage)
		}
		for len(names) < high {
			names = append(names, "")
		}
		return nil
	}

	full, err := filepath.Abs(x.dir)
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	info, err := os.Stdin.Stat()
	a := &app.App{Dir: full, Cache: filepath.Join(cache, "hopium"), In: bufio.NewReader(os.Stdin), Out: os.Stdout,
		Ask: err == nil && info.Mode()&os.ModeCharDevice != 0, Yes: x.yes, Now: time.Now}

	t := newTerminal(full, a.Cache, x.listen)

	for _, c := range []struct {
		name      string
		low, high int
		run       func() error
	}{
		{"serve", 0, 0, func() error { return t.serve(ctx, x.demo) }},
		{"code", 0, 0, func() error { return t.code(ctx) }},
		{"reset-password", 0, 0, func() error { return t.resetPassword(a.In) }},
		{"reset-code", 0, 0, func() error { return t.resetCode() }},
		{"init", 0, 0, a.Init},
		{"check", 0, 0, a.Check},
		{"plan", 0, 1, func() error { return a.Plan(ctx, names[0]) }},
		{"apply", 0, 1, func() error { return a.Apply(ctx, names[0]) }},
		{"status", 0, 1, func() error { return a.Status(ctx, names[0]) }},
		{"link", 0, 1, func() error { return a.Link(names[0], app.Show{Code: x.qr, Phone: x.phone, Folder: x.files}) }},
		{"trust", 1, 1, func() error { return a.Trust(ctx, names[0]) }},
		{"replace-keys", 1, 1, func() error { return a.ReplaceKeys(ctx, names[0]) }},
		{"add server", 2, 2, func() error {
			entry := app.NewEntry{Protocol: x.protocol, Port: x.port, Fields: map[string]string{}}
			if x.site != "" {
				entry.Fields["site"] = x.site
			}
			_, err := a.AddServer(ctx, app.NewServer{Name: names[0], Address: names[1], SSH: x.ssh, Entries: []app.NewEntry{entry}})
			return err
		}},
		{"add profile", 1, 1, func() error {
			_, err := a.AddProfile(ctx, app.NewProfile{Name: names[0], Group: x.group, Until: x.until, Traffic: x.limit})
			return err
		}},
		{"add entry", 2, 2, func() error {
			return a.AddEntry(ctx, app.NewEntry{Server: names[0], Protocol: names[1], Port: x.port, Fields: set})
		}},
		{"remove server", 1, 1, func() error { return a.RemoveServer(ctx, names[0], x.gone) }},
		{"remove profile", 1, 1, func() error { return a.RemoveProfile(ctx, names[0]) }},
		{"remove entry", 2, 2, func() error { return a.RemoveEntry(names[0], names[1]) }},
		{"where", 2, 2, func() error { return a.PrintWhere(ctx, names[0], names[1]) }},
		{"history", 0, 0, a.PrintVersions},
		{"back", 0, 1, func() error { return a.PrintGoBack(names[0]) }},
		{"lists", 0, 0, func() error { return a.PrintLists(ctx) }},
		{"backup", 1, 1, func() error { return t.backup(a, names[0]) }},
		{"restore", 1, 1, func() error { return t.restore(a, names[0]) }},
		{"version", 0, 0, func() error {
			fmt.Printf("hopium %s, Xray %s\n", programs.Version, programs.XrayVersion)
			return nil
		}},
	} {
		if c.name == command {
			if err := need(c.low, c.high); err != nil {
				return err
			}
			return c.run()
		}
	}
	if command == "" || command == "help" {
		return flag.ErrHelp
	}
	return fmt.Errorf("there is no command %q, %w", command, errUsage)
}

// name takes the command off the arguments: one word or two.
func name(args []string) (string, []string) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", args
	}
	if (args[0] == "add" || args[0] == "remove") && len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		return args[0] + " " + args[1], args[2:]
	}
	return args[0], args[1:]
}
