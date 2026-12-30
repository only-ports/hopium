package panel

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/only-ports/hopium/internal/api"
	"github.com/only-ports/hopium/internal/fleet"
	"github.com/only-ports/hopium/internal/keys"
	"github.com/only-ports/hopium/internal/problem"
)

// kinds of events that are worth a message. The owner can turn each of them off.
var kinds = map[string]string{
	"server-down": "servers", "server-up": "servers", "server-failed": "servers", "entry-blocked": "servers", "entry-back": "servers",
	"access-soon": "access", "access-ended": "access", "traffic-most": "traffic", "traffic-spent": "traffic",
	"list-changed": "lists", "login": "login", "key-added": "login", "login-paused": "login", "codes-off": "login",
}

// channels are where messages go, with their secrets.
type channels struct {
	Telegram struct {
		Token string `json:"token"`
		Chat  int64  `json:"chat"`
		Name  string `json:"name"`
	} `json:"telegram"`
	Webhook struct {
		URL    string `json:"url"`
		Secret string `json:"secret"`
	} `json:"webhook"`
}

func (p *Panel) channelsPath() string { return filepath.Join(p.Dir, "secrets", "notices.json") }

func (p *Panel) channels() (channels, error) {
	var c channels
	data, err := keys.ReadSecret(p.channelsPath())
	if problem.Code(err) == "secret-missing" {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(data, &c)
}

func (p *Panel) keepChannels(c channels) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return fleet.WriteFile(p.channelsPath(), append(data, '\n'), 0o600)
}

// notices returns the kinds that are turned on, all of them until the owner has chosen.
func (p *Panel) notices() []string {
	on := []string{"servers", "access", "traffic", "lists"}
	if err := p.store.Option("notices", &on); err != nil {
		p.Log.Println("notices:", err)
	}
	return on
}

// event is a note that may be worth a message too.
func (p *Panel) event(code string, values ...string) {
	p.note(code, values...)
	if !slices.Contains(p.notices(), kinds[code]) {
		return
	}
	c, err := p.channels()
	if err != nil {
		p.Log.Println("notices:", err)
		return
	}
	about := map[string]string{}
	for i := 0; i+1 < len(values); i += 2 {
		about[values[i]] = values[i+1]
	}
	p.work.Go(func() {
		for i, pause := range []time.Duration{0, 10 * time.Second, time.Minute} {
			time.Sleep(pause)
			err := p.send(c, code, about)
			if err == nil {
				return
			}
			p.Log.Printf("notice, try %d: %v", i+1, err)
			if p.Demo {
				return
			}
		}
		p.note("notice-lost")
	})
}

// send brings an event to all channels.
func (p *Panel) send(c channels, code string, values map[string]string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var failed []error
	if c.Telegram.Chat != 0 {
		language := "en"
		if known, err := p.store.Language(); err == nil && known != "" {
			language = known
		}
		text := code
		if p.Say != nil {
			text = p.Say(language, "journal.events."+code, p.inWords(language, values))
		}
		_, err := p.telegram(ctx, c.Telegram.Token, "sendMessage", url.Values{"chat_id": {strconv.FormatInt(c.Telegram.Chat, 10)}, "text": {text}})
		failed = append(failed, err)
	}
	if c.Webhook.URL != "" {
		failed = append(failed, p.hook(ctx, c, code, values))
	}
	return errors.Join(failed...)
}

// inWords replaces what only the panel understands: the id of a protocol and the unit of an amount.
func (p *Panel) inWords(language string, values map[string]string) map[string]string {
	out := maps.Clone(values)
	if _, mods, err := p.app().Read(); err == nil && mods[values["protocol"]] != nil {
		out["protocol"] = mods[values["protocol"]].Title
	}
	if n, unit, ok := strings.Cut(values["limit"], " "); ok {
		out["limit"] = p.Say(language, "units."+strings.ToLower(unit), map[string]string{"n": n})
	}
	return out
}

func (p *Panel) hook(ctx context.Context, c channels, code string, values map[string]string) error {
	body, err := json.Marshal(map[string]any{"event": code, "values": values, "at": p.Now().Unix()})
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Webhook.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	m := hmac.New(sha256.New, []byte(c.Webhook.Secret))
	m.Write(body)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Hopium-Signature", "sha256="+hex.EncodeToString(m.Sum(nil)))
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return problem.New("webhook-silent", "detail", err)
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return problem.New("webhook-silent", "detail", resp.Status)
	}
	return nil
}

