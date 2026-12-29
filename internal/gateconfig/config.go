// Package gateconfig is the file that the panel writes and the gate of a node reads.
package gateconfig

import "time"

// Config is the whole file.
type Config struct {
	Xray    string               `json:"xray"` // the socket of the local Xray for the gate
	Entries []Entry              `json:"entries"`
	Ends    map[string]time.Time `json:"ends"` // when an access ends, by the name of the profile inside Xray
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
