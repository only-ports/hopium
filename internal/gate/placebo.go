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
	"sync/atomic"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/only-ports/placebo"

	"github.com/only-ports/hopium/internal/gateconfig"
)

type placeboServer struct {
	*placebo.Server
	id     string
	port   int
	shared *gateconfig.Shared // nil when the port belongs only to this entry
	http3  bool
	xray   string
	lists  *lists

	certificates *certificates // nil without a domain

	people atomic.Pointer[map[string]person] // by the name of a profile
}

type person struct {
	account string // of the local Xray
	key     placebo.Key
}

func newPlacebo(e gateconfig.Entry, c gateconfig.Config, l *lists) (server, error) {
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
	http3, _ := e.Settings["http3"].(bool)
	s := &placeboServer{id: e.ID, http3: http3, port: e.Port, shared: c.SharedAt(e.Port), xray: c.Xray, lists: l}
	config := placebo.ServerConfig{TLS: &tls.Config{GetCertificate: placebo.SelfSigned(key, name)}, Dial: s.dial}
	if domain, _ := e.Settings["domain"].(string); domain != "" {
		s.certificates = newCertificates(domain, key)
		config.TLS = &tls.Config{GetCertificate: s.certificates.get, NextProtos: []string{acme.ALPNProto}}
		config.Site = pages{domain, l}
	}
	s.Server, err = placebo.NewServer(config)
	return s, err
}

func (s *placeboServer) dial(ctx context.Context, access, network, address string) (net.Conn, error) {
	who := (*s.people.Load())[access]
	if network == "tcp" && address == listAddress {
		near, far := net.Pipe()
		go s.lists.answer(far, asked{entry: s.id, name: access, secret: who.key[:]})
		return near, nil
	}
	if network == "udp" {
		c, err := dial(ctx, s.xray, who.account, overUDP, address)
		if err != nil {
			return nil, err
		}
		return datagrams{c}, nil
	}
	c, err := dial(ctx, s.xray, who.account, overTCP, address)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (s *placeboServer) access(users []gateconfig.User, ends map[string]time.Time) error {
	list, people := []placebo.Access{}, map[string]person{}
	for _, u := range users {
		text, _ := u.Settings["key"].(string)
		key, err := placebo.ParseKey(text)
		if err != nil {
			return fmt.Errorf("%s: %w", u.Name, err)
		}
		list = append(list, placebo.Access{Name: u.Name, Key: key, Until: ends[u.Name]})
		people[u.Name] = person{u.Account, key}
	}
	// Whoever comes in with a new key needs an account already, and one that leaves breaks anyway.
	s.people.Store(&people)
	return s.SetAccess(list)
}

func (s *placeboServer) serve(ctx context.Context) error {
	ln, err := listen(ctx, s.port, s.shared)
	if err != nil {
		return err
	}
	errs := make(chan error, 2)
	if s.http3 {
		packets, err := net.ListenPacket("udp", fmt.Sprint(":", s.port))
		if err != nil {
			ln.Close()
			return err
		}
		go func() { errs <- s.ServeQUIC(packets) }()
	}
	defer s.Close()
	if s.certificates != nil {
		go s.certificates.keep(ctx)
	}
	go func() { errs <- s.Serve(ln) }()
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		return nil
	}
}
