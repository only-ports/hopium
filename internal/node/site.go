package node

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"time"

	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/remote"
)

// siteLimit is the buffer REALITY keeps for the answer of the site it stands behind. It breaks the
// connections of its own clients when a record is larger.
const siteLimit = 8192

// Sites are suggested for an entry behind a foreign site. The most famous names are not here: some networks
// know where those live and cut a connection that goes under such a name to another place. Each of these also
// answers a request that names a port the same way as one without it, as a stranger asks on a port other than 443.
var Sites = []string{
	"www.siemens.com", "www.garmin.com", "www.kingston.com", "www.netgear.com",
	"www.synology.com", "www.qnap.com", "www.libreoffice.org", "www.postgresql.org",
}

// NamePasses tells if the network between here and an entry lets the name of its site through. The answer is
// also yes when the port does not open at all, that is another trouble.
func NamePasses(ctx context.Context, dial func(ctx context.Context, network, address string) (net.Conn, error), address, site string) bool {
	for range 2 {
		passes := func() bool {
			ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
			defer cancel()
			conn, err := dial(ctx, "tcp", address)
			if err != nil {
				return true
			}
			defer conn.Close()
			err = tls.Client(conn, &tls.Config{ServerName: site, NextProtos: []string{"h2", "http/1.1"}, InsecureSkipVerify: true}).HandshakeContext(ctx)
			return err == nil
		}()
		if passes {
			return true
		}
	}
	return false
}

// CheckSite opens a site from the node, the way REALITY does, and tells why it can not be used. Nobody would
// see it otherwise: Xray starts fine and only the clients fail.
func CheckSite(ctx context.Context, m remote.Machine, site string) error {
	var err error
	for range 3 { // a lost connection says nothing about the site
		if err = openSite(ctx, m, site); err == nil || problem.Code(err) != "site-silent" || ctx.Err() != nil {
			break
		}
	}
	return err
}

func openSite(ctx context.Context, m remote.Machine, site string) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	conn, err := m.DialContext(ctx, "tcp", net.JoinHostPort(site, "443"))
	if err != nil {
		return problem.New("site-silent", "site", site, "detail", err)
	}
	defer conn.Close()
	return siteFits(ctx, conn, site)
}

func siteFits(ctx context.Context, conn net.Conn, site string) error {
	seen := &recorded{Conn: conn}
	// Whose certificate it is does not matter here, only how the answer looks.
	t := tls.Client(seen, &tls.Config{ServerName: site, NextProtos: []string{"h2", "http/1.1"}, InsecureSkipVerify: true})
	if err := t.HandshakeContext(ctx); errors.Is(err, context.DeadlineExceeded) {
		return problem.New("site-silent", "site", site, "detail", "no answer")
	} else if err != nil {
		return problem.New("site-silent", "site", site, "detail", err)
	}
	if t.ConnectionState().Version != tls.VersionTLS13 {
		return problem.New("site-old-tls", "site", site)
	}
	// Hello, change cipher spec, extensions, certificate, its proof, finished.
	total := 0
	for i, rest := 0, seen.data; i < 6 && len(rest) >= 5; i++ {
		n := 5 + int(rest[3])<<8 + int(rest[4])
		total += n
		rest = rest[min(n, len(rest)):]
	}
	if total > siteLimit {
		return problem.New("site-long", "site", site, "size", total, "limit", siteLimit)
	}
	return nil
}

// recorded keeps what was read.
type recorded struct {
	net.Conn
	data []byte
}

func (r *recorded) Read(p []byte) (int, error) {
	n, err := r.Conn.Read(p)
	r.data = append(r.data, p[:n]...)
	return n, err
}
