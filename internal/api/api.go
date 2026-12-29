// Package api is what the panel and its pages say to each other. The types of the pages are made from it, see
// typescript.go.
package api

// Prefix stands before every path.
const Prefix = "/api/v1"

// Problem is a code and the values that belong to it. The text is made by the page, in its language.
type Problem struct {
	Code   string            `json:"code"`
	Values map[string]string `json:"values,omitempty"`
	Line   int               `json:"line,omitempty"` // in hopium.yaml
}

// Failure is the answer to a call that did not work.
type Failure struct {
	Problems []Problem `json:"problems"`
	Pause    int       `json:"pause,omitempty"` // seconds until the next try of a password or a code
}

// None is a call without anything to say, or an answer without it.
type None struct{}

// Session tells which page is the first one.
type Session struct {
	Stage     string   `json:"stage" ts:"\"new\" | \"login\" | \"app\" | \"in\""` // new has no owner, app has a password only
	NeedsCode bool     `json:"needsCode"`                                         // to log in, false until the app is connected
	Language  string   `json:"language"`                                          // of the owner, empty before the login
	Clock     int64    `json:"clock"`                                             // of the panel, codes depend on it
	Demo      bool     `json:"demo"`
	Version   string   `json:"version"`
	Commands  Commands `json:"commands"`
}

// Commands are for the machine of the panel.
type Commands struct {
	Code          string `json:"code"`
	ResetCode     string `json:"resetCode"`
	ResetPassword string `json:"resetPassword"`
}

// SetPassword makes the owner.
type SetPassword struct {
	Code     string `json:"code"`
	Password string `json:"password"`
	Language string `json:"language"`
}

// AppSetup is what an app with codes needs.
type AppSetup struct {
	Secret string `json:"secret"`
	QR     QR     `json:"qr"`
}

// QR is a picture of a code: the path of an SVG where a module is one unit.
type QR struct {
	Size int    `json:"size"`
	Path string `json:"path"`
}

// Login is how the owner comes in.
type Login struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

// Code proves that the owner is here right now.
type Code struct {
	Code string `json:"code"`
}

// State is everything the pages show, without what only a server itself can tell.
type State struct {
	Problems  []Problem  `json:"problems"` // of hopium.yaml, nothing else is there then
	Servers   []Server   `json:"servers"`
	Groups    []Group    `json:"groups"`
	Profiles  []Profile  `json:"profiles"`
	Protocols []Protocol `json:"protocols"`
	Allow     string     `json:"allow"` // the command that lets the panel into a server
}

// Server is a machine as hopium.yaml has it, with what was seen there last.
type Server struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Address string  `json:"address"`
	SSH     string  `json:"ssh"`
	Entries []Entry `json:"entries"`
	Look    *Look   `json:"look"`
	Job     *Job    `json:"job"`
}

// Entry is a way into a server.
type Entry struct {
	ID       string            `json:"id"`
	Protocol string            `json:"protocol"`
	Port     int               `json:"port"`
	Fields   map[string]string `json:"fields"`
}

// Protocol is what an entry can be.
type Protocol struct {
	ID      string           `json:"id"`
	Title   string           `json:"title"`
	Network string           `json:"network"`
	Port    int              `json:"port"`
	Phones  int              `json:"phones"` // how many keys a profile has when every phone needs its own
	Apps    []string         `json:"apps"`
	Fields  map[string]Field `json:"fields"`

	TellsList bool `json:"tellsList"` // the Placebo app gets all other entries through it
}

// Field is a setting of an entry.
type Field struct {
	Type     string   `json:"type" ts:"\"text\" | \"site\" | \"number\" | \"flag\" | \"choice\""`
	Options  []string `json:"options"`
	Default  string   `json:"default"`
	Advanced bool     `json:"advanced"`
}

// Look is how a server was a moment ago.
type Look struct {
	At       int64     `json:"at"`
	State    string    `json:"state" ts:"\"works\" | \"stopped\" | \"empty\" | \"unreachable\""` // empty has no Hopium
	OS       string    `json:"os"`
	Arch     string    `json:"arch"`
	Xray     string    `json:"xray"`
	Tested   bool      `json:"tested"`
	BBR      bool      `json:"bbr"`
	Plan     *Plan     `json:"plan"`
	Problems []Problem `json:"problems"` // why it can not be reached or has no plan
	Advice   []Problem `json:"advice"`
}

