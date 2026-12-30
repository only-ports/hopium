package panel

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strconv"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/problem"
	"github.com/only-ports/hopium/internal/store"
)

// request is one call of the API.
type request struct {
	*http.Request
	w       http.ResponseWriter
	session *store.Session // nil before the login
	key     *store.Key     // of a program, instead of a login

	isFromProxy bool // the login was checked in front of the panel, the session is an empty one then
}

// Who may make a call.
type access int

const (
	anybody access = iota
	owner
)

type call struct {
	in, out reflect.Type
	serve   http.HandlerFunc
}

// refusal is an answer with its own status.
type refusal struct {
	status int
	api.Failure
}

func (r *refusal) Error() string { return "refused" }

func refuse(status int, code string, values ...any) error {
	return &refusal{status, api.Failure{Problems: []api.Problem{toProblem(problem.New(code, values...))}}}
}

func on[In, Out any](p *Panel, path string, who access, f func(r *request, in In) (Out, error)) {
	p.calls[path] = call{reflect.TypeFor[In](), reflect.TypeFor[Out](), func(w http.ResponseWriter, hr *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if path != restorePath {
			p.whole.RLock()
			defer p.whole.RUnlock()
		}
		r := &request{Request: hr, w: w}
		var in In
		out, err := func() (out Out, err error) {
			if r.isFromProxy = p.fromProxy(hr); r.isFromProxy {
				r.session = &store.Session{}
			} else if r.session, err = p.session(hr); err != nil {
				return out, err
			}
			if r.session == nil && who == owner {
				if r.key, err = p.key(hr); err != nil {
					return out, err
				}
			}
			if r.key != nil {
				if !allowed(r.key, path) {
					return out, refuse(http.StatusForbidden, "key-weak")
				}
				if err := p.mine(r); err != nil {
					return out, err
				}
			} else if who == owner && r.session == nil {
				return out, refuse(http.StatusUnauthorized, "login-needed")
			}
			if hr.Method != http.MethodGet && reflect.TypeFor[In]() != reflect.TypeFor[api.None]() {
				limit := int64(1 << 20)
				if path == restorePath {
					limit = 200 << 20
				}
				d := json.NewDecoder(http.MaxBytesReader(w, hr.Body, limit))
				d.DisallowUnknownFields()
				if err := d.Decode(&in); err != nil {
					return out, refuse(http.StatusBadRequest, "request-wrong", "detail", err)
				}
			}
			return f(r, in)
		}()
		var no *refusal
		switch {
		case err == nil:
			answer(w, http.StatusOK, out)
		case errors.As(err, &no):
			fail(w, no.status, no.Failure)
		default:
			list := problems(err)
			status := http.StatusUnprocessableEntity
			if list[0].Code == "went-wrong" {
				status = http.StatusInternalServerError
				if hr.Context().Err() == nil {
					p.Log.Printf("%s: %v", path, err)
				}
			}
			fail(w, status, api.Failure{Problems: list})
		}
	}}
}

func answer(w http.ResponseWriter, status int, v any) {
	if _, ok := v.(api.None); ok {
		v = nil
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(filled(v))
}

func fail(w http.ResponseWriter, status int, f api.Failure) { answer(w, status, f) }

// filled replaces lists and maps that are nil with empty ones, so that a page never meets a null in their place.
func filled(v any) any {
	if v == nil {
		return nil
	}
	x := reflect.New(reflect.TypeOf(v)).Elem()
	x.Set(reflect.ValueOf(v))
	fill(x)
	return x.Interface()
}

func fill(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			fresh := reflect.New(v.Type().Elem())
			fresh.Elem().Set(v.Elem())
			fill(fresh.Elem())
			v.Set(fresh)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			fill(v.Field(i))
		}
	case reflect.Slice:
		fresh := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		reflect.Copy(fresh, v)
		for i := range fresh.Len() {
			fill(fresh.Index(i))
		}
		v.Set(fresh)
	case reflect.Map:
		fresh := reflect.MakeMapWithSize(v.Type(), v.Len())
		for _, k := range v.MapKeys() {
			one := reflect.New(v.Type().Elem()).Elem()
			one.Set(v.MapIndex(k))
			fill(one)
			fresh.SetMapIndex(k, one)
		}
		v.Set(fresh)
	}
}

