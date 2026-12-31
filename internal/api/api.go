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
	Stage     string   `json:"stage" ts:"\"new\" | \"login\" | \"in\""`   // new has no owner
	NeedsCode bool     `json:"needsCode"`                                 // to log in, the owner has turned codes on
	ByProxy   bool     `json:"byProxy"`                                   // the login is checked in front of the panel
	Proof     string   `json:"proof" ts:"\"\" | \"code\" | \"password\""` // what is asked for before something that can not be put back
	Language  string   `json:"language"`                                  // of the owner, empty before the login
	Clock     int64    `json:"clock"`                                     // of the panel, codes depend on it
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

// SetPassword makes the owner. Codes from an app come later, if the owner wants them.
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

// Code proves that the owner is here right now, as Session.Proof tells: a code, the password or nothing. In other
// calls the field has the same name.
type Code struct {
	Code string `json:"code"`
}

// State is everything the pages show, without what only a server itself can tell.
type State struct {
	Problems  []Problem  `json:"problems"` // of hopium.yaml, nothing else is there then
	Servers   []Server   `json:"servers"`
	Filters   []Filter   `json:"filters"`
	RuleSets  []RuleSet  `json:"ruleSets"`
	Routes    []Route    `json:"routes"`
	Groups    []Group    `json:"groups"`
	Profiles  []Profile  `json:"profiles"`
	Protocols []Protocol `json:"protocols"`
	Allow     string     `json:"allow"` // the command that lets the panel into a server

	Waiting []Waiting `json:"waiting"` // servers that do not know everything yet, in the order they are to change
	Mark    string    `json:"mark"`    // names the present file
	CanUndo bool      `json:"canUndo"` // it is known what the servers work by
	Backup  int64     `json:"backup"`  // when the last one was made, or 0
}

// Waiting is what a server does not know yet.
type Waiting struct {
	Server  string   `json:"server"`
	Changes []Change `json:"changes"`
	Cut     int      `json:"cut"` // how many profiles lose the connection for a second
}

