package probe

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestGet(t *testing.T) {
	limit = 500 * time.Millisecond
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
		if r.URL.Path == "/stop" {
			_, _ = w.Write(make([]byte, n/2))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		_, _ = w.Write(make([]byte, n))
	}))
	defer s.Close()
	usual := (&net.Dialer{}).DialContext
	closed := func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("no answer") }
	hangs := func(ctx context.Context, _, _ string) (net.Conn, error) { <-ctx.Done(); return nil, ctx.Err() }
	for _, c := range []struct {
		name, path string
		by         dialer
		want       string
	}{{"works", "/", usual, Works}, {"stops", "/stop", usual, Freezes}, {"closed", "/", closed, Silent}, {"hangs", "/", hangs, Silent}} {
		if got := (Prober{Page: s.URL + c.path}).get(t.Context(), c.by, ""); got.State != c.want {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	if got := (Prober{Page: s.URL}).Look(t.Context(), "nothing"); got.State != Unknown {
		t.Error(got)
	}
}

func TestClient(t *testing.T) {
	if _, err := client("vless://id@203.0.113.1:443?type=xhttp&extra=%7B%7D&security=reality&sni=a&pbk=b&sid=c", "127.0.0.1:1080"); err != nil {
		t.Error(err)
	}
	if _, err := client("vless://id@203.0.113.1:443?type=ws", "127.0.0.1:1080"); err == nil {
		t.Error("an unknown transport")
	}
}
