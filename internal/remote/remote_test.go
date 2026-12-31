package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/only-ports/hopium/internal/problem"
)

// socket is a file: a test opens no ports for SSH.
func socket(t *testing.T) net.Listener {
	t.Helper()
	dir, err := os.MkdirTemp("", "ssh") // t.TempDir is too long for a socket
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close(); os.RemoveAll(dir) })
	return ln
}

// server is an SSH server inside of the test. It answers every command with the command itself.
func server(t *testing.T, allowed ssh.PublicKey) (address, key string) {
	t.Helper()
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if string(k.Marshal()) != string(allowed.Marshal()) {
			return nil, os.ErrPermission
		}
		return nil, nil
	}}
	config.AddHostKey(signer)
	ln := socket(t)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(c, config)
		}
	}()
	return ln.Addr().String(), ssh.FingerprintSHA256(signer.PublicKey())
}

func serve(c net.Conn, config *ssh.ServerConfig) {
	conn, channels, requests, err := ssh.NewServerConn(c, config)
	if err != nil {
		return
	}
	defer conn.Close()
	go ssh.DiscardRequests(requests)
	for n := range channels {
		ch, requests, err := n.Accept()
		if err != nil {
			return
		}
		go func() {
			for r := range requests {
				_ = r.Reply(true, nil)
				var x struct{ Command string }
				if r.Type != "exec" || ssh.Unmarshal(r.Payload, &x) != nil {
					continue
				}
				status := struct{ Status uint32 }{}
				if strings.Contains(x.Command, "lost") {
					conn.Close()
					return
				}
				if strings.HasPrefix(x.Command, "fail") {
					status.Status = 3
					_, _ = io.WriteString(ch.Stderr(), "it is broken\n")
				}
				_, _ = io.WriteString(ch, x.Command+"\n")
				_, _ = io.Copy(ch, ch)
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(status))
				ch.Close()
			}
		}()
	}
}

func TestConnect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ssh_key")
	if err := NewKey(path); err != nil {
		t.Fatal(err)
	}
	if NewKey(path) == nil {
		t.Error("a key was overwritten")
	}
	key, err := ReadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	address, known := server(t, key.signer.PublicKey())

	_, err = connect(t.Context(), "unix", "One", "root@"+address, key, "")
	if problem.Code(err) != "host-key-new" || !strings.Contains(err.Error(), known) {
		t.Error(err)
	}
	if _, err = connect(t.Context(), "unix", "One", "root@"+address, key, "SHA256:other"); problem.Code(err) != "host-key-changed" {
		t.Error(err)
	}
	other := filepath.Join(t.TempDir(), "ssh_key")
	if err := NewKey(other); err != nil {
		t.Fatal(err)
	}
	stranger, _ := ReadKey(other)
	if _, err = connect(t.Context(), "unix", "One", "root@"+address, stranger, known); problem.Code(err) != "ssh-refused" || !strings.Contains(err.Error(), stranger.Public()) {
		t.Error(err)
	}

	m, err := connect(t.Context(), "unix", "One", "root@"+address, key, known)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if out, err := m.Run(t.Context(), "hello", strings.NewReader("more"), nil); out != "hello\nmore" || err != nil {
		t.Errorf("%q %v", out, err)
	}
	var said []string
	if _, err := m.Run(t.Context(), "one\ntwo", strings.NewReader("three\nno end"), func(line string) { said = append(said, line) }); err != nil || strings.Join(said, ",") != "one,two,three" {
		t.Errorf("%q %v", said, err)
	}
	if _, err := m.Run(t.Context(), "fail", nil, nil); problem.Code(err) != "node-command" || !strings.Contains(err.Error(), "it is broken") {
		t.Error(err)
	}
	if _, err := m.Run(t.Context(), "lost", nil, nil); problem.Code(err) != "ssh-lost" {
		t.Error(err)
	}

	user, err := connect(t.Context(), "unix", "One", "admin@"+address, key, known)
	if err != nil {
		t.Fatal(err)
	}
	defer user.Close()
	if out, err := user.Run(t.Context(), "it's", nil, nil); out != `sudo -n sh -c 'it'\''s'`+"\n" || err != nil {
		t.Errorf("%q %v", out, err)
	}
}

func TestSilent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ssh_key")
	if err := NewKey(path); err != nil {
		t.Fatal(err)
	}
	key, _ := ReadKey(path)
	ln := socket(t) // nobody accepts
	ctx, cancel := context.WithTimeout(t.Context(), 200e6)
	defer cancel()
	if _, err := connect(ctx, "unix", "One", "root@"+ln.Addr().String(), key, ""); problem.Code(err) != "ssh-unreachable" {
		t.Error(err)
	}
}
