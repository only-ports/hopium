package panel

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/login"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/store"
)

// What a key of a program may do. Every level includes the one before it.
const (
	levelLook   = "look"
	levelAccess = "access"
	levelAll    = "all"
)

const keyPrefix = "hopium_"

// accessCalls are for keys that hand out access. The ones that show links are here too: a link is a key itself.
var accessCalls = []string{
	"POST /profiles", "PATCH /profiles/{id}", "DELETE /profiles/{id}", "POST /profiles/{id}/replace", "GET /profiles/{id}/links",
	"GET /profiles/{id}/page", "POST /profiles/{id}/phones", "GET /profiles/{id}/arrived",
}

// humanCalls are never for a program: a stolen key must not take the panel over.
func isHuman(path string) bool {
	return strings.Contains(path, " /settings") || strings.Contains(path, " /keys") || strings.Contains(path, " /setup") || strings.Contains(path, " /log") ||
		path == "POST /servers/{id}/remove" || path == "GET /journal"
}

// allowed tells whether a key opens a call.
func allowed(k *store.Key, path string) bool {
	isAccess := slices.Contains(accessCalls, path)
	switch {
	case isHuman(path):
		return false
	case k.Group != "":
		return isAccess || path == "GET /state"
	case k.Level == levelAll:
		return true
	case isAccess:
		return k.Level == levelAccess
	}
	return strings.HasPrefix(path, "GET ")
}

// key finds the key that a request comes with, or nil.
func (p *Panel) key(r *http.Request) (*store.Key, error) {
	text, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "+keyPrefix)
	if !ok {
		return nil, nil
	}
	return p.store.Key(login.TokenHash(text), p.Now())
}

// mine refuses a profile of another group to a key that is for one group.
func (p *Panel) mine(r *request) error {
	id := r.PathValue("id")
	if r.key == nil || r.key.Group == "" || id == "" {
		return nil
	}
	f, _, err := p.app().Read()
	if err != nil {
		return err
	}
	if x := f.Profile(id); x == nil || x.Group != r.key.Group {
		return refuse(http.StatusNotFound, "not-found")
	}
	return nil
}

// only leaves what belongs to one group.
func only(s api.State, group string) api.State {
	out := api.State{Problems: s.Problems, Protocols: s.Protocols}
	for _, g := range s.Groups {
		if g.ID == group {
			out.Groups = append(out.Groups, g)
			for _, r := range s.Routes {
				if slices.Contains(g.Routes, r.ID) {
					out.Routes = append(out.Routes, api.Route{ID: r.ID, Name: r.Name, Off: r.Off})
				}
			}
		}
	}
	for _, x := range s.Profiles {
		if x.Group == group {
			out.Profiles = append(out.Profiles, x)
		}
	}
	return out
}

func (p *Panel) listKeys(*request, api.None) ([]api.ProgramKey, error) {
	list, err := p.store.Keys()
	out := []api.ProgramKey{}
	for _, k := range list {
		one := api.ProgramKey{ID: k.ID, Name: k.Name, Level: k.Level, Group: k.Group, Created: unix(k.Created), Seen: unix(k.Seen)}
		if !k.Until.IsZero() {
			one.Until = k.Until.UTC().AddDate(0, 0, -1).Format(time.DateOnly)
		}
		out = append(out, one)
	}
	return out, err
}

func (p *Panel) addKey(r *request, in api.NewKey) (api.Secret, error) {
	if err := p.again(r, in.Code); err != nil {
		return api.Secret{}, err
	}
	k := store.Key{Name: strings.TrimSpace(in.Name), Level: in.Level, Group: in.Group, Created: p.Now()}
	if k.Name == "" {
		return api.Secret{}, problem.New("name-needed")
	}
	if !slices.Contains([]string{levelLook, levelAccess, levelAll}, k.Level) || k.Group != "" && k.Level != levelAccess {
		return api.Secret{}, refuse(http.StatusBadRequest, "request-wrong", "detail", "level")
	}
	if in.Until != "" {
		day, err := time.Parse(time.DateOnly, in.Until)
		if err != nil {
			return api.Secret{}, problem.New("until-wrong", "text", in.Until)
		}
		k.Until = day.AddDate(0, 0, 1)
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	text := base64.RawURLEncoding.EncodeToString(b)
	if err := p.store.AddKey(login.TokenHash(text), k); err != nil {
		return api.Secret{}, err
	}
	p.event("key-added", "name", k.Name)
	return api.Secret{Secret: keyPrefix + text}, nil
}

func (p *Panel) removeKey(_ *request, in api.SessionID) (api.None, error) {
	err := p.store.DeleteKey(in.ID)
	if err == nil {
		p.note("key-removed")
	}
	return api.None{}, err
}
