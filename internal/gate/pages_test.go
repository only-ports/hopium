package gate

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/only-ports/hopium/internal/gateconfig"
)

func TestPages(t *testing.T) {
	list := gateconfig.List{ID: "anna", Title: "Anna \"<b>", Page: "secret", Servers: []gateconfig.Server{
		{Title: "a", Text: "placebo://key@host:443#a"}, {Title: "b", Text: "vless://id@host:443?x=1#b"}, {Title: "c", Phones: []string{"[Interface]"}}}}
	serve := func(change func(*gateconfig.List), path, accept string) *httptest.ResponseRecorder {
		l := list
		if change != nil {
			change(&l)
		}
		p := pages{"one.example.com", newLists(gateconfig.Config{Lists: map[string]gateconfig.List{"anna": l, "none": {ID: "none"}}}, "")}
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Accept", accept)
		r.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		return w
	}
	links := func(w *httptest.ResponseRecorder) string {
		data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(w.Body.String()))
		if err != nil {
			t.Error(err)
		}
		return string(data)
	}
	if got := links(serve(nil, "/secret", "*/*")); got != "vless://id@host:443?x=1#b\n" {
		t.Errorf("%q", got)
	}
	page := serve(nil, "/secret", "text/html,*/*").Body.String()
	for _, want := range []string{"placebo://key@host:443#a", "happ://add/https://one.example.com/secret", "https%3A%2F%2Fone.example.com%2Fsecret", "Anna &#34;&lt;b&gt;", `lang="ru"`} {
		if !strings.Contains(page, want) {
			t.Errorf("no %s in\n%s", want, page)
		}
	}
	if w := serve(nil, "/", "text/html"); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "Anna") {
		t.Error("a stranger sees something")
	}
	for _, path := range []string{"/secre", "/none", "/secret/"} {
		if w := serve(nil, path, "*/*"); w.Code != http.StatusNotFound {
			t.Error(path, w.Code)
		}
	}
	yesterday := time.Now().AddDate(0, 0, -2).Format(time.DateOnly)
	for name, change := range map[string]func(*gateconfig.List){"ended": func(l *gateconfig.List) { l.Until = yesterday }, "spent": func(l *gateconfig.List) { l.Spent = true }} {
		if got := links(serve(change, "/secret", "*/*")); strings.Contains(got, "host") || !strings.HasPrefix(got, "vless://") {
			t.Errorf("%s: %q", name, got)
		}
		if page := serve(change, "/secret", "text/html").Body.String(); strings.Contains(page, "://key") {
			t.Errorf("%s: the keys are on the page", name)
		}
	}
}
