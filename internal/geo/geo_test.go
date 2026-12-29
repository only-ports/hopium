package geo

import (
	"net/netip"
	"slices"
	"testing"
)

func message(field byte, parts ...[]byte) []byte {
	data := slices.Concat(parts...)
	return append([]byte{field<<3 | 2, byte(len(data))}, data...)
}

func number(field, n byte) []byte { return []byte{field << 3, n} }

func TestSites(t *testing.T) {
	file := slices.Concat(
		message(1, message(1, []byte("OTHER"))),
		message(1, message(1, []byte("GOOGLE")),
			message(2, number(1, 2), message(2, []byte("example.org"))),
			message(2, message(2, []byte("word"))),
			message(2, number(1, 3), message(2, []byte("ads.example.org")), message(3, message(1, []byte("ads")), number(2, 1)))),
	)
	if got := Names(file); !slices.Equal(got, []string{"google", "other"}) {
		t.Error(got)
	}
	all := []Site{{"domain", "example.org"}, {"keyword", "word"}, {"full", "ads.example.org"}}
	for wanted, want := range map[string][]Site{"google": all, "google@ads": all[2:], "google@!ads": all[:2]} {
		if got, ok := Sites(file, wanted); !ok || !slices.Equal(got, want) {
			t.Error(wanted, got, ok)
		}
	}
	if _, ok := Sites(file, "nothing"); ok {
		t.Error("found what is not there")
	}
	if got := Names(file[:len(file)-3]); len(got) > 2 {
		t.Error("a damaged file:", got)
	}
}

func TestNetworks(t *testing.T) {
	file := message(1, message(1, []byte("AA")), message(2, message(1, []byte{198, 51, 100, 0}), number(2, 24)))
	if got, ok := Networks(file, "aa"); !ok || !slices.Equal(got, []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")}) {
		t.Error(got, ok)
	}
}
