package gate

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/gateconfig"
)

func write(t *testing.T, path string, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err == nil {
		err = os.WriteFile(path, data, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}

type obj = map[string]any

func paths(t *testing.T) Paths {
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	return Paths{Config: in("gate.json"), XrayConfig: in("xray.json"), XrayRun: in("run/xray.json"), Xray: in("xray"), API: in("api.sock"), State: in("state")}
}

func TestStartConfig(t *testing.T) {
	p := paths(t)
	now := time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC)
	xraySocket := filepath.Join(filepath.Dir(p.API), "x.sock")
	write(t, p.Config, gateconfig.Config{Xray: xraySocket, Ends: map[string]time.Time{
		"over|home": now, "still|home": now.Add(time.Second)}})
	users := []obj{{"id": "1", "email": "over|home"}, {"id": "2", "email": "still|home"}, {"id": "3", "email": "always|home"}}
	write(t, p.XrayConfig, obj{"dns": obj{"tag": "dns"}, "inbounds": []obj{
		{"tag": "api-in", "settings": obj{"port": 1}},
		{"tag": "entry:a", "settings": obj{"clients": users, "decryption": "none"}},
	}})
	if err := os.WriteFile(p.API, nil, 0o600); err != nil { // what a killed Xray leaves
		t.Fatal(err)
	}
	if err := StartConfig(p, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.API); err == nil {
		t.Error("the old socket is in the way")
	}
	x, err := readXray(p.XrayRun)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, u := range x.inbounds()[0].users() {
		names = append(names, u.name())
	}
	if !slices.Equal(names, []string{"still|home", "always|home"}) || x["dns"] == nil {
		t.Error(names, x)
	}
}

func TestReplace(t *testing.T) {
	was := gateconfig.Config{Xray: "a", Entries: []gateconfig.Entry{{ID: "one", Port: 1, Settings: obj{"protocol": "placebo"}}}}
	people := was
	people.Entries = []gateconfig.Entry{{ID: "one", Port: 1, Settings: obj{"protocol": "placebo"}, Users: []gateconfig.User{{Name: "x"}}}}
	people.Ends = map[string]time.Time{"x": time.Now()}
	if err := replace(nil, was, people); err != nil {
		t.Error("people need no restart:", err)
	}
	port := was
	port.Entries = []gateconfig.Entry{{ID: "one", Port: 2, Settings: obj{"protocol": "placebo"}}}
	if replace(nil, was, port) == nil {
		t.Error("another port can not come without a restart")
	}
}

func TestSame(t *testing.T) {
	u := user{"id": "1", "flow": "v", "email": "anna"}
	if !u.same(obj{"id": "1", "flow": "v", "encryption": "none"}) || u.same(obj{"id": "2", "flow": "v"}) || u.same(nil) {
		t.Error("the keys have to be compared")
	}
}

func TestVLESSHeader(t *testing.T) {
	const id = "00112233-4455-6677-8899-aabbccddeeff"
	head, err := vlessHeader(id, overTCP, "example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	if want := "\x00\x00\x11\x22\x33\x44\x55\x66\x77\x88\x99\xaa\xbb\xcc\xdd\xee\xff\x00\x01\x01\xbb\x02\x0bexample.com"; string(head) != want {
		t.Errorf("%q", head)
	}
	head, err = vlessHeader(id, overUDP, "[::ffff:192.0.2.1]:53")
	if err != nil || string(head[17:]) != "\x00\x02\x00\x35\x01\xc0\x00\x02\x01" {
		t.Errorf("%q %v", head, err)
	}
	for _, target := range []string{"v1.mux.cool:9527", "V1.MUX.COOL.:1", "no-port", ":80", "example.com:99999"} {
		if _, err := vlessHeader(id, overTCP, target); err == nil {
			t.Errorf("%s was accepted", target)
		}
	}
	if _, err := vlessHeader("12", overTCP, "example.com:1"); err == nil {
		t.Error("a short account was accepted")
	}
}

// Datagrams go through a stream and come out as they were.
func TestDatagrams(t *testing.T) {
	path := filepath.Join(os.TempDir(), "hopium-gate-test.sock") // t.TempDir is too long for a socket
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		b := make([]byte, 1000)
		n := 0
		for n < 17+1+1+2+1+4+2+5 { // the header and one datagram
			more, err := c.Read(b[n:])
			if err != nil {
				return
			}
			n += more
		}
		_, _ = c.Write(append([]byte{0, 2, 9, 9}, b[n-7:n]...)) // an answer with an addition to skip
	}()
	up, err := dial(t.Context(), path, "00112233-4455-6677-8899-aabbccddeeff", overUDP, "192.0.2.1:53")
	if err != nil {
		t.Fatal(err)
	}
	defer up.Close()
	_ = up.SetDeadline(time.Now().Add(5 * time.Second))
	d := datagrams{up}
	if n, err := d.Write([]byte("hello")); n != 5 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := d.Write(make([]byte, maxDatagram+1)); n != maxDatagram+1 || err != nil {
		t.Error("a datagram that is too long has to get lost without an error")
	}
	b := make([]byte, 100)
	if n, err := d.Read(b); err != nil || string(b[:n]) != "hello" {
		t.Errorf("%q %v", b[:n], err)
	}
}
