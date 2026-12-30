package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
	"rsc.io/qr"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/demo"
	"github.com/only-ports/hopium/internal/login"
	"github.com/only-ports/hopium/internal/panel"
	"github.com/only-ports/hopium/internal/probe"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/programs"
	"github.com/only-ports/hopium/internal/store"
	"github.com/only-ports/hopium/web"
)

// usualListen is only this machine: the panel holds the keys of everything.
const usualListen = "localhost:8737"

// watchEvery is how often the panel looks at the servers and counts traffic.
const watchEvery = 5 * time.Minute

// terminal is what the commands about the panel need to know.
type terminal struct {
	dir, cache string
	listen     string
	self       string // how this program is called here, in Docker it is longer
}

func newTerminal(dir, cache, listen string) terminal {
	t := terminal{dir: dir, cache: cache, listen: listen, self: os.Getenv("HOPIUM_COMMAND")}
	if t.listen == "" {
		t.listen = os.Getenv("HOPIUM_LISTEN")
	}
	if t.listen == "" {
		t.listen = usualListen
	}
	if t.self == "" {
		t.self = "hopium"
	}
	return t
}

// command writes a command the way it has to be typed. Docker needs -it for the ones that ask something, and
// without it a folder has to be named unless it is the current one.
func (t terminal) command(name string, asks bool) string {
	self := t.self
	if asks {
		self = strings.Replace(self, "docker exec ", "docker exec -it ", 1)
	}
	here, _ := os.Getwd()
	if os.Getenv("HOPIUM_COMMAND") == "" && here != t.dir {
		name += " --dir " + word(t.dir)
	}
	return self + " " + name
}

func word(s string) string {
	if strings.ContainsAny(s, " '\"$&;()") {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return s
}

func (t terminal) serve(ctx context.Context, isDemo bool) error {
	pages := web.Pages()
	if pages == nil {
		return errors.New("this build has no pages, make one with ./build.sh")
	}
	o := panel.Options{Dir: t.dir, Cache: t.cache, Pages: pages, Say: web.Say, Version: programs.Version, Demo: isDemo, Log: log.New(os.Stderr, "", log.LstdFlags|log.LUTC)}
	if !isDemo {
		o.Prober = probe.Prober{Cache: t.cache, Pages: probe.Usual}
	}
	if isDemo {
		dir, err := os.MkdirTemp("", "hopium-demo-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		t.dir, o.Dir = dir, dir
		o.Prober = demo.Prober{}
		o.Adjust = func() func(*app.App) { return demo.New(time.Second).Use }()
	}
	o.Commands = api.Commands{Code: t.command("code", false), ResetCode: t.command("reset-code", true), ResetPassword: t.command("reset-password", true)}
	// The port comes first: a panel that is running already must not be disturbed.
	ln, err := net.Listen("tcp", t.listen)
	if errors.Is(err, syscall.EADDRINUSE) {
		return problem.New("listen-taken", "address", t.listen)
	}
	if err != nil {
		return err
	}
	defer ln.Close()
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return err
	}
	p, err := panel.New(o)
	if err != nil {
		return err
	}
	code, err := p.FirstCode()
	if err != nil {
		return errors.Join(err, p.Close())
	}
	t.greet(code, isDemo)
	s := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute, IdleTimeout: 2 * time.Minute, ErrorLog: o.Log}
	watching, enough := context.WithCancel(ctx)
	defer enough()
	go p.Watch(watching, watchEvery)
	stopped := make(chan error, 1)
	go func() { stopped <- s.Serve(ln) }()
	select {
	case err := <-stopped:
		return errors.Join(err, p.Close())
	case <-ctx.Done():
	}
	fmt.Println("Stopping. Work on servers comes to its end first.")
	soon, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = s.Shutdown(soon) // an open page may wait for a phone
	return errors.Join(s.Close(), p.Close())
}

func (t terminal) address() string {
	_, port, _ := net.SplitHostPort(t.listen)
	return "http://localhost:" + port
}

// greet tells where the panel is and how to become its owner.
func (t terminal) greet(code string, isDemo bool) {
	_, port, _ := net.SplitHostPort(t.listen)
	state := "It has no owner yet."
	if code == "" {
		state = ""
	}
	if isDemo {
		state = strings.TrimSpace("The servers are made up and everything is forgotten when it stops. " + state)
	}
	fmt.Println(strings.TrimSpace(fmt.Sprintf("Hopium %s is running. %s", programs.Version, state)))
	fmt.Println()
	fmt.Println("On this computer, open  " + t.address())
	if !isDemo {
		fmt.Printf("On a server, first run  ssh -N -o ExitOnForwardFailure=yes -L %s:127.0.0.1:%s %s\n", port, port, here())
		fmt.Println("                        on your own computer. It prints nothing, leave it open.")
		fmt.Println("                        Then open the same address there")
	}
	if code != "" {
		fmt.Println("One-time code           " + code)
		if !isDemo {
			fmt.Println("Show this again         " + t.command("code", false))
		}
	}
	fmt.Println()
}

// here is this machine for ssh, when somebody has come to it by a public address.
func here() string {
	if words := strings.Fields(os.Getenv("SSH_CONNECTION")); len(words) == 4 {
		if ip, err := netip.ParseAddr(words[2]); err == nil && ip.Unmap().IsGlobalUnicast() && !ip.Unmap().IsPrivate() {
			return "root@" + ip.Unmap().String()
		}
	}
	return "root@your-server"
}

