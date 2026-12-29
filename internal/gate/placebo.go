package gate

import (
	"context"
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/only-ports/placebo"

	"github.com/only-ports/hopium/internal/gateconfig"
)

type placeboServer struct {
	*placebo.Server
	port     int
	xray     string
	accounts atomic.Pointer[map[string]string] // of the local Xray by the name of a profile
}

func newPlacebo(e gateconfig.Entry, xray string) (server, error) {
	name, _ := e.Settings["name"].(string)
	text, _ := e.Settings["certificate_key"].(string)
	der, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, errors.New("the key of the certificate is damaged")
	}
	any, err := x509.ParsePKCS8PrivateKey(der)
	key, ok := any.(*ecdsa.PrivateKey)
	if err != nil || !ok || name == "" {
		return nil, errors.New("a name and the key of a certificate are needed")
	}
	s := &placeboServer{port: e.Port, xray: xray}
	s.Server, err = placebo.NewServer(placebo.ServerConfig{
		TLS:  &tls.Config{GetCertificate: placebo.SelfSigned(key, name)},
		Dial: s.dial,
	})
	return s, err
}

func (s *placeboServer) dial(ctx context.Context, access, network, address string) (net.Conn, error) {
	account := (*s.accounts.Load())[access]
	if network == "udp" {
		c, err := dial(ctx, s.xray, account, overUDP, address)
		if err != nil {
			return nil, err
		}
		return datagrams{c}, nil
	}
	c, err := dial(ctx, s.xray, account, overTCP, address)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (s *placeboServer) access(users []gateconfig.User, ends map[string]time.Time) error {
	list, accounts := []placebo.Access{}, map[string]string{}
	for _, u := range users {
		text, _ := u.Settings["key"].(string)
		key, err := placebo.ParseKey(text)
		if err != nil {
			return fmt.Errorf("%s: %w", u.Name, err)
		}
		list = append(list, placebo.Access{Name: u.Name, Key: key, Until: ends[u.Name]})
		accounts[u.Name] = u.Account
	}
	// Whoever comes in with a new key needs an account already, and one that leaves breaks anyway.
	s.accounts.Store(&accounts)
	return s.SetAccess(list)
}

func (s *placeboServer) serve(ctx context.Context) error {
	ln, err := placebo.ListenTCP(ctx, fmt.Sprint(":", s.port))
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, func() { s.Close() })()
	if err := s.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
