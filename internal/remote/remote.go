// Package remote runs commands on a node over SSH.
package remote

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/problem"
)

// Machine is what the panel needs from a node.
type Machine interface {
	// Run runs a command as root and returns what it has written. The error holds what went wrong. Said gets every line
	// as soon as it is there, it may be nil.
	Run(ctx context.Context, command string, stdin io.Reader, said func(line string)) (string, error)
	// DialContext connects from the node.
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
	Close() error
}

// NewKey writes a new SSH key to a file.
func NewKey(path string) error {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	block, err := ssh.MarshalPrivateKey(private, "")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(pem.Encode(f, block), f.Sync(), f.Close())
}

// Key is the SSH key of the panel.
type Key struct{ signer ssh.Signer }

// ReadKey reads the file made by NewKey.
func ReadKey(path string) (Key, error) {
	data, err := keys.ReadSecret(path)
	if err != nil {
		return Key{}, err
	}
	s, err := ssh.ParsePrivateKey(data)
	if err != nil {
		return Key{}, problem.New("secret-damaged", "path", path)
	}
	return Key{s}, nil
}

// Public returns the line for authorized_keys.
func (k Key) Public() string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k.signer.PublicKey()))) + " hopium"
}

type host struct {
	*ssh.Client
	name string
	sudo bool
}

// The kind of the host key must not depend on the versions of both sides, or its fingerprint would change.
var hostKeyKinds = []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}

const (
	connectTimeout = 15 * time.Second
	alive          = 15 * time.Second
)

// Connect opens a connection to user@host:port. Without a known fingerprint it returns the problem
// host-key-new with the fingerprint in the value "key" and sends nothing.
func Connect(ctx context.Context, name, target string, key Key, known string) (Machine, error) {
	return connect(ctx, "tcp", name, target, key, known)
}

func connect(ctx context.Context, network, name, target string, key Key, known string) (Machine, error) {
	user, address, _ := strings.Cut(target, "@")
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
	if err != nil {
		return nil, problem.New("ssh-unreachable", "node", name, "address", address, "detail", plain(err))
	}
	var keyProblem error
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	c, chans, reqs, err := ssh.NewClientConn(conn, address, &ssh.ClientConfig{
		User: user, Auth: []ssh.AuthMethod{ssh.PublicKeys(key.signer)}, HostKeyAlgorithms: hostKeyKinds,
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			got := ssh.FingerprintSHA256(k)
			switch known {
			case got:
				return nil
			case "":
				keyProblem = problem.New("host-key-new", "node", name, "key", got)
			default:
				keyProblem = problem.New("host-key-changed", "node", name, "key", got, "known", known)
			}
			return keyProblem
		},
	})
	stop()
	switch {
	case keyProblem != nil:
		conn.Close()
		return nil, keyProblem
	case err != nil && strings.Contains(err.Error(), "unable to authenticate"):
		conn.Close()
		return nil, problem.New("ssh-refused", "node", name, "user", user, "key", key.Public())
	case err != nil:
		conn.Close()
		return nil, problem.New("ssh-unreachable", "node", name, "address", address, "detail", plain(err))
	}
	h := &host{ssh.NewClient(c, chans, reqs), name, user != "root"}
	go h.keepAlive()
	return h, nil
}

// keepAlive notices a node that is gone, otherwise a command would wait for hours.
func (h *host) keepAlive() {
	for {
		time.Sleep(alive)
		answered := make(chan error, 1)
		go func() {
			_, _, err := h.SendRequest("keepalive@openssh.com", true, nil)
			answered <- err
		}()
		select {
		case err := <-answered:
			if err != nil {
				return
			}
		case <-time.After(2 * alive):
			h.Close()
			return
		}
	}
}

// lines is an output that tells every whole line at once.
type lines struct {
	all  bytes.Buffer // not embedded: its ReadFrom would go past Write
	said func(line string)
	told int
}

func (l *lines) Write(b []byte) (int, error) {
	n, err := l.all.Write(b)
	for l.said != nil {
		line, _, found := bytes.Cut(l.all.Bytes()[l.told:], []byte("\n"))
		if !found {
			break
		}
		l.told += len(line) + 1
		l.said(string(line))
	}
	return n, err
}

func (h *host) Run(ctx context.Context, command string, stdin io.Reader, said func(line string)) (string, error) {
	s, err := h.NewSession()
	if err != nil {
		return "", problem.New("ssh-lost", "node", h.name, "detail", plain(err))
	}
	defer s.Close()
	defer context.AfterFunc(ctx, func() { s.Close() })()
	out, errOut := lines{said: said}, bytes.Buffer{}
	s.Stdin, s.Stdout, s.Stderr = stdin, &out, &errOut
	if h.sudo {
		command = "sudo -n sh -c " + Quote(command)
	}
	err = s.Run(command)
	if err == nil {
		return out.all.String(), nil
	}
	complaint := strings.TrimSpace(errOut.String())
	if h.sudo && strings.HasPrefix(complaint, "sudo:") {
		return "", problem.New("ssh-no-root", "node", h.name)
	}
	var exit *ssh.ExitError
	if !errors.As(err, &exit) || ctx.Err() != nil {
		return "", problem.New("ssh-lost", "node", h.name, "detail", plain(err))
	}
	return out.all.String(), problem.New("node-command", "node", h.name, "detail", complaint)
}

// Quote makes a text one word for a shell.
func Quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func plain(err error) string {
	var op *net.OpError
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) || errors.As(err, &op) && op.Timeout() {
		return "no answer"
	}
	if errors.As(err, &op) && op.Err != nil {
		return op.Err.Error()
	}
	return err.Error()
}
