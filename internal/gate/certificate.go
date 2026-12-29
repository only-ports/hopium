package gate

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/only-ports/placebo"
)

// certificates gives an entry with a domain the certificate of a usual site. The key stays the one of the entry, so
// links that know its pin work with any certificate, and until the first one has come there is a self-signed one.
type certificates struct {
	domain    string
	key       crypto.Signer
	folder    string // to keep them in, or empty
	directory string // of the authority

	mu       sync.Mutex
	now      *tls.Certificate
	proof    *tls.Certificate // for the authority, while it looks
	fallback func(*tls.ClientHelloInfo) (*tls.Certificate, error)
}

const (
	renewBefore = 30 * 24 * time.Hour
	// The authority refuses for an hour after five failures.
	leastPause = 15 * time.Minute
	mostPause  = 6 * time.Hour
)

func newCertificates(domain string, key crypto.Signer) *certificates {
	c := &certificates{domain: domain, key: key, folder: os.Getenv("STATE_DIRECTORY"), directory: os.Getenv("HOPIUM_ACME"), fallback: placebo.SelfSigned(key, domain)}
	if c.directory == "" {
		c.directory = acme.LetsEncryptURL
	}
	if c.folder != "" {
		if data, err := os.ReadFile(c.path()); err == nil {
			c.now, _ = c.parse(data)
		}
	}
	return c
}

func (c *certificates) path() string { return filepath.Join(c.folder, c.domain+".crt") }

// parse takes a certificate only when it is for this domain and this key.
func (c *certificates) parse(data []byte) (*tls.Certificate, error) {
	out := &tls.Certificate{PrivateKey: c.key}
	for block, rest := pem.Decode(data); block != nil; block, rest = pem.Decode(rest) {
		out.Certificate = append(out.Certificate, block.Bytes)
	}
	if len(out.Certificate) == 0 {
		return nil, errors.New("there is no certificate")
	}
	leaf, err := x509.ParseCertificate(out.Certificate[0])
	if err != nil {
		return nil, err
	}
	if key, ok := leaf.PublicKey.(*ecdsa.PublicKey); !ok || !key.Equal(c.key.Public()) {
		return nil, errors.New("the certificate belongs to another key")
	}
	out.Leaf = leaf
	return out, leaf.VerifyHostname(c.domain)
}

func (c *certificates) get(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	c.mu.Lock()
	now, proof := c.now, c.proof
	c.mu.Unlock()
	if len(hello.SupportedProtos) == 1 && hello.SupportedProtos[0] == acme.ALPNProto && proof != nil {
		return proof, nil
	}
	if now != nil && time.Now().Before(now.Leaf.NotAfter) {
		return now, nil
	}
	return c.fallback(hello)
}

func (c *certificates) left() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.now == nil {
		return 0
	}
	return time.Until(c.now.Leaf.NotAfter)
}

// keep gets a certificate and renews it in time until the context ends.
func (c *certificates) keep(ctx context.Context) {
	pause := leastPause
	for wait := c.left() - renewBefore; ; {
		select {
		case <-ctx.Done():
			return
		case <-time.After(max(wait, 0)):
		}
		if err := c.ask(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("no certificate for %s: %v", c.domain, err)
			wait, pause = pause, min(2*pause, mostPause)
			continue
		}
		log.Println("a new certificate for", c.domain)
		wait, pause = c.left()-renewBefore, leastPause
	}
}

func (c *certificates) account() (crypto.Signer, error) {
	path := filepath.Join(c.folder, "account.pem")
	if data, err := os.ReadFile(path); err == nil && c.folder != "" {
		if block, _ := pem.Decode(data); block != nil {
			if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
				return key, nil
			}
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil || c.folder == "" {
		return key, err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return key, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600)
}

// ask gets a certificate. The authority looks at port 443 of the domain, where this gate answers itself.
func (c *certificates) ask(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	key, err := c.account()
	if err != nil {
		return err
	}
	client := &acme.Client{Key: key, DirectoryURL: c.directory, UserAgent: "hopium"}
	if _, err := client.Register(ctx, &acme.Account{}, acme.AcceptTOS); err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
		return err
	}
	order, err := client.AuthorizeOrder(ctx, acme.DomainIDs(c.domain))
	if err != nil {
		return err
	}
	for _, url := range order.AuthzURLs {
		if err := c.prove(ctx, client, url); err != nil {
			return err
		}
	}
	where := order.URI
	if order, err = client.WaitOrder(ctx, where); err != nil {
		return err
	}
	request, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: []string{c.domain}}, c.key)
	if err != nil {
		return err
	}
	chain, _, err := client.CreateOrderCert(ctx, order.FinalizeURL, request, true)
	if err != nil {
		// Some authorities need a while and do not say where to look then. The order is where it was.
		done, late := client.WaitOrder(ctx, where)
		if late != nil || done.CertURL == "" {
			return err
		}
		if chain, err = client.FetchCert(ctx, done.CertURL, true); err != nil {
			return err
		}
	}
	var data []byte
	for _, der := range chain {
		data = append(data, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	fresh, err := c.parse(data)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.now = fresh
	c.mu.Unlock()
	if c.folder == "" {
		return nil
	}
	return os.WriteFile(c.path(), data, 0o600)
}

func (c *certificates) prove(ctx context.Context, client *acme.Client, url string) error {
	about, err := client.GetAuthorization(ctx, url)
	if err != nil || about.Status == acme.StatusValid {
		return err
	}
	for _, x := range about.Challenges {
		if x.Type != "tls-alpn-01" {
			continue
		}
		proof, err := client.TLSALPN01ChallengeCert(x.Token, c.domain)
		if err != nil {
			return err
		}
		c.mu.Lock()
		c.proof = &proof
		c.mu.Unlock()
		defer func() {
			c.mu.Lock()
			c.proof = nil
			c.mu.Unlock()
		}()
		if _, err := client.Accept(ctx, x); err != nil {
			return err
		}
		_, err = client.WaitAuthorization(ctx, about.URI)
		return err
	}
	return fmt.Errorf("the authority offers no way to prove %s", c.domain)
}