// Plan is what has to be done on a server.
type Plan struct {
	ID       string   `json:"id"`
	Changes  []Change `json:"changes"`
	Restarts bool     `json:"restarts"`
	Cut      int      `json:"cut"` // how many profiles lose the connection for a second
	First    bool     `json:"first"`
}

// Change is a line of a plan.
type Change struct {
	Action  string    `json:"action" ts:"\"+\" | \"-\" | \"~\""`
	Kind    string    `json:"kind" ts:"\"program\" | \"settings\" | \"keys\" | \"lists\" | \"entry\" | \"route\" | \"profile\""`
	Name    string    `json:"name"`
	Port    int       `json:"port"`
	Details []Problem `json:"details"`
}

// Job is the last long work on a server. It goes on when the page is closed.
type Job struct {
	Kind     string    `json:"kind" ts:"\"apply\" | \"remove\""`
	State    string    `json:"state" ts:"\"running\" | \"done\" | \"failed\""`
	Step     string    `json:"step" ts:"\"\" | \"connect\" | \"programs\" | \"apply\" | \"look\""`
	Problems []Problem `json:"problems"`
	Started  int64     `json:"started"`
	Ended    int64     `json:"ended"`
}

// Group is profiles with the same routes.
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Profile is what a person receives.
type Profile struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Group       string   `json:"group"`
	Until       string   `json:"until"` // the last day like 2027-03-01, or empty
	Ended       bool     `json:"ended"`
	Off         bool     `json:"off"`
	Servers     []string `json:"servers"`
	Used        bool     `json:"used"` // somebody has connected with it
	PhonesGiven []int    `json:"phonesGiven"`
}

// NewServer is a machine to add.
type NewServer struct {
	Name    string     `json:"name"`
	Address string     `json:"address"`
	SSH     string     `json:"ssh"`
	Key     string     `json:"key"` // the fingerprint that was confirmed
	Entries []NewEntry `json:"entries"`
	Route   string     `json:"route"` // names in the language of the owner
	Group   string     `json:"group"`
}

// Key is the fingerprint of a server.
type Key struct {
	Key string `json:"key"`
}

// Offer is what a server can get.
type Offer struct {
	OS     string           `json:"os"`
	Arch   string           `json:"arch"`
	Tested bool             `json:"tested"`
	Site   string           `json:"site"`  // to stand behind, empty when none of the usual ones fits
	Ports  map[string][]int `json:"ports"` // free ones by the id of a protocol, the best is the first
}

// ID is the id of what was made.
type ID struct {
	ID string `json:"id"`
}

// ServerEdit changes a server. What is not there stays.
type ServerEdit struct {
	Name    *string `json:"name"`
	Address *string `json:"address"`
	SSH     *string `json:"ssh"`
	Key     *string `json:"key"`
}

// Apply names the plan that was looked at. It may be empty only for a server without Hopium.
type Apply struct {
	Plan string `json:"plan"`
}

// Improve names an advice that the panel can carry out.
type Improve struct {
	Advice string `json:"advice"`
}

// NewEntry is one more way into a server, or new settings of one that is there.
type NewEntry struct {
	Protocol string            `json:"protocol"`
	Port     int               `json:"port"`
	Fields   map[string]string `json:"fields"`
}

// RemoveServer takes a server away.
type RemoveServer struct {
	Code string `json:"code"`
	Gone bool   `json:"gone"` // the machine is lost, only the description forgets it
}

// NewProfile is a person to let in.
type NewProfile struct {
	Name  string `json:"name"`
	Group string `json:"group"`
	Until string `json:"until"`
}

// ProfileEdit changes a profile. What is not there stays.
type ProfileEdit struct {
	Name  *string `json:"name"`
	Until *string `json:"until"`
	Off   *bool   `json:"off"`
}

// Access is the answer to a change of a profile. It is written down in any case, the problems are about servers
// that do not know it yet.
type Access struct {
	ID       string    `json:"id"`
	Problems []Problem `json:"problems"`
}

