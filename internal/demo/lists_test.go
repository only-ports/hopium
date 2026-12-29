package demo

import (
	"testing"

	"github.com/only-ports/hopium/internal/geo"
)

func TestReadyLists(t *testing.T) {
	if sites, ok := geo.Sites(lists["geosite.dat"], "youtube"); !ok || len(sites) != 1 || sites[0].Value != "youtube.com" {
		t.Error(sites, ok)
	}
	if names := geo.Names(lists["geosite.dat"]); len(names) != 2 {
		t.Error(names)
	}
	if networks, ok := geo.Networks(lists["geoip.dat"], "test"); !ok || len(networks) != 1 || networks[0].String() != "203.0.113.0/24" {
		t.Error(networks, ok)
	}
}
