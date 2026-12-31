package node

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/remote"
)

//go:embed files/apply.sh
var applyScript []byte

// /tmp may be small and lives in memory on some systems.
const unpackAndRun = `d=$(mktemp -d /var/tmp/hopium-node.XXXXXX) && tar -C "$d" -xzf - && bash "$d/apply.sh" "$d" || true`

// Apply carries a plan out. Either all of it works or the node stays as it was. Tell hears what is being done: upload with
// the bytes that are on their way, and then what the script on the node says.
func Apply(ctx context.Context, m remote.Machine, p *Plan, tell func(code string, values ...any)) error {
	data, err := p.bundle()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute) // a slow line and forty megabytes
	defer cancel()
	tell("upload", "sent", 0, "size", len(data))
	out, err := m.Run(ctx, unpackAndRun, &upload{Reader: bytes.NewReader(data), size: len(data), tell: tell}, func(line string) {
		if step, ok := strings.CutPrefix(line, "STEP "); ok {
			code, detail, _ := strings.Cut(step, " ")
			tell(code, "detail", strings.TrimSpace(detail))
		}
	})
	if err != nil {
		return err
	}
	return p.result(out)
}

// upload tells how much of the data has been taken.
type upload struct {
	*bytes.Reader
	size, told int
	tell       func(code string, values ...any)
}

func (u *upload) Read(b []byte) (int, error) {
	n, err := u.Reader.Read(b)
	if sent := u.size - u.Len(); n > 0 && (sent-u.told > u.size/50 || sent == u.size) {
		u.told = sent
		u.tell("upload", "sent", sent, "size", u.size)
	}
	return n, err
}

// WriteTo of the reader inside would hand over everything at once.
func (u *upload) WriteTo(w io.Writer) (int64, error) { return io.Copy(w, struct{ io.Reader }{u}) }

func (p *Plan) result(out string) error {
	_, last, found := strings.Cut("\n"+strings.TrimSpace(out), "\nRESULT ")
	code, detail, _ := strings.Cut(last, " ")
	detail = strings.TrimSpace(detail)
	switch {
	case !found:
		return problem.New("apply-unclear", "node", p.Name, "detail", out)
	case code == "applied" || code == "removed":
		return nil
	case code == "busy":
		return problem.New("node-busy", "node", p.Name)
	case code == "changed":
		return problem.New("node-changed", "node", p.Name, "path", detail)
	case code == "refused":
		return problem.New("config-refused", "node", p.Name, "detail", detail)
	case code == "returned":
		return problem.New("apply-returned", "node", p.Name, "detail", detail)
	}
	return problem.New("apply-unclear", "node", p.Name, "detail", last)
}

func (p *Plan) bundle() ([]byte, error) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	t := tar.NewWriter(z)
	add := func(name string, data []byte) error {
		if err := t.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(data)), Format: tar.FormatPAX}); err != nil {
			return err
		}
		_, err := t.Write(data)
		return err
	}
	var want, had, ports, restart strings.Builder
	for _, f := range p.want {
		fmt.Fprintf(&want, "%s %o %s\n", f.sum, f.mode, f.path)
		if p.had[f.path] == f.sum {
			continue
		}
		if err := add("files"+f.path, f.data); err != nil {
			return nil, err
		}
	}
	for _, path := range slices.Sorted(maps.Keys(p.had)) {
		fmt.Fprintln(&had, p.had[path], path)
	}
	for _, x := range p.port {
		fmt.Fprintln(&ports, x.Network, x.Port)
	}
	for _, u := range p.Restart {
		fmt.Fprintln(&restart, u)
	}
	for name, text := range map[string]string{"want": want.String(), "had": had.String(), "ports": ports.String(), "restart": restart.String(), "apply.sh": string(applyScript)} {
		if err := add(name, []byte(text)); err != nil {
			return nil, err
		}
	}
	if err := t.Close(); err != nil {
		return nil, err
	}
	err := z.Close()
	return b.Bytes(), err
}
