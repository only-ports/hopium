// Package geo reads geosite.dat and geoip.dat, the lists of sites and addresses that come with Xray.
package geo

import (
	"encoding/binary"
	"net/netip"
	"slices"
	"strings"
)

// Site is one line of a list of sites.
type Site struct {
	Kind  string // keyword, regexp, domain or full
	Value string
}

var kinds = []string{"keyword", "regexp", "domain", "full"} // as the format numbers them

// fields calls read for every field of a message: numbers come as n, everything else as bytes. The format is the one of
// Protocol Buffers.
func fields(b []byte, read func(field int, n uint64, data []byte) bool) {
	for len(b) > 0 {
		key, size := binary.Uvarint(b)
		if size <= 0 {
			return
		}
		b = b[size:]
		n, size := binary.Uvarint(b)
		if size <= 0 {
			return
		}
		b = b[size:]
		var data []byte
		if key&7 == 2 {
			if n > uint64(len(b)) {
				return
			}
			data, b = b[:n], b[n:]
		}
		if !read(int(key>>3), n, data) {
			return
		}
	}
}

// Names returns the names of all lists in a file, in small letters.
func Names(file []byte) []string {
	var out []string
	fields(file, func(_ int, _ uint64, list []byte) bool {
		out = append(out, name(list))
		return true
	})
	slices.Sort(out)
	return out
}

func name(list []byte) string {
	out := ""
	fields(list, func(field int, _ uint64, data []byte) bool {
		if field == 1 {
			out = strings.ToLower(string(data))
		}
		return field != 1
	})
	return out
}

// find calls read for every line of a list. It returns false when there is no such list.
func find(file []byte, wanted string, read func(line []byte)) bool {
	found := false
	fields(file, func(_ int, _ uint64, list []byte) bool {
		if !strings.EqualFold(name(list), wanted) {
			return true
		}
		found = true
		fields(list, func(field int, _ uint64, line []byte) bool {
			if field == 2 {
				read(line)
			}
			return true
		})
		return false
	})
	return found
}

// Sites returns a list from geosite.dat. The name may end with an attribute, like google@ads or google@!cn.
func Sites(file []byte, wanted string) ([]Site, bool) {
	wanted, attribute, _ := strings.Cut(wanted, "@")
	attribute, without := strings.CutPrefix(attribute, "!")
	var out []Site
	ok := find(file, wanted, func(line []byte) {
		s := Site{Kind: kinds[0]} // zero is not written
		has := false
		fields(line, func(field int, n uint64, data []byte) bool {
			switch {
			case field == 1 && n < uint64(len(kinds)):
				s.Kind = kinds[n]
			case field == 2:
				s.Value = string(data)
			case field == 3:
				has = has || strings.EqualFold(name(data), attribute)
			}
			return true
		})
		if attribute == "" || has != without {
			out = append(out, s)
		}
	})
	return out, ok
}

// Networks returns a list from geoip.dat.
func Networks(file []byte, wanted string) ([]netip.Prefix, bool) {
	var out []netip.Prefix
	ok := find(file, wanted, func(line []byte) {
		var address netip.Addr
		bits := 0
		fields(line, func(field int, n uint64, data []byte) bool {
			if field == 1 {
				address, _ = netip.AddrFromSlice(data)
			} else if field == 2 {
				bits = int(n)
			}
			return true
		})
		if p := netip.PrefixFrom(address, bits); p.IsValid() {
			out = append(out, p)
		}
	})
	return out, ok
}