func (p *Panel) register() {
	on(p, "GET /session", anybody, func(r *request, _ api.None) (api.Session, error) { return p.about(r) })
	on(p, "POST /setup/password", anybody, p.setPassword)
	on(p, "POST /login", anybody, p.logIn)
	on(p, "POST /logout", owner, p.logOut)

	on(p, "GET /state", owner, p.state)
	on(p, "POST /servers/meet", owner, p.meet)
	on(p, "POST /servers/inspect", owner, p.inspect)
	on(p, "POST /servers", owner, p.addServer)
	on(p, "PATCH /servers/{id}", owner, p.editServer)
	on(p, "GET /servers/{id}/look", owner, p.look)
	on(p, "GET /servers/{id}/offer", owner, p.offer)
	on(p, "POST /servers/{id}/apply", owner, p.apply)
	on(p, "POST /servers/{id}/check", owner, p.check)
	on(p, "POST /servers/{id}/improve", owner, p.improve)
	on(p, "POST /servers/{id}/remove", owner, p.removeServer)
	on(p, "POST /servers/{id}/entries", owner, p.addEntry)
	on(p, "PATCH /servers/{id}/entries/{entry}", owner, p.editEntry)
	on(p, "DELETE /servers/{id}/entries/{entry}", owner, p.removeEntry)

	on(p, "POST /servers/{id}/exits", owner, p.putExit)
	on(p, "PATCH /servers/{id}/exits/{entry}", owner, p.putExit)
	on(p, "DELETE /servers/{id}/exits/{entry}", owner, p.removeExit)

	on(p, "POST /apply", owner, p.applyAll)
	on(p, "GET /versions", owner, p.versions)
	on(p, "POST /versions/back", owner, p.goBack)
	on(p, "POST /routes", owner, p.addRoute)
	on(p, "PATCH /routes/{id}", owner, p.editRoute)
	on(p, "DELETE /routes/{id}", owner, p.removeRoute)
	on(p, "GET /routes/{id}/where", owner, p.where)
	on(p, "POST /filters", owner, p.addFilter)
	on(p, "PATCH /filters/{id}", owner, p.editFilter)
	on(p, "DELETE /filters/{id}", owner, p.removeFilter)
	on(p, "GET /fine-fields", owner, func(*request, api.None) (out api.FineFields, err error) {
		out.Server, out.Entry = fleet.FineFields()
		return out, nil
	})
	on(p, "GET /ready-lists", owner, func(r *request, _ api.None) ([]string, error) { return p.app().ReadyLists(r.Context()) })
	on(p, "POST /rule-sets", owner, p.addRuleSet)
	on(p, "PATCH /rule-sets/{id}", owner, p.editRuleSet)
	on(p, "DELETE /rule-sets/{id}", owner, p.removeRuleSet)
	on(p, "GET /traffic", owner, p.traffic)

	on(p, "POST /groups", owner, p.addGroup)
	on(p, "PATCH /groups/{id}", owner, p.editGroup)
	on(p, "POST /groups/{id}/remove", owner, p.removeGroup)
	on(p, "POST /profiles", owner, p.addProfile)
	on(p, "PATCH /profiles/{id}", owner, p.editProfile)
	on(p, "DELETE /profiles/{id}", owner, p.removeProfile)
	on(p, "POST /profiles/{id}/replace", owner, p.replaceKeys)
	on(p, "GET /profiles/{id}/links", owner, p.links)
	on(p, "GET /profiles/{id}/page", owner, p.page)
	on(p, "POST /profiles/{id}/phones", owner, p.phone)
	on(p, "GET /profiles/{id}/arrived", owner, p.arrived)

	on(p, "GET /settings", owner, p.settings)
	on(p, "POST /settings/password", owner, p.newPassword)
	on(p, "GET /settings/app", owner, p.appSetup)
	on(p, "POST /settings/app", owner, p.confirmApp)
	on(p, "POST /settings/app/off", owner, p.dropCodes)
	on(p, "POST /settings/spare-codes", owner, p.spareCodes)
	on(p, "POST /settings/language", owner, p.language)
	on(p, "POST /settings/log-out", owner, p.endSession)
	on(p, "GET /keys", owner, p.listKeys)
	on(p, "POST /keys", owner, p.addKey)
	on(p, "POST /keys/delete", owner, p.removeKey)
	on(p, "POST /settings/telegram", owner, p.setTelegram)
	on(p, "POST /settings/webhook", owner, p.setWebhook)
	on(p, "POST /settings/notices", owner, p.setNotices)
	on(p, "POST /settings/test", owner, p.testNotice)
	on(p, "POST /settings/backup-password", owner, p.setBackupPassword)
	on(p, "POST /settings/backup", owner, p.backupNow)
	on(p, "POST /settings/take-backup", owner, p.takeBackup)
	on(p, restorePath, anybody, p.restore)
	on(p, "GET /journal", owner, p.journal)

	// A page of another site can not change anything here.
	same := http.NewCrossOriginProtection()
	same.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusForbidden, api.Failure{Problems: []api.Problem{{Code: "origin-foreign"}}})
	}))
	for path, c := range p.calls {
		method, rest := cutMethod(path)
		p.mux.Handle(method+" "+api.Prefix+rest, same.Handler(c.serve))
	}
	p.mux.HandleFunc("/", p.pages)
}

func cutMethod(path string) (method, rest string) {
	for i := range path {
		if path[i] == ' ' {
			return path[:i], path[i+1:]
		}
	}
	return "", path
}

func (p *Panel) journal(r *request, _ api.None) ([]api.Event, error) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	list, err := p.store.Journal(before, 50)
	out := []api.Event{}
	for _, e := range list {
		out = append(out, api.Event{ID: e.ID, At: e.At.Unix(), Code: e.Code, Values: e.Values})
	}
	return out, err
}

func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}
