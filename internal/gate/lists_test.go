package gate

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/placebo"

	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/gateconfig"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/module"
	"github.com/only-ports/hopium/modules"
)

type opener func(ctx context.Context, network, address string) (net.Conn, error)

// getList asks like an app does.
func getList(t *testing.T, open opener, secret []byte, path, host string) (int, Answer) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	c, err := open(ctx, "tcp", listAddress)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	r, _ := http.NewRequest(http.MethodGet, "http://"+host+path, nil)
	r.Header.Set("Authorization", "Bearer "+Proof(secret))
	if err := r.Write(c); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(c), r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var out Answer
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode, out
}

func example() gateconfig.Config {
	return gateconfig.Config{Lists: map[string]gateconfig.List{
		"anna": {ID: "anna@1", Title: "Anna", Servers: []gateconfig.Server{
			{ID: "one/a/home", Title: "Home AmneziaWG", Phones: []string{"file 1", "file 2", "file 3"}},
			{ID: "one/p/home", Title: "Home Placebo", Text: "link"}, {ID: "two/p/away", Title: "Away", Text: "other link"},
		}},
		"boris": {ID: "boris@1", Servers: []gateconfig.Server{{ID: "one/p/home", Text: "secret of boris"}}},
	}}
}

func texts(a Answer) string {
	var out []string
	for _, s := range a.Servers {
		out = append(out, s.Text)
	}
	return strings.Join(out, ", ")
}

func TestListByAmneziaWG(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	if err := s.gate.access(s.users("anna", "boris"), nil); err != nil {
		t.Fatal(err)
	}
	s.lists.set(example())
	s.lists.path = filepath.Join(t.TempDir(), "taken.json")
	s.run()
	secret := func(name string, phone int) []byte {
		text, _ := s.users(name)[phone-1].Settings["shared_key"].(string)
		b, err := base64.StdEncoding.DecodeString(text)
		if err != nil || len(b) != 32 {
			t.Fatal(err)
		}
		return b
	}
	second := s.phone("anna", 2)
	status, a := getList(t, second.DialContext, secret("anna", 2), "/list", listHost)
	if status != 200 || texts(a) != "file 2, link, other link" || a.This != "one/a/home" || a.Phone != 2 || a.ID != "anna@1" {
		t.Errorf("%d %+v", status, a)
	}
	// Not even its owner gets the file of another phone here, and a program behind the tunnel does not know the key.
	if status, a := getList(t, second.DialContext, secret("anna", 2), "/list?phone=3", listHost); status != 200 || a.Phone != 2 {
		t.Errorf("%d %+v", status, a)
	}
	for _, wrong := range [][]byte{nil, secret("anna", 1), secret("boris", 2)} {
		if status, _ := getList(t, second.DialContext, wrong, "/list", listHost); status != http.StatusForbidden {
			t.Error("a wrong proof:", status)
		}
	}
	// A page in a browser that has given its own name this address.
	if status, _ := getList(t, second.DialContext, secret("anna", 2), "/list", "evil.example"); status != http.StatusForbidden {
		t.Error("a foreign name:", status)
	}
	works(t, second, "anna") // everything else goes on as before
	// The panel finds out who has the present list, also after the gate has started anew.
	again := newLists(example(), s.lists.path)
	if x := again.taken["anna"]["2"]; len(again.taken) != 1 || len(again.taken["anna"]) != 1 || x.Mark != example().Lists["anna"].Mark() || time.Since(time.Unix(x.At, 0)) > time.Minute {
		t.Errorf("%+v", again.taken)
	}
	changed := example().Lists["anna"]
	changed.Page, changed.Spent = "x", true
	if changed.Mark() != example().Lists["anna"].Mark() {
		t.Error("an app does not see these")
	}
	if changed.Until = "2027-03-01"; changed.Mark() == example().Lists["anna"].Mark() {
		t.Error("an app has to see this")
	}
}

