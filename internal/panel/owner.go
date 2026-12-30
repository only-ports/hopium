package panel

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/login"
	"github.com/only-ports/hopium/internal/store"
)

const (
	// A login lives this long without use.
	sessionTime = 30 * 24 * time.Hour
	// The time of the last use is written this often.
	seenEvery = 10 * time.Minute
)

// cookieName is different in every installation: all ports of localhost share their cookies.
func (p *Panel) cookieName() (string, error) {
	seed, err := keys.ReadSeed(filepath.Join(p.Dir, "secrets", "seed"))
	h := sha256.Sum256(append([]byte("cookie of the panel"), seed[:]...))
	return "hopium-" + hex.EncodeToString(h[:4]), err
}

// FirstCode returns the one-time code of a folder, or an empty text when the panel has an owner. The code stays
// the same until it is used.
func FirstCode(dir string, s *store.Store) (string, error) {
	path := filepath.Join(dir, "secrets", firstCode)
	if o, err := s.Owner(); err != nil || o != nil {
		return "", err
	}
	// The panel and the command in a terminal may both come here first.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, err = f.WriteString(login.NewFirstCode() + "\n")
		err = errors.Join(err, f.Sync(), f.Close())
	}
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	data, err := keys.ReadSecret(path)
	return strings.TrimSpace(string(data)), err
}

// FirstCode is the code for this panel.
func (p *Panel) FirstCode() (string, error) { return FirstCode(p.Dir, p.store) }

func (p *Panel) session(r *http.Request) (*store.Session, error) {
	c, err := r.Cookie(p.cookie)
	if err != nil {
		return nil, nil
	}
	now := p.Now()
	s, err := p.store.Session(login.TokenHash(c.Value), now.Add(-sessionTime))
	if err == nil && s != nil && now.Sub(s.Seen) > seenEvery {
		err = p.store.SeenSession(s.ID, now)
	}
	return s, err
}

// ProxyHeader is where a proxy proves that it is the one that checks the login.
const ProxyHeader = "Hopium-Proxy-Secret"

