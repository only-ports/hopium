package panel

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/app"
)

// access tells a change that is written down and waits for a silent server from one that did not happen.
func (p *Panel) access(id string, err error, code string, values ...string) (api.Access, error) {
	list := problems(err)
	if err != nil && !slices.ContainsFunc(list, func(x api.Problem) bool { return x.Code == "access-waits" }) {
		return api.Access{}, err
	}
	p.note(code, values...)
	p.refresh()
	return api.Access{ID: id, Problems: list}, nil
}

// refresh forgets the plans that were made before people have changed, and looks at the servers again.
func (p *Panel) refresh() {
	p.mu.Lock()
	for server, look := range p.looks { // these plans were made before the change
		now := *look
		now.Plan = nil
		p.looks[server] = &now
	}
	p.mu.Unlock()
	p.work.Go(func() {
		ctx, cancel := longWork(context.Background())
		defer cancel()
		p.lookAround(ctx, "")
	})
}

func (p *Panel) addProfile(r *request, in api.NewProfile) (api.Access, error) {
	ctx, done := p.peopleWork(r.Context())
	defer done()
	name := strings.TrimSpace(in.Name)
	if r.key != nil && r.key.Group != "" {
		in.Group = r.key.Group
	}
	id, err := p.app().AddProfile(ctx, app.NewProfile{Name: name, Group: in.Group, Until: in.Until, Traffic: in.Traffic})
	return p.access(id, err, "profile-added", "name", name)
}

func (p *Panel) editProfile(r *request, in api.ProfileEdit) (api.Access, error) {
	ctx, done := p.peopleWork(r.Context())
	defer done()
	id := r.PathValue("id")
	if r.key != nil && r.key.Group != "" && (in.Group != nil || in.Routes != nil) {
		return api.Access{}, refuse(http.StatusForbidden, "key-weak")
	}
	name, code := p.profileName(id), "profile-changed"
	if in.Off != nil {
		code = map[bool]string{true: "profile-off", false: "profile-on"}[*in.Off]
	}
	err := p.app().EditProfile(ctx, id, app.ProfileEdit{Name: in.Name, Until: in.Until, Off: in.Off, Traffic: in.Traffic, Group: in.Group, Routes: in.Routes})
	out, err := p.access(id, err, code, "name", name)
	p.recount(ctx)
	return out, err
}

func (p *Panel) removeProfile(r *request, _ api.None) (api.Access, error) {
	ctx, done := p.peopleWork(r.Context())
	defer done()
	id := r.PathValue("id")
	name := p.profileName(id)
	return p.access(id, p.app().RemoveProfile(ctx, id), "profile-removed", "name", name)
}

func (p *Panel) replaceKeys(r *request, _ api.None) (api.Access, error) {
	ctx, done := p.peopleWork(r.Context())
	defer done()
	id := r.PathValue("id")
	return p.access(id, p.app().ReplaceKeys(ctx, id), "profile-replaced", "name", p.profileName(id))
}

// stores names one app for a phone. There are more, but a choice does not help somebody who knows none of them.
var stores = func() map[string][]api.Store {
	vless := []api.Store{
		{System: "android", App: "v2rayNG", URL: "https://github.com/2dust/v2rayNG/releases/latest"},
		{System: "iphone", App: "Happ", URL: "https://apps.apple.com/app/id6504287215"},
	}
	// Placebo is not in the stores yet, people pass its file on by hand.
	return map[string][]api.Store{"placebo": {{System: "android", App: "Placebo"}}, "vless": vless, "vless-xhttp": vless, "amneziawg": {
		{System: "android", App: "AmneziaWG", URL: "https://play.google.com/store/apps/details?id=org.amnezia.awg"},
		{System: "iphone", App: "AmneziaWG", URL: "https://apps.apple.com/app/id6478942365"},
	}}
}()

func (p *Panel) links(r *request, _ api.None) ([]api.Link, error) {
	ways, err := p.app().Ways(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	out := []api.Link{}
	for _, w := range ways {
		l := api.Link{Title: w.Title, Route: w.Route(), Server: w.Node.Title(), Port: w.Entry.Port, Protocol: w.Entry.Module.ID, File: w.File}
		if w.File == "" {
			if l.Text, err = w.Text(0); err != nil {
				return nil, err
			}
			if l.QR, err = picture(l.Text); err != nil {
				return nil, err
			}
		}
		for _, x := range stores[l.Protocol] {
			if x.URL != "" {
				if x.QR, err = picture(x.URL); err != nil {
					return nil, err
				}
			}
			l.Stores = append(l.Stores, x)
		}
		out = append(out, l)
	}
	return out, nil
}

func (p *Panel) phone(r *request, in api.Phone) (api.PhoneFile, error) {
	id := r.PathValue("id")
	text, err := p.app().GivePhone(id, in.File, in.Phone)
	if err != nil {
		return api.PhoneFile{}, err
	}
	p.note("phone-given", "name", p.profileName(id), "phone", strconv.Itoa(in.Phone))
	code, err := picture(text)
	return api.PhoneFile{Name: fmt.Sprintf("%s-%d.conf", in.File, in.Phone), Text: text + "\n", QR: code}, err
}

func (p *Panel) arrived(r *request, _ api.None) (api.Arrived, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	id := r.PathValue("id")
	used, err := p.app().Arrives(ctx, id)
	if used {
		err = p.store.UsedProfile(id, p.Now())
	}
	return api.Arrived{Used: used}, err
}

// page is the code of the address of a profile.
func (p *Panel) page(r *request, _ api.None) (api.QR, error) {
	pages, err := p.app().Pages()
	if err != nil {
		return api.QR{}, err
	}
	address := pages[r.PathValue("id")]
	if address == "" {
		return api.QR{}, refuse(http.StatusNotFound, "not-found")
	}
	code, err := picture(address)
	if err != nil {
		return api.QR{}, err
	}
	return *code, nil
}
