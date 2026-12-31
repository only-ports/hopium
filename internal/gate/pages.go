package gate

import (
	"bytes"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/gateconfig"
)

// A profile has a page at a secret address of the site behind which an entry with a domain stands. An ordinary app
// takes its links from there again and again, a browser shows how to set up a phone. Everybody else sees the site.

//go:embed page
var pageFiles embed.FS

var pageTemplate = template.Must(template.ParseFS(pageFiles, "page/page.html"))

type pages struct {
	domain string
	lists  *lists
}

func (p pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, _ := strings.CutPrefix(r.URL.Path, "/")
	var found *gateconfig.List
	profile := ""
	for id, l := range *p.lists.now.Load() {
		if l.Page != "" && subtle.ConstantTimeCompare([]byte(l.Page), []byte(name)) == 1 {
			found, profile = &l, id
		}
	}
	if found == nil || r.Method != http.MethodGet && r.Method != http.MethodHead {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		// The same as the library shows by itself.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<!doctype html><html lang=\"en\"><meta charset=\"utf-8\"><title>Welcome</title><p>Nothing here yet.</html>\n")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex")
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		p.show(w, r, *found)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Profile-Title", "base64:"+base64.StdEncoding.EncodeToString([]byte(found.Title)))
	h.Set("Profile-Update-Interval", "6")
	if end := lastMoment(*found); !end.IsZero() {
		h.Set("Subscription-Userinfo", fmt.Sprintf("upload=0; download=0; total=0; expire=%d", end.Unix()))
	}
	links := usual(*found)
	if over := overOf(*found, time.Now()); over != "" {
		// An app keeps the old list when it gets an error, so the news is a server that does not work.
		links = []string{"vless://00000000-0000-4000-8000-000000000000@127.0.0.1:1?encryption=none&type=tcp#" + url.PathEscape(text(r, over, found.Until))}
	}
	if r.Method == http.MethodGet {
		p.lists.took(profile, gateconfig.ByPage, *found)
	}
	fmt.Fprintln(w, base64.StdEncoding.EncodeToString([]byte(strings.Join(links, "\n")+"\n")))
}

// usual are the links that ordinary apps understand. Some of them throw everything away because of one they do not know.
func usual(l gateconfig.List) []string {
	var out []string
	for _, s := range l.Servers {
		if strings.HasPrefix(s.Text, "vless://") {
			out = append(out, s.Text)
		}
	}
	return out
}

func lastMoment(l gateconfig.List) time.Time {
	day, err := time.Parse(time.DateOnly, l.Until)
	if err != nil {
		return time.Time{}
	}
	return day.AddDate(0, 0, 1)
}

// overOf tells why a profile does not work, or nothing.
func overOf(l gateconfig.List, now time.Time) string {
	if end := lastMoment(l); !end.IsZero() && !now.Before(end) {
		return "ended"
	}
	if l.Spent {
		return "spent"
	}
	return ""
}

var pageTexts = map[string]map[string]string{
	"en": {
		"ended": "Access has ended", "spent": "No traffic is left", "install": "Install one of the apps", "add": "Add your servers to it",
		"placebo": "Open in Placebo", "copy": "Or copy the address of this page into the app. It is only for you: whoever has it can connect.",
		"one": "The app will learn about changes by itself.", "android": "Android", "iphone": "iPhone",
	},
	"ru": {
		"ended": "Доступ закончился", "spent": "Трафик закончился", "install": "Установите одно из приложений", "add": "Добавьте в него свои серверы",
		"placebo": "Открыть в Placebo", "copy": "Или скопируйте в приложение адрес этой страницы. Он только для вас: с ним подключится любой.",
		"one": "Об изменениях приложение узнает само.", "android": "Android", "iphone": "iPhone",
	},
}

func languageOf(r *http.Request) string {
	first, _, _ := strings.Cut(r.Header.Get("Accept-Language"), ",")
	if strings.HasPrefix(strings.ToLower(first), "ru") {
		return "ru"
	}
	return "en"
}

func text(r *http.Request, key, date string) string {
	out := pageTexts[languageOf(r)][key]
	if key == "ended" && date != "" {
		out += " " + date
	}
	return out
}

func (p pages) show(w http.ResponseWriter, r *http.Request, l gateconfig.List) {
	language := languageOf(r)
	address := "https://" + p.domain + "/" + l.Page
	data := map[string]any{"Language": language, "T": pageTexts[language], "Title": l.Title, "Address": address, "Over": ""}
	if over := overOf(l, time.Now()); over != "" {
		data["Over"] = text(r, over, l.Until)
	}
	// Schemes of apps that the template would not trust by itself, the rest of them is escaped here.
	if len(usual(l)) > 0 {
		data["Happ"] = template.URL("happ://add/" + address)
		data["V2rayNG"] = template.URL("v2rayng://install-sub?url=" + url.QueryEscape(address) + "&name=" + url.QueryEscape(l.Title))
	}
	for _, s := range l.Servers {
		if strings.HasPrefix(s.Text, "placebo://") {
			data["Placebo"] = template.URL(s.Text)
			break
		}
	}
	var b bytes.Buffer
	if err := pageTemplate.Execute(&b, data); err != nil {
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	_, _ = b.WriteTo(w)
}