// fromProxy tells whether a request has come through the proxy that lets only the owner through.
func (p *Panel) fromProxy(r *http.Request) bool {
	a, b := sha256.Sum256([]byte(p.Proxy)), sha256.Sum256([]byte(r.Header.Get(ProxyHeader)))
	return p.Proxy != "" && subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func (p *Panel) about(r *request) (api.Session, error) {
	o, err := p.store.Owner()
	out := api.Session{Stage: "login", ByProxy: r.isFromProxy, Clock: p.Now().Unix(), Demo: p.Demo, Version: p.Version, Commands: p.Commands}
	if err != nil {
		return out, err
	}
	switch {
	case r.isFromProxy:
		out.Stage = "in"
	case o == nil:
		out.Stage = "new"
		return out, nil
	default:
		out.NeedsCode = o.Confirmed
		if r.session == nil {
			return out, nil
		}
		out.Stage, out.Proof = "in", map[bool]string{true: "code", false: "password"}[o.Confirmed]
	}
	out.Language, err = p.store.Language()
	return out, err
}

// begin starts a login in this browser.
func (p *Panel) begin(r *request) (api.Session, error) {
	token, hash := login.NewToken()
	if err := p.store.AddSession(hash, store.Session{Device: device(r.UserAgent()), Created: p.Now()}); err != nil {
		return api.Session{}, err
	}
	// Without Secure: Safari takes such cookies at localhost only since version 27.
	http.SetCookie(r.w, &http.Cookie{Name: p.cookie, Value: token, Path: "/", MaxAge: int((400 * 24 * time.Hour).Seconds()), HttpOnly: true, SameSite: http.SameSiteStrictMode})
	r.session = &store.Session{}
	return p.about(r)
}

// device names a browser for the list of logins.
func device(agent string) string {
	find := func(names ...string) string {
		for i := 0; i < len(names); i += 2 {
			if strings.Contains(agent, names[i]) {
				return names[i+1]
			}
		}
		return ""
	}
	browser := find("Edg/", "Edge", "OPR/", "Opera", "Firefox/", "Firefox", "Chrome/", "Chrome", "Safari/", "Safari")
	system := find("Android", "Android", "iPhone", "iPhone", "iPad", "iPad", "Windows", "Windows", "Mac OS X", "macOS", "Linux", "Linux")
	return strings.Trim(browser+", "+system, ", ")
}

// try runs a check that somebody could guess at. fits is false for a wrong password or code.
func (p *Panel) try(wrong string, check func() (fits bool, err error)) error {
	p.trying.Lock()
	defer p.trying.Unlock()
	slow := func(pause time.Duration) error {
		seconds := int((pause + time.Second - 1) / time.Second)
		no := refuse(http.StatusTooManyRequests, "too-many-tries", "seconds", seconds).(*refusal)
		no.Pause = seconds
		return no
	}
	if pause := p.guard.Pause(p.Now()); pause > 0 {
		return slow(pause)
	}
	fits, err := check()
	switch {
	case err != nil:
		return err
	case fits:
		p.guard.Right()
		return nil
	}
	if pause := p.guard.Mistake(p.Now()); pause > 0 {
		p.event("login-paused", "seconds", strconv.Itoa(int(pause.Seconds())))
		return slow(pause)
	}
	return refuse(http.StatusUnprocessableEntity, wrong)
}

// codeFits checks a code from the app or a spare one and uses it up.
func (p *Panel) codeFits(o *store.Owner, code string) (bool, error) {
	code = strings.TrimSpace(code)
	if len(code) == 6 {
		step, ok := login.Step(o.Secret, code, p.Now())
		if !ok {
			return false, nil
		}
		return p.store.UseStep(step)
	}
	ok, err := p.store.UseSpareCode(login.SpareHash(code))
	if ok {
		p.note("spare-code-used")
	}
	return ok, err
}

func (p *Panel) setPassword(r *request, in api.SetPassword) (api.Session, error) {
	code, err := p.FirstCode()
	switch {
	case err != nil:
		return api.Session{}, err
	case code == "":
		return api.Session{}, refuse(http.StatusConflict, "owner-exists")
	case !login.LongEnough(in.Password):
		return api.Session{}, refuse(http.StatusUnprocessableEntity, "password-short", "least", login.LeastPassword)
	}
	if err := p.try("first-code-wrong", func() (bool, error) { return login.SameCode(code, in.Code), nil }); err != nil {
		return api.Session{}, err
	}
	first, err := p.store.AddOwner(store.Owner{Password: login.Hash(in.Password), Secret: login.NewSecret(), Language: in.Language})
	if err != nil {
		return api.Session{}, err
	}
	if !first {
		return api.Session{}, refuse(http.StatusConflict, "owner-exists")
	}
	_ = os.Remove(filepath.Join(p.Dir, "secrets", firstCode)) // useless from now on, there is an owner
	p.note("owner-made")
	return p.begin(r)
}

// person returns the owner for settings of the login. Behind a proxy there may be none.
func (p *Panel) person() (*store.Owner, error) {
	o, err := p.store.Owner()
	if err == nil && o == nil {
		err = refuse(http.StatusConflict, "no-owner")
	}
	return o, err
}

func (p *Panel) appSetup(*request, api.None) (api.AppSetup, error) {
	o, err := p.person()
	if err != nil {
		return api.AppSetup{}, err
	}
	if o.Confirmed { // never shown again
		return api.AppSetup{}, refuse(http.StatusConflict, "app-connected")
	}
	picture, err := picture(login.SecretLink(o.Secret))
	if err != nil {
		return api.AppSetup{}, err
	}
	return api.AppSetup{Secret: login.SecretText(o.Secret), QR: *picture}, nil
}

// picture draws a QR code as the path of an SVG, one line for a row of black modules.
func picture(text string) (*api.QR, error) {
	c, err := qr.Encode(text, qr.L)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	for y := range c.Size {
		for x := 0; x < c.Size; x++ {
			from := x
			for x < c.Size && c.Black(x, y) {
				x++
			}
			if n := strconv.Itoa(x - from); x > from {
				b.WriteString("M" + strconv.Itoa(from) + " " + strconv.Itoa(y) + "h" + n + "v1h-" + n + "z")
			}
		}
	}
	return &api.QR{Size: c.Size, Path: b.String()}, nil
}

// confirmApp turns codes on: from now on the login needs them.
func (p *Panel) confirmApp(r *request, in api.Code) (api.Session, error) {
	o, err := p.person()
	if err != nil {
		return api.Session{}, err
	}
	if o.Confirmed {
		return api.Session{}, refuse(http.StatusConflict, "app-connected")
	}
	if len(strings.TrimSpace(in.Code)) != 6 { // spare codes come later
		return api.Session{}, refuse(http.StatusUnprocessableEntity, "code-wrong")
	}
	if err := p.try("code-wrong", func() (bool, error) { return p.codeFits(o, in.Code) }); err != nil {
		return api.Session{}, err
	}
	p.note("app-connected")
	return p.about(r)
}

func (p *Panel) dropCodes(r *request, in api.Code) (api.Session, error) {
	o, err := p.person()
	if err != nil {
		return api.Session{}, err
	}
	if o.Confirmed {
		if err := p.again(r, in.Code); err != nil {
			return api.Session{}, err
		}
		if err := p.store.DropCodes(login.NewSecret()); err != nil {
			return api.Session{}, err
		}
		p.event("codes-off")
	}
	return p.about(r)
}

func (p *Panel) logIn(r *request, in api.Login) (api.Session, error) {
	o, err := p.person()
	if err != nil {
		return api.Session{}, err
	}
	if err := p.fits(o, in.Password, in.Code); err != nil {
		return api.Session{}, err
	}
	p.event("login", "device", device(r.UserAgent()))
	return p.begin(r)
}

// fits checks the password, and a code when the owner wants codes.
func (p *Panel) fits(o *store.Owner, password, code string) error {
	return p.try(map[bool]string{true: "login-wrong", false: "password-wrong"}[o.Confirmed], func() (bool, error) {
		isRight := login.Fits(o.Password, password)
		if !isRight || !o.Confirmed {
			return isRight, nil
		}
		return p.codeFits(o, code)
	})
}

func (p *Panel) logOut(r *request, _ api.None) (api.None, error) {
	http.SetCookie(r.w, &http.Cookie{Name: p.cookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	return api.None{}, p.store.EndSession(r.session.ID)
}

// again asks for a proof before something that can not be put back: a code, or the password when there are no codes.
// Whoever has come through the proxy has shown there who they are.
func (p *Panel) again(r *request, proof string) error {
	if r.isFromProxy {
		return nil
	}
	o, err := p.person()
	if err != nil {
		return err
	}
	if !o.Confirmed {
		return p.fits(o, proof, "")
	}
	return p.try("code-wrong", func() (bool, error) { return p.codeFits(o, proof) })
}

func (p *Panel) settings(r *request, _ api.None) (api.Settings, error) {
	list, err := p.store.Sessions(p.Now().Add(-sessionTime))
	if err != nil {
		return api.Settings{}, err
	}
	left, err := p.store.SpareCodes()
	if err != nil {
		return api.Settings{}, err
	}
	password, err := p.backupPassword()
	if err != nil {
		return api.Settings{}, err
	}
	c, err := p.channels()
	out := api.Settings{SpareCodes: left, Telegram: c.Telegram.Name, Webhook: c.Webhook.URL, Notices: p.notices(),
		Backups: api.Backups{HasPassword: password != "", List: p.backups()}}
	for _, s := range list {
		out.Sessions = append(out.Sessions, api.Browser{ID: s.ID, Device: s.Device, Created: s.Created.Unix(), Seen: s.Seen.Unix(), Here: s.ID == r.session.ID})
	}
	return out, err
}

func (p *Panel) newPassword(r *request, in api.NewPassword) (api.None, error) {
	if !login.LongEnough(in.Password) {
		return api.None{}, refuse(http.StatusUnprocessableEntity, "password-short", "least", login.LeastPassword)
	}
	o, err := p.person()
	if err != nil {
		return api.None{}, err
	}
	if err := p.fits(o, in.Current, in.Code); err != nil {
		return api.None{}, err
	}
	p.note("password-changed")
	return api.None{}, p.store.SetPassword(login.Hash(in.Password), r.session.ID)
}

func (p *Panel) spareCodes(r *request, in api.Code) (api.SpareCodes, error) {
	if err := p.again(r, in.Code); err != nil {
		return api.SpareCodes{}, err
	}
	codes, hashes := login.NewSpareCodes()
	if err := p.store.SetSpareCodes(hashes); err != nil {
		return api.SpareCodes{}, err
	}
	p.note("spare-codes-made")
	return api.SpareCodes{Codes: codes}, nil
}

func (p *Panel) language(_ *request, in api.Language) (api.None, error) {
	if len(in.Language) > 20 {
		return api.None{}, refuse(http.StatusBadRequest, "request-wrong", "detail", "language")
	}
	return api.None{}, p.store.SetLanguage(in.Language)
}

func (p *Panel) endSession(r *request, in api.SessionID) (api.None, error) {
	p.note("logged-out")
	if in.ID == 0 {
		return api.None{}, p.store.EndOtherSessions(r.session.ID)
	}
	return api.None{}, p.store.EndSession(in.ID)
}
