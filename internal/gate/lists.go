package gate

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/only-ports/hopium/internal/gateconfig"
)

const (
	// listHost leads nowhere on the internet, it is set aside as a dummy address. A connection to it through an entry of
	// the gate ends in the gate itself.
	listHost    = "192.0.0.8"
	listAddress = listHost + ":80"
	listTime    = 10 * time.Second
	listProof   = "list of servers"
)

// lists are the servers of every profile. They are renewed while the gate runs.
type lists struct {
	now atomic.Pointer[map[string]gateconfig.List]

	path  string // where the panel finds who has asked, or empty
	mu    sync.Mutex
	taken map[string]map[string]gateconfig.Taken // by the id of a profile and the number of a phone
}

func newLists(c gateconfig.Config, path string) *lists {
	l := &lists{path: path, taken: map[string]map[string]gateconfig.Taken{}}
	if data, err := os.ReadFile(path); err == nil {
		var old map[string]map[string]gateconfig.Taken
		if json.Unmarshal(data, &old) == nil && old != nil { // a new start of the gate forgets nothing
			l.taken = old
		}
	}
	l.set(c)
	return l
}

func (l *lists) set(c gateconfig.Config) { l.now.Store(&c.Lists) }

// took writes down that an app has a list now.
func (l *lists) took(profile, phone string, list gateconfig.List) {
	if l.path == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	known := *l.now.Load()
	maps.DeleteFunc(l.taken, func(id string, _ map[string]gateconfig.Taken) bool { _, ok := known[id]; return !ok })
	if l.taken[profile] == nil {
		l.taken[profile] = map[string]gateconfig.Taken{}
	}
	l.taken[profile][phone] = gateconfig.Taken{At: time.Now().Unix(), Mark: list.Mark()}
	data, err := json.Marshal(l.taken)
	if err == nil {
		err = replaceFile(l.path, data)
	}
	if err != nil {
		log.Println(err)
	}
}

// asked is who asks and through which entry.
type asked struct {
	entry  string
	name   string // of the profile inside Xray: profile|route
	secret []byte // the key of the profile at the entry
	phone  int    // when the entry tells it
}

// Proof shows that somebody has the key of a connection and is not another program behind it, or a page in a browser.
func Proof(secret []byte) string {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(listProof))
	return hex.EncodeToString(h.Sum(nil))
}

// Answer is what an app gets.
type Answer struct {
	ID      string         `json:"id"`
	Title   string         `json:"title"`
	Until   string         `json:"until,omitempty"`
	Phone   int            `json:"phone,omitempty"` // whose files are in the list
	This    string         `json:"this"`            // the server that was asked
	Servers []AnswerServer `json:"servers"`
}

// AnswerServer is a server in an Answer.
type AnswerServer struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// answer serves one request and closes the connection.
func (l *lists) answer(c net.Conn, who asked) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(listTime))
	r, err := http.ReadRequest(bufio.NewReader(io.LimitReader(c, 8<<10)))
	if err != nil {
		return
	}
	status, body := l.reply(r, who)
	fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n%s",
		status, http.StatusText(status), len(body), body)
}

func (l *lists) reply(r *http.Request, who asked) (int, []byte) {
	// A page could give its own name this address, but it can not change the name in the request.
	proof, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if r.Host != listHost || !hmac.Equal([]byte(proof), []byte(Proof(who.secret))) {
		return http.StatusForbidden, nil
	}
	profile, route, _ := strings.Cut(who.name, "|")
	list, ok := (*l.now.Load())[profile]
	if r.Method != http.MethodGet || r.URL.Path != "/list" || !ok {
		return http.StatusNotFound, nil
	}
	if who.phone == 0 {
		who.phone, _ = strconv.Atoi(r.URL.Query().Get("phone"))
	}
	out := Answer{ID: list.ID, Title: list.Title, Until: list.Until, Phone: who.phone, Servers: []AnswerServer{}}
	for _, s := range list.Servers {
		if strings.HasSuffix(s.ID, "/"+who.entry+"/"+route) {
			out.This = s.ID
		}
		if len(s.Phones) > 0 {
			if who.phone < 1 || who.phone > len(s.Phones) {
				continue
			}
			s.Text = s.Phones[who.phone-1]
		}
		out.Servers = append(out.Servers, AnswerServer{s.ID, s.Title, s.Text})
	}
	data, err := json.Marshal(out)
	if err != nil {
		return http.StatusInternalServerError, nil
	}
	l.took(profile, strconv.Itoa(who.phone), list)
	return http.StatusOK, data
}