// Link is one way for a profile: a link, or a file for every phone.
type Link struct {
	Title    string  `json:"title"`
	Protocol string  `json:"protocol"`
	Text     string  `json:"text"`
	QR       *QR     `json:"qr"`
	File     string  `json:"file"` // the name of files, there is no text then
	Stores   []Store `json:"stores"`
}

// Store is where a phone gets an app that understands a link.
type Store struct {
	System string `json:"system" ts:"\"android\" | \"iphone\""`
	App    string `json:"app"`
	URL    string `json:"url"` // empty when the file of the app is passed on by hand
	QR     *QR    `json:"qr"`
}

// Phone asks for the file of a phone. Its key counts as handed out from then on.
type Phone struct {
	File  string `json:"file"`
	Phone int    `json:"phone"`
}

// PhoneFile is the file of a phone.
type PhoneFile struct {
	Name string `json:"name"`
	Text string `json:"text"`
	QR   *QR    `json:"qr"`
}

// Arrived tells if somebody has connected with a profile.
type Arrived struct {
	Used bool `json:"used"`
}

// Settings are about the owner.
type Settings struct {
	Sessions   []Browser `json:"sessions"`
	SpareCodes int       `json:"spareCodes"` // how many are left
}

// Browser is a browser that is logged in.
type Browser struct {
	ID      int64  `json:"id"`
	Device  string `json:"device"`
	Created int64  `json:"created"`
	Seen    int64  `json:"seen"`
	Here    bool   `json:"here"`
}

// NewPassword replaces the password.
type NewPassword struct {
	Current  string `json:"current"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

// SpareCodes are shown once.
type SpareCodes struct {
	Codes []string `json:"codes"`
}

// Language of the owner.
type Language struct {
	Language string `json:"language"`
}

// SessionID names a login, zero is all others.
type SessionID struct {
	ID int64 `json:"id"`
}

// Event is a line of the journal.
type Event struct {
	ID     int64             `json:"id"`
	At     int64             `json:"at"`
	Code   string            `json:"code"`
	Values map[string]string `json:"values"`
}

// Call is one path of the API.
type Call struct {
	Path string // with the method in front
	In   any
	Out  any
}

// Calls is the whole API. {id} is an id from hopium.yaml.
var Calls = []Call{
	{"GET /session", None{}, Session{}},
	{"POST /setup/password", SetPassword{}, Session{}},
	{"GET /setup/app", None{}, AppSetup{}},
	{"POST /setup/app", Code{}, Session{}},
	{"POST /login", Login{}, Session{}},
	{"POST /logout", None{}, None{}},

	{"GET /state", None{}, State{}},
	{"POST /servers/meet", NewServer{}, Key{}},
	{"POST /servers/inspect", NewServer{}, Offer{}},
	{"POST /servers", NewServer{}, ID{}},
	{"PATCH /servers/{id}", ServerEdit{}, None{}},
	{"GET /servers/{id}/look", None{}, Look{}},
	{"GET /servers/{id}/offer", None{}, Offer{}},
	{"POST /servers/{id}/apply", Apply{}, None{}},
	{"POST /servers/{id}/improve", Improve{}, None{}},
	{"POST /servers/{id}/remove", RemoveServer{}, None{}},
	{"POST /servers/{id}/entries", NewEntry{}, None{}},
	{"PATCH /servers/{id}/entries/{entry}", NewEntry{}, None{}},
	{"DELETE /servers/{id}/entries/{entry}", None{}, None{}},

	{"POST /profiles", NewProfile{}, Access{}},
	{"PATCH /profiles/{id}", ProfileEdit{}, Access{}},
	{"DELETE /profiles/{id}", None{}, Access{}},
	{"POST /profiles/{id}/replace", None{}, Access{}},
	{"GET /profiles/{id}/links", None{}, []Link{}},
	{"POST /profiles/{id}/phones", Phone{}, PhoneFile{}},
	{"GET /profiles/{id}/arrived", None{}, Arrived{}}, // answers when somebody has connected, or after a while

	{"GET /settings", None{}, Settings{}},
	{"POST /settings/password", NewPassword{}, None{}},
	{"POST /settings/spare-codes", Code{}, SpareCodes{}},
	{"POST /settings/language", Language{}, None{}},
	{"POST /settings/log-out", SessionID{}, None{}},
	{"GET /journal", None{}, []Event{}}, // the parameter before is the id of the last one that is known
}