func TestListByPlacebo(t *testing.T) {
	t.Parallel()
	f, err := fleet.Parse("hopium.yaml", []byte(`version: 1
nodes:
  one: {address: 127.0.0.1, entries: {p: {protocol: placebo, port: 443}}}
routes:
  home: {places: [one], number: 1}
profiles:
  anna: {routes: [home], number: 1}
  carl: {routes: [home], number: 3}
`))
	if err != nil {
		t.Fatal(err)
	}
	mods, err := module.Load(modules.FS)
	if err != nil {
		t.Fatal(err)
	}
	e, err := mods.Bind(keys.Seed{7}, f.Nodes[0], f.Nodes[0].Entries[0])
	if err != nil {
		t.Fatal(err)
	}
	settings, err := e.Config()
	if err != nil {
		t.Fatal(err)
	}
	entry := gateconfig.Entry{ID: "p", Settings: settings}
	for _, p := range f.Profiles {
		users, err := e.Users(fleet.Use{Profile: p, Route: f.Routes[0]})
		if err != nil {
			t.Fatal(err)
		}
		entry.Users = append(entry.Users, gateconfig.User{Name: p.ID + "|home", Account: account("anna"), Settings: users[0]})
	}
	l := newLists(example(), "")
	started, err := newPlacebo(entry, gateconfig.Config{Xray: xrayStand(t)}, l)
	if err != nil {
		t.Fatal(err)
	}
	s := started.(*placeboServer)
	if err := s.access(entry.Users, nil); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.Serve(ln) }()
	defer s.Close()
	packets, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.ServeQUIC(packets) }()
	only := "tcp" // the network that lets a phone through
	phone := func(i int) (opener, []byte) {
		text, err := e.Link(fleet.Use{Profile: f.Profiles[i], Route: f.Routes[0]}, 0, "Home")
		if err != nil {
			t.Fatal(err)
		}
		link, err := placebo.ParseLink(text)
		if err != nil {
			t.Fatal(err)
		}
		link.Addresses = []string{ln.Addr().String()}
		link.QUIC = []string{packets.LocalAddr().String()}
		config, open := placebo.ClientFrom(link), only
		config.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			if network != open {
				return nil, errors.New("blocked")
			}
			return new(net.Dialer).DialContext(ctx, network, address)
		}
		c, err := placebo.NewClient(config)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c.DialContext, link.Key[:]
	}
	// echo sends a few pieces to a target behind Xray, which puts its own header in front of the answer.
	echo := func(open opener) {
		t.Helper()
		for _, network := range []string{"tcp", "udp"} {
			c, err := open(t.Context(), network, "192.0.2.1:7")
			if err != nil {
				t.Fatal(only, network, err)
			}
			_ = c.SetDeadline(time.Now().Add(10 * time.Second))
			for _, size := range []int{5, 1100, 900} {
				sent, got := bytes.Repeat([]byte{byte(size)}, size), make([]byte, size)
				if _, err := c.Write(sent); err != nil {
					t.Fatal(only, network, err)
				}
				if _, err := io.ReadFull(c, got); err != nil || !bytes.Equal(got, sent) {
					t.Errorf("%s inside of %s: %d bytes came back different, %v", network, only, size, err)
				}
			}
			c.Close()
		}
	}
	open, key := phone(0)
	echo(open)
	if status, a := getList(t, open, key, "/list", listHost); status != 200 || texts(a) != "link, other link" || a.This != "one/p/home" || a.Phone != 0 {
		t.Errorf("without a phone there are no files: %d %+v", status, a)
	}
	if status, a := getList(t, open, key, "/list?phone=3", listHost); status != 200 || texts(a) != "file 3, link, other link" || a.Phone != 3 {
		t.Errorf("%d %+v", status, a)
	}
	for _, path := range []string{"/list?phone=9", "/list?phone=-1"} {
		if _, a := getList(t, open, key, path, listHost); slices.ContainsFunc(a.Servers, func(s AnswerServer) bool { return strings.HasPrefix(s.Text, "file") }) {
			t.Error(path, a)
		}
	}
	other, otherKey := phone(1)
	if status, _ := getList(t, other, otherKey, "/list", listHost); status != http.StatusNotFound {
		t.Error("a profile without a list:", status)
	}
	if status, _ := getList(t, other, key, "/list", listHost); status != http.StatusForbidden {
		t.Error("the key of somebody else:", status)
	}
	c := example()
	c.Lists["anna"].Servers[1].Text = "new link"
	l.set(c)
	if _, a := getList(t, open, key, "/list", listHost); texts(a) != "new link, other link" {
		t.Error("the list is not renewed:", a)
	}
	only = "udp"
	if open, key = phone(0); true {
		if _, a := getList(t, open, key, "/list", listHost); texts(a) != "new link, other link" {
			t.Error("by HTTP/3:", a)
		}
		echo(open)
	}
}