// Exit is a way out of a server besides its own address.
type Exit struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type" ts:"\"socks\" | \"http\" | \"address\""`
	Address  string `json:"address"`
	HasLogin bool   `json:"hasLogin"`
}

// ExitEdit writes an exit. Without a login the old one stays, an empty user removes it.
type ExitEdit struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Address string `json:"address"`
	Login   *Proxy `json:"login"`
}

// Proxy is a login for a proxy.
type Proxy struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

// Filter is a named list of sites and addresses.
type Filter struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Lines []string `json:"lines"`
	URL   string   `json:"url"`  // of a longer list
	File  string   `json:"file"` // the same next to hopium.yaml
	Long  int      `json:"long"` // how many lines the longer list has
}

// FilterEdit changes a filter. What is not there stays.
type FilterEdit struct {
	Name  *string   `json:"name"`
	Lines *[]string `json:"lines"`
	URL   *string   `json:"url"`
}

// Target is where traffic leaves: nothing of it means the last place of the route.
type Target struct {
	Block bool   `json:"block"`
	Leave string `json:"leave"` // first, last or the id of a server
	Exit  string `json:"exit"`  // the id of an exit
}

// Rule is a filter with a target, or a whole set.
type Rule struct {
	Set    string `json:"set"`
	Filter string `json:"filter"`
	Target Target `json:"target"`
}

// RuleSet is rules that several routes share.
type RuleSet struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Rules []Rule `json:"rules"`
}

// RuleSetEdit changes a set. What is not there stays.
type RuleSetEdit struct {
	Name  *string `json:"name"`
	Rules *[]Rule `json:"rules"`
}

// Route is the places traffic goes through. The first server of a place that works carries it.
type Route struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Off    bool       `json:"off"`
	Places [][]string `json:"places"`
	Rules  []Rule     `json:"rules"`
	Rest   Target     `json:"rest"`
}

// RouteEdit changes a route. What is not there stays. A new one can be given to groups at once.
type RouteEdit struct {
	Name   *string     `json:"name"`
	Off    *bool       `json:"off"`
	Places *[][]string `json:"places"`
	Rules  *[]Rule     `json:"rules"`
	Rest   *Target     `json:"rest"`
	Groups *[]string   `json:"groups"`
}

// Found is what a route does with a site.
type Found struct {
	Set    string     `json:"set"`
	Filter string     `json:"filter"` // empty when no rule fits
	Line   string     `json:"line"`   // of the filter
	Target Target     `json:"target"`
	From   string     `json:"from"` // the server that decides
	Next   [][]string `json:"next"` // the servers after it
	Exit   string     `json:"exit"`
	Block  bool       `json:"block"`
}

// Mark names the file that was looked at.
type Mark struct {
	Mark string `json:"mark"`
}

// Version is hopium.yaml as it was once.
type Version struct {
	ID      string   `json:"id"`
	At      int64    `json:"at"`
	Changes []Change `json:"changes"`
}

// Traffic is what went through the servers, in pieces of so many seconds.
type Traffic struct {
	Piece int64        `json:"piece"`
	From  int64        `json:"from"`
	Rows  []TrafficRow `json:"rows"`
}

// TrafficRow is about a profile on a route, or about what another server has sent.
type TrafficRow struct {
	At      int64  `json:"at"`
	Server  string `json:"server"`
	Profile string `json:"profile"`
	Route   string `json:"route"`
	Link    string `json:"link"` // the id of the other server
	Bytes   int64  `json:"bytes"`
}

// Server is a machine as hopium.yaml has it, with what was seen there last.
type Server struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Address string  `json:"address"`
	SSH     string  `json:"ssh"`
	Entries []Entry `json:"entries"`
	Exits   []Exit  `json:"exits"`
	Fine    string  `json:"fine"` // YAML with settings of Xray
	Look    *Look   `json:"look"`
	Job     *Job    `json:"job"`
}

// Entry is a way into a server.
type Entry struct {
	ID       string            `json:"id"`
	Protocol string            `json:"protocol"`
	Port     int               `json:"port"`
	Fields   map[string]string `json:"fields"`
	Links    bool              `json:"links"` // other servers come in here
	Fine     string            `json:"fine"`  // YAML with settings of Xray
	Check    *Check            `json:"check"` // nil until the panel has tried it
}

// Check is what the entry is like when the panel comes in like a phone.
type Check struct {
	At           int64  `json:"at"`
	State        string `json:"state" ts:"\"works\" | \"silent\" | \"freezes\" | \"unknown\" | \"old\""` // old speaks another edition of the protocol
	Milliseconds int64  `json:"milliseconds"`
	NoHTTP3      bool   `json:"noHttp3"` // it works, but without HTTP/3
}

// Protocol is what an entry can be.
type Protocol struct {
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Network   string           `json:"network"`
	Also      string           `json:"also"`      // a second network on the same port, for HTTP/3
	AlsoField string           `json:"alsoField"` // the field that turns it off
	Port      int              `json:"port"`
	Names     []string         `json:"names"`  // fields with the site of an entry. Entries with different sites can share a port
	Phones    int              `json:"phones"` // how many keys a profile has when every phone needs its own
	Apps      []string         `json:"apps"`
	Fields    map[string]Field `json:"fields"`

	Links     bool `json:"links"`     // other servers can come in through it
	TellsList bool `json:"tellsList"` // the Placebo app gets all other entries through it
}

// Field is a setting of an entry.
type Field struct {
	Type     string   `json:"type" ts:"\"text\" | \"site\" | \"domain\" | \"number\" | \"flag\" | \"choice\""`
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
	Kind    string    `json:"kind" ts:"\"program\" | \"settings\" | \"keys\" | \"lists\" | \"entry\" | \"route\" | \"link\" | \"profile\" | \"server\" | \"exit\" | \"filter\" | \"rules\" | \"group\""`
	Name    string    `json:"name"`
	Port    int       `json:"port"`
	Details []Problem `json:"details"`
}

// Job is the last long work on a server. It goes on when the page is closed.
type Job struct {
	Kind     string    `json:"kind" ts:"\"apply\" | \"remove\""`
	State    string    `json:"state" ts:"\"queued\" | \"running\" | \"done\" | \"failed\""`
	Steps    []JobStep `json:"steps"` // what was done and is being done, in this order
	Problems []Problem `json:"problems"`
	Started  int64     `json:"started"`
	Ended    int64     `json:"ended"`
}

// JobStep is a part of a job. The times are in milliseconds.
type JobStep struct {
	Code      string            `json:"code"`   // has a text in the pages
	Values    map[string]string `json:"values"` // like the address, or how much has been sent
	Started   int64             `json:"started"`
	Ended     int64             `json:"ended"`     // or 0
	IsTrouble bool              `json:"isTrouble"` // it did not work
}

// Group is profiles with the same routes.
type Group struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Off     bool     `json:"off"`
	Routes  []string `json:"routes"`
	Until   string   `json:"until"`
	Traffic string   `json:"traffic"` // the limit of all its profiles together, like "100 GB a month"
	Limit   int64    `json:"limit"`   // the same in bytes
	Used    int64    `json:"used"`    // of the limit, or this month when there is none
}

// GroupEdit changes a group. What is not there stays.
type GroupEdit struct {
	Name    *string   `json:"name"`
	Off     *bool     `json:"off"`
	Routes  *[]string `json:"routes"`
	Until   *string   `json:"until"`
	Traffic *string   `json:"traffic"`
}

// RemoveGroup says where its profiles go. Without a group they are deleted too.
type RemoveGroup struct {
	To string `json:"to"`
}

// Profile is what a person receives.
type Profile struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Group       string   `json:"group"`
	Routes      []string `json:"routes"`    // that it can use
	OwnRoutes   bool     `json:"ownRoutes"` // and not those of the group
	Until       string   `json:"until"`     // the last day like 2027-03-01, or empty
	OwnUntil    bool     `json:"ownUntil"`  // and not that of the group
	Traffic     string   `json:"traffic"`   // its own limit
	Limit       int64    `json:"limit"`     // the same in bytes
	Used        int64    `json:"used"`      // of the limit, or this month when there is none
	Spent       bool     `json:"spent"`     // no traffic is left
	Ended       bool     `json:"ended"`
	Off         bool     `json:"off"`
	Servers     []string `json:"servers"`
	Connected   bool     `json:"connected"` // somebody has come with it once
	PhonesGiven []int    `json:"phonesGiven"`
	Page        string   `json:"page"`  // one address for ordinary apps that renews itself, or empty
	Taken       []Taken  `json:"taken"` // by the apps that renew their settings by themselves
}

// Taken is when an app has taken the settings of a profile from a server the last time.
type Taken struct {
	Phone int   `json:"phone"` // 1 to 3 when it is known, otherwise 0
	Page  bool  `json:"page"`  // by the address for ordinary apps
	At    int64 `json:"at"`
	Fresh bool  `json:"fresh"` // nothing has changed since then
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
	Sites  []string         `json:"sites"` // to stand behind, different ones, so that entries can share a port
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
	Fine    *string `json:"fine"`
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

// EntryEdit changes an entry. The settings of its protocol are all there, the fine ones may be left out.
type EntryEdit struct {
	Port   *int               `json:"port"`
	Fields *map[string]string `json:"fields"`
	Fine   *string            `json:"fine"`
	Links  *bool              `json:"links"`
}

// FineFields are the names that fine settings can have.
type FineFields struct {
	Server []string `json:"server"`
	Entry  []string `json:"entry"`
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

	Traffic string `json:"traffic"`
}

// ProfileEdit changes a profile. What is not there stays.
type ProfileEdit struct {
	Name  *string `json:"name"`
	Until *string `json:"until"`
	Off   *bool   `json:"off"`

	Traffic *string   `json:"traffic"`
	Group   *string   `json:"group"`
	Routes  *[]string `json:"routes"` // an empty list goes back to those of the group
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
	Route    string  `json:"route"`  // the names, for a list
	Server   string  `json:"server"` // that the phone comes to
	Port     int     `json:"port"`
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

	Telegram string   `json:"telegram"` // the name of the chat that gets messages, or empty
	Webhook  string   `json:"webhook"`  // its address, or empty
	Notices  []string `json:"notices"`  // what is worth a message
	Backups  Backups  `json:"backups"`
}

// Backups are the encrypted copies of everything.
type Backups struct {
	HasPassword bool     `json:"hasPassword"` // without one nothing is made
	List        []Backup `json:"list"`
}

// Backup is one file.
type Backup struct {
	Name string `json:"name"`
	At   int64  `json:"at"`
	Size int64  `json:"size"`
}

// BackupPassword is what new backups are encrypted with.
type BackupPassword struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

// TakeBackup asks for a file.
type TakeBackup struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

// File is a file in base64.
type File struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// Restore is a backup with its password.
type Restore struct {
	Code     string `json:"code"` // from the terminal
	Password string `json:"password"`
	Data     []byte `json:"data"`
}

// Token is what a bot of Telegram is controlled with. Empty turns the messages off.
type Token struct {
	Token string `json:"token"`
}

// Webhook is where events go. Empty turns it off.
type Webhook struct {
	URL string `json:"url"`
}

// Secret is what a webhook is signed with.
type Secret struct {
	Secret string `json:"secret"`
}

// ProgramKey lets a program use this API with the header "Authorization: Bearer ...".
type ProgramKey struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Level   string `json:"level" ts:"\"look\" | \"access\" | \"all\""`
	Group   string `json:"group"` // the only one it is for
	Until   string `json:"until"`
	Created int64  `json:"created"`
	Seen    int64  `json:"seen"`
}

// NewKey is a key to make.
type NewKey struct {
	Name  string `json:"name"`
	Level string `json:"level" ts:"\"look\" | \"access\" | \"all\""`
	Group string `json:"group"`
	Until string `json:"until"`
	Code  string `json:"code"`
}

// Notices are kinds of events that are worth a message.
type Notices struct {
	Notices []string `json:"notices"`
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
	{"POST /servers/{id}/check", None{}, None{}}, // comes in through every entry
	{"POST /servers/{id}/improve", Improve{}, None{}},
	{"POST /servers/{id}/remove", RemoveServer{}, None{}},
	{"POST /servers/{id}/entries", NewEntry{}, None{}},
	{"PATCH /servers/{id}/entries/{entry}", EntryEdit{}, None{}},
	{"DELETE /servers/{id}/entries/{entry}", None{}, None{}},

	{"POST /servers/{id}/exits", ExitEdit{}, ID{}},
	{"PATCH /servers/{id}/exits/{entry}", ExitEdit{}, ID{}},
	{"DELETE /servers/{id}/exits/{entry}", None{}, None{}},

	{"POST /apply", Mark{}, None{}},
	{"GET /versions", None{}, []Version{}},
	{"POST /versions/back", ID{}, None{}}, // an empty id is what the servers work by
	{"POST /routes", RouteEdit{}, ID{}},
	{"PATCH /routes/{id}", RouteEdit{}, None{}},
	{"DELETE /routes/{id}", None{}, None{}},
	{"GET /routes/{id}/where", None{}, Found{}}, // the parameter site is a site or an address
	{"POST /filters", FilterEdit{}, ID{}},
	{"PATCH /filters/{id}", FilterEdit{}, None{}},
	{"DELETE /filters/{id}", None{}, None{}},
	{"GET /fine-fields", None{}, FineFields{}},
	{"GET /ready-lists", None{}, []string{}},
	{"POST /rule-sets", RuleSetEdit{}, ID{}},
	{"PATCH /rule-sets/{id}", RuleSetEdit{}, None{}},
	{"DELETE /rule-sets/{id}", None{}, None{}},
	{"GET /traffic", None{}, Traffic{}}, // the parameter days is how far back

	{"POST /groups", GroupEdit{}, ID{}},
	{"PATCH /groups/{id}", GroupEdit{}, Access{}},
	{"POST /groups/{id}/remove", RemoveGroup{}, Access{}},
	{"POST /profiles", NewProfile{}, Access{}},
	{"PATCH /profiles/{id}", ProfileEdit{}, Access{}},
	{"DELETE /profiles/{id}", None{}, Access{}},
	{"POST /profiles/{id}/replace", None{}, Access{}},
	{"GET /profiles/{id}/links", None{}, []Link{}},
	{"GET /profiles/{id}/page", None{}, QR{}},
	{"POST /profiles/{id}/phones", Phone{}, PhoneFile{}},
	{"GET /profiles/{id}/arrived", None{}, Arrived{}}, // answers when somebody has connected, or after a while

	{"GET /settings", None{}, Settings{}},
	{"POST /settings/password", NewPassword{}, None{}},
	{"GET /settings/app", None{}, AppSetup{}},
	{"POST /settings/app", Code{}, Session{}},
	{"POST /settings/app/off", Code{}, Session{}},
	{"POST /settings/spare-codes", Code{}, SpareCodes{}},
	{"POST /settings/language", Language{}, None{}},
	{"POST /settings/log-out", SessionID{}, None{}},
	{"GET /keys", None{}, []ProgramKey{}},
	{"POST /keys", NewKey{}, Secret{}},
	{"POST /keys/delete", SessionID{}, None{}},
	{"POST /settings/telegram", Token{}, None{}},
	{"POST /settings/webhook", Webhook{}, Secret{}},
	{"POST /settings/notices", Notices{}, None{}},
	{"POST /settings/test", None{}, None{}}, // sends a message to see that it comes
	{"POST /settings/backup-password", BackupPassword{}, None{}},
	{"POST /settings/backup", None{}, None{}}, // makes one now
	{"POST /settings/take-backup", TakeBackup{}, File{}},
	{"POST /setup/restore", Restore{}, None{}},
	{"GET /journal", None{}, []Event{}}, // the parameter before is the id of the last one that is known
}