// telegramAPI is changed by tests.
var telegramAPI = "https://api.telegram.org"

// telegram calls the API of bots. Where the network of the panel does not let it through, a server does.
func (p *Panel) telegram(ctx context.Context, token, method string, values url.Values) (json.RawMessage, error) {
	try := func(client *http.Client) (json.RawMessage, error) {
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, telegramAPI+"/bot"+token+"/"+method, strings.NewReader(values.Encode()))
		if err != nil {
			return nil, problem.New("telegram-token")
		}
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := client.Do(r)
		if err != nil {
			var inner *url.Error
			if errors.As(err, &inner) {
				err = inner.Err // the address has the token in it
			}
			return nil, problem.New("telegram-silent", "detail", err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return nil, problem.New("telegram-silent", "detail", err)
		}
		var out struct {
			OK          bool            `json:"ok"`
			Description string          `json:"description"`
			Result      json.RawMessage `json:"result"`
		}
		if json.Unmarshal(data, &out) != nil {
			return nil, problem.New("telegram-silent", "detail", resp.Status)
		}
		if !out.OK {
			if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound {
				return nil, problem.New("telegram-token")
			}
			return nil, problem.New("telegram-refused", "detail", out.Description)
		}
		return out.Result, nil
	}
	out, err := try(&http.Client{Timeout: 10 * time.Second})
	if problem.Code(err) != "telegram-silent" || p.Demo {
		return out, err
	}
	f, _, e := p.app().Read()
	if e != nil {
		return nil, err
	}
	for _, n := range f.Nodes {
		a := p.app()
		if a.Through(ctx, n, func(client *http.Client) error {
			out, err = try(client)
			return err
		}) == nil {
			return out, nil
		}
	}
	return nil, err
}

var tokenPattern = regexp.MustCompile(`^\d{5,20}:[A-Za-z0-9_-]{20,80}$`)

// setTelegram takes the token of a bot and looks for the chat that has written to it last.
func (p *Panel) setTelegram(r *request, in api.Token) (api.None, error) {
	c, err := p.channels()
	if err != nil {
		return api.None{}, err
	}
	token := strings.TrimSpace(in.Token)
	if token == "" {
		c.Telegram.Token, c.Telegram.Chat, c.Telegram.Name = "", 0, ""
		return api.None{}, p.keepChannels(c)
	}
	if !tokenPattern.MatchString(token) {
		return api.None{}, problem.New("telegram-token")
	}
	data, err := p.telegram(r.Context(), token, "getUpdates", url.Values{"limit": {"100"}})
	if err != nil {
		return api.None{}, err
	}
	var list []struct {
		Message struct {
			Chat struct {
				ID        int64
				Title     string
				Username  string
				FirstName string `json:"first_name"`
			}
		}
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return api.None{}, err
	}
	for _, x := range slices.Backward(list) {
		if chat := x.Message.Chat; chat.ID != 0 {
			c.Telegram.Token, c.Telegram.Chat = token, chat.ID
			c.Telegram.Name = chat.Title + chat.FirstName
			if chat.Username != "" {
				c.Telegram.Name = "@" + chat.Username
			}
			if err := p.send(channels{Telegram: c.Telegram}, "test-message", nil); err != nil {
				return api.None{}, err
			}
			p.note("notices-changed")
			return api.None{}, p.keepChannels(c)
		}
	}
	return api.None{}, problem.New("telegram-no-chat")
}

func (p *Panel) setWebhook(_ *request, in api.Webhook) (api.Secret, error) {
	c, err := p.channels()
	if err != nil {
		return api.Secret{}, err
	}
	address := strings.TrimSpace(in.URL)
	c.Webhook.URL, c.Webhook.Secret = address, ""
	if address != "" {
		if u, err := url.Parse(address); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
			return api.Secret{}, problem.New("webhook-address")
		}
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		c.Webhook.Secret = base64.RawURLEncoding.EncodeToString(b)
	}
	p.note("notices-changed")
	return api.Secret{Secret: c.Webhook.Secret}, p.keepChannels(c)
}

func (p *Panel) setNotices(_ *request, in api.Notices) (api.None, error) {
	return api.None{}, p.store.SetOption("notices", append([]string{}, in.Notices...))
}

func (p *Panel) testNotice(*request, api.None) (api.None, error) {
	c, err := p.channels()
	if err != nil {
		return api.None{}, err
	}
	return api.None{}, p.send(c, "test-message", map[string]string{})
}
