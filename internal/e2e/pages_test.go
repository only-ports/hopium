package e2e

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/app"
	"github.com/only-ports/hopium/internal/problem"
)

// A server with a domain gets a certificate by itself, and people one address with all their links.
func TestPages(t *testing.T) {
	w := setup(t)
	w.serve()
	a, ctx := w.app, t.Context()
	const domain = "one.example.com"
	leads := "203.0.113.200"
	a.Lookup = func(context.Context, string) ([]string, error) { return []string{leads}, nil }
	id, err := a.AddServer(ctx, app.NewServer{Name: "Warsaw", Address: nodes()[0], Entries: []app.NewEntry{
		{Protocol: "placebo", Port: 443}, {Protocol: "vless", Port: 8443, Fields: map[string]string{"site": site}}}})
	w.ok(err)
	w.give(app.NewProfile{Name: "Anna"})
	w.ok(a.Apply(ctx, ""))
	was := w.links("Anna")
	f, _, err := a.Read()
	w.ok(err)
	entry := f.Nodes[0].Entries[0].ID
	edit := app.EntryEdit{Fields: map[string]string{"domain": domain}}
	if err := a.EditEntry(ctx, id, entry, edit); problem.Code(err) != "domain-elsewhere" {
		t.Error(err)
	}
	leads = nodes()[0]
	w.ok(a.EditEntry(ctx, id, entry, edit))
	w.ok(a.Apply(ctx, ""))
	w.said()

	pages, err := a.Pages()
	w.ok(err)
	address := pages[f.Profiles[0].ID]
	if !strings.HasPrefix(address, "https://"+domain+"/") {
		t.Fatal(address)
	}
	var issuer string
	c := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, ForceAttemptHTTP2: true,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, VerifyConnection: func(s tls.ConnectionState) error {
			issuer = s.PeerCertificates[0].Issuer.CommonName
			return s.PeerCertificates[0].VerifyHostname(domain)
		}},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, nodes()[0]+":443")
		}}}
	for start := time.Now(); !strings.Contains(issuer, "Pebble"); time.Sleep(time.Second) {
		if time.Since(start) > 60*time.Second {
			t.Fatal("no certificate, it is still from ", issuer)
		}
		if resp, err := c.Get(address); err == nil {
			resp.Body.Close()
		}
	}
	resp, err := c.Get(address)
	w.ok(err)
	body, _ := io.ReadAll(resp.Body)
	links, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(string(body)))
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(string(links), was["vless"]) {
		t.Errorf("%d %s", resp.StatusCode, links)
	}
	w.works(w.open(strings.TrimSpace(string(links))), "the link from the page")
	w.works(w.open(was["placebo"]), "a link of Placebo from before the domain")
	w.works(w.open(w.links("Anna")["placebo"]), "a new link of Placebo")

	// The certificate stays when the gate starts again, and a removed person has no page.
	w.run("systemctl restart hopium-node-gate; sleep 1")
	issuer = ""
	if resp, err := c.Get(address); err != nil || !strings.Contains(issuer, "Pebble") {
		t.Error("the certificate is lost", err)
	} else {
		resp.Body.Close()
	}
	w.ok(a.RemoveProfile(ctx, "Anna"))
	if resp, err := c.Get(address); err != nil || resp.StatusCode != http.StatusNotFound {
		t.Error("the page of a removed profile", err)
	}
}