// code shows the text of serve once more. Right after a start it waits for the panel.
func (t terminal) code(ctx context.Context) error {
	_, port, err := net.SplitHostPort(t.listen)
	if err != nil {
		return err
	}
	for end := time.Now().Add(30 * time.Second); ; {
		ask, cancel := context.WithTimeout(ctx, 2*time.Second)
		r, err := http.NewRequestWithContext(ask, http.MethodGet, "http://127.0.0.1:"+port+api.Prefix+"/session", nil)
		if err != nil {
			cancel()
			return err
		}
		r.Host = "localhost"
		resp, err := http.DefaultClient.Do(r)
		cancel()
		if err == nil {
			resp.Body.Close()
			break
		}
		if ctx.Err() != nil || time.Now().After(end) {
			hint := "hopium serve"
			if strings.HasPrefix(t.self, "docker exec ") {
				hint = "docker logs " + strings.Fields(t.self)[2]
			}
			return problem.New("panel-silent", "address", t.address(), "command", hint)
		}
		time.Sleep(300 * time.Millisecond)
	}
	s, err := store.Open(filepath.Join(t.dir, panel.Database))
	if err != nil {
		return err
	}
	defer s.Close()
	code, err := panel.FirstCode(t.dir, s)
	if err != nil {
		return err
	}
	t.greet(code, false)
	if code == "" {
		fmt.Println("It has an owner already, so there is no code. If the password is lost: " + t.command("reset-password", true))
	}
	return nil
}

// owner opens the database for a command that changes the login.
func (t terminal) owner() (*store.Store, *store.Owner, error) {
	path := filepath.Join(t.dir, panel.Database)
	if _, err := os.Stat(path); err != nil {
		return nil, nil, problem.New("no-owner")
	}
	s, err := store.Open(path)
	if err != nil {
		return nil, nil, err
	}
	o, err := s.Owner()
	if err == nil && o == nil {
		err = problem.New("no-owner")
	}
	if err != nil {
		return nil, nil, errors.Join(err, s.Close())
	}
	return s, o, nil
}

func (t terminal) resetPassword(in *bufio.Reader) error {
	s, _, err := t.owner()
	if err != nil {
		return err
	}
	defer s.Close()
	first, err := newSecret(in, fmt.Sprintf("New password, at least %d characters: ", login.LeastPassword))
	if err != nil {
		return err
	}
	if err := errors.Join(s.SetPassword(login.Hash(first), 0), s.Note(time.Now(), "password-reset", nil)); err != nil {
		return err
	}
	fmt.Println("Done. Everybody is logged out, log in with the new password.")
	return nil
}

// resetCode connects a new app with codes. The old one works until a code of the new one has fitted.
func (t terminal) resetCode(in *bufio.Reader) error {
	s, _, err := t.owner()
	if err != nil {
		return err
	}
	defer s.Close()
	key := login.NewSecret()
	c, err := qr.Encode(login.SecretLink(key), qr.L)
	if err != nil {
		return err
	}
	fmt.Print(app.Drawing(c))
	fmt.Println("Scan it with an app with codes, or type this key there: " + login.SecretText(key))
	for {
		fmt.Print("Code from the app: ")
		line, err := in.ReadString('\n')
		if err != nil {
			fmt.Println()
			return errors.New("nothing was changed, the old app still works")
		}
		if step, ok := login.Step(key, strings.TrimSpace(line), time.Now()); ok {
			if err := errors.Join(s.SetSecret(key, step), s.Note(time.Now(), "app-reset", nil)); err != nil {
				return err
			}
			fmt.Println("Done. Everybody is logged out, the old app does not work any more.")
			return nil
		}
		fmt.Println("It does not fit. Codes depend on the time, check the clocks of the phone and of this machine.")
	}
}

// newSecret asks for a new password twice.
func newSecret(in *bufio.Reader, question string) (string, error) {
	first, err := secret(in, question)
	if err != nil {
		return "", err
	}
	if !login.LongEnough(first) {
		return "", problem.New("password-short", "least", login.LeastPassword)
	}
	again, err := secret(in, "Again: ")
	if err != nil {
		return "", err
	}
	if first != again {
		return "", errors.New("the passwords are not the same")
	}
	return first, nil
}

// secret reads a line without showing it.
func secret(in *bufio.Reader, question string) (string, error) {
	fmt.Print(question)
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		line, err := in.ReadString('\n')
		return strings.TrimRight(line, "\r\n"), err
	}
	data, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	return string(data), err
}

// backup writes everything into one file. The database comes along when there is a panel in this folder.
func (t terminal) backup(a *app.App, path string) error {
	password, err := newSecret(a.In, "A password for this backup, without it nobody can open the file: ")
	if err != nil {
		return err
	}
	extra := map[string]string{}
	if _, err := os.Stat(filepath.Join(t.dir, panel.Database)); err == nil {
		s, err := store.Open(filepath.Join(t.dir, panel.Database))
		if err != nil {
			return err
		}
		defer s.Close()
		copied := filepath.Join(t.dir, ".backup.db")
		_ = os.Remove(copied)
		defer os.Remove(copied)
		if err := s.Copy(copied); err != nil {
			return err
		}
		extra[panel.Database] = copied
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := errors.Join(a.Backup(f, password, extra), f.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	fmt.Println("Everything is in " + path + ". Keep it on another machine.")
	return nil
}

func (t terminal) restore(a *app.App, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Println("Stop the panel first if it works in this folder.")
	password, err := secret(a.In, "Password of the backup: ")
	if err != nil {
		return err
	}
	was, err := a.Restore(f, password)
	if err != nil {
		return err
	}
	if was != "" {
		fmt.Println("What was here before is in " + filepath.Join(t.dir, was) + ".")
	}
	fmt.Println("Done. Look at how the servers differ from the backup: hopium plan")
	return nil
}
