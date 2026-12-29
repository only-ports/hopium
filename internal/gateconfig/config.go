// Package gateconfig is the file that the panel writes and the gate of a node reads.
package gateconfig

import "time"

// Config is the whole file.
type Config struct {
	Xray    string               `json:"xray"` // the socket of the local Xray for the gate
	Entries []Entry              `json:"entries"`
	Ends    map[string]time.Time `json:"ends"`            // when an access ends, by the name of the profile inside Xray
	Lists   map[string]List      `json:"lists,omitempty"` // by the id of a profile
}

// List is everything a profile can connect to. An app asks for it through an entry of the gate, see docs/list.md.
type List struct {
	ID      string   `json:"id"` // of the profile, different in every fleet
	Title   string   `json:"title"`
	Until   string   `json:"until,omitempty"` // the last day
	Servers []Server `json:"servers"`
}

// Server is an entry of a node for a profile.
type Server struct {
	ID     string   `json:"id"` // node/entry/route, it stays when the settings change
	Title  string   `json:"title"`
	Text   string   `json:"text,omitempty"`   // a link
	Phones []string `json:"phones,omitempty"` // files instead of a link, every phone has its own
}

// Entry is a way in that is served by the gate and not by Xray.
type Entry struct {
	ID       string         `json:"id"`
	Port     int            `json:"port"`
	Settings map[string]any `json:"settings"` // from the template of the protocol
	Users    []User         `json:"users"`
}

// User is a profile at an entry.
type User struct {
	Name     string         `json:"name"`
	Account  string         `json:"account"`  // of the profile in the local Xray
	Settings map[string]any `json:"settings"` // from the template of the protocol
}
