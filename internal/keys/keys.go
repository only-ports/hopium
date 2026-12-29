// Package keys makes every key from one random seed, so there is a single file to protect.
// Whoever has the seed has all the keys.
//
// The way keys are made is a promise: another label or another order of its parts would
// replace the keys of everybody. The expected values are in testdata/keys.json.
package keys

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/only-ports/hopium/internal/problem"
)

// Seed is what all keys are made from.
type Seed [32]byte

// NewSeed writes a random seed to a new file.
func NewSeed(path string) (Seed, error) {
	var s Seed
	_, _ = rand.Read(s[:])
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return s, err
	}
	_, err = fmt.Fprintln(f, hex.EncodeToString(s[:]))
	return s, errors.Join(err, f.Sync(), f.Close())
}

// ReadSeed reads the file made by NewSeed.
func ReadSeed(path string) (Seed, error) {
	var s Seed
	data, err := ReadSecret(path)
	if err != nil {
		return s, err
	}
	raw, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(raw) != len(s) {
		return s, problem.New("secret-damaged", "path", path)
	}
	return Seed(raw), nil
}

// ReadSecret reads a file that nobody else may read.
func ReadSecret(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, problem.New("secret-missing", "path", path)
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return nil, problem.New("secret-open", "path", path)
	}
	return os.ReadFile(path)
}

// Scope is whose keys are made. Every part of the label makes other keys.
type Scope struct {
	seed  Seed
	label []string
}

// Entry is for the keys of an entry itself.
func (s Seed) Entry(node, entry string, revision int) Scope {
	return Scope{s, []string{"entry", node, entry, strconv.Itoa(revision)}}
}

// Profile is for the keys of a profile at an entry, one set for every route: a node learns the
// route from the key. The number of the phone is 0 unless the protocol needs a key per phone.
func (s Seed) Profile(node, entry, profile, route string, revision, phone int) Scope {
	return Scope{s, []string{"profile", node, entry, profile, route, strconv.Itoa(revision), strconv.Itoa(phone)}}
}

// Link is for the keys of another node at an entry, one set for every way traffic goes on from here.
func (s Seed) Link(node, entry, from, way string, revision int) Scope {
	return Scope{s, []string{"link", node, entry, from, way, strconv.Itoa(revision)}}
}

// Inside is the password between the Xray and the gate of a node for a link to another one.
func (s Seed) Inside(node, to, way string) string {
	k, _ := Scope{s, []string{"inside", node, to, way}}.Make(Hex, "password")
	return k[""]
}

// Page is the secret part of the address where a profile lies for ordinary apps.
func (s Seed) Page(profile string, revision int) string {
	k, _ := Scope{s, []string{"page", profile, strconv.Itoa(revision)}}.Make(Secret, "path")
	return k[""]
}

// The kind is a part of the label: a public key must not share a byte with a secret one.
func (s Scope) bytes(kind, name string, more ...string) []byte {
	label, _ := json.Marshal(slices.Concat(s.label, []string{kind, name}, more))
	m := hmac.New(sha256.New, s.seed[:])
	m.Write(label)
	return m.Sum(nil)
}

// Kinds of keys a protocol can ask for.
const (
	UUID      = "uuid"
	Hex       = "hex"       // 8 bytes
	Secret    = "secret"    // 32 bytes, base64 for addresses
	X25519    = "x25519"    // a pair, base64 for addresses
	WireGuard = "wireguard" // the same pair in the usual base64
	P256      = "p256"      // the key of a certificate and its pin
)

// Make returns the parts of a key by name. A key of one part has the empty name.
func (s Scope) Make(kind, name string) (map[string]string, error) {
	b := s.bytes(kind, name)
	switch kind {
	case UUID:
		b = b[:16]
		b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
		return map[string]string{"": fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])}, nil
	case Hex:
		return map[string]string{"": hex.EncodeToString(b[:8])}, nil
	case Secret:
		return map[string]string{"": base64.RawURLEncoding.EncodeToString(b)}, nil
	case X25519, WireGuard:
		b[0], b[31] = b[0]&248, b[31]&127|64
		key, err := ecdh.X25519().NewPrivateKey(b)
		if err != nil {
			return nil, err
		}
		code := base64.RawURLEncoding
		if kind == WireGuard {
			code = base64.StdEncoding
		}
		return map[string]string{"private": code.EncodeToString(b), "public": code.EncodeToString(key.PublicKey().Bytes())}, nil
	case P256:
		return s.p256(name)
	}
	return nil, fmt.Errorf("unknown kind of key %q", kind)
}

// Account is how the gate of a node presents a profile to the Xray next to it.
func (s Seed) Account(node, profile, route string, revision int) string {
	k, _ := Scope{s, []string{"account", node, profile, route, strconv.Itoa(revision)}}.Make(UUID, "id")
	return k[""]
}

func (s Scope) p256(name string) (map[string]string, error) {
	for i := range 100 { // almost any 32 bytes are a valid key
		key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), s.bytes(P256, name, strconv.Itoa(i)))
		if err != nil {
			continue
		}
		private, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, err
		}
		public, err := x509.MarshalPKIXPublicKey(key.Public())
		if err != nil {
			return nil, err
		}
		pin := sha256.Sum256(public)
		return map[string]string{"private": base64.StdEncoding.EncodeToString(private), "pin": base64.RawURLEncoding.EncodeToString(pin[:])}, nil
	}
	return nil, errors.New("no valid key")
}

// Bits of an address inside a tunnel, 24 together: 10.0.0.0/8.
const (
	profileBits = 14
	routeBits   = 6
	phoneBits   = 3

	// MaxPhone leaves the last address of the network free, it means everybody.
	MaxPhone = 1<<phoneBits - 2
)

// TunnelAddress returns the address of a phone inside a tunnel. It rests on permanent numbers,
// so nobody's address moves when others come and go. An even and an odd revision have different
// ones, so that both may live side by side while keys are replaced.
func TunnelAddress(profile, route, phone, revision int) (netip.Addr, error) {
	if profile < 1 || profile >= 1<<profileBits || route < 1 || route >= 1<<routeBits || phone < 0 || phone > MaxPhone {
		return netip.Addr{}, fmt.Errorf("no address for profile %d, route %d, phone %d", profile, route, phone)
	}
	n := profile<<(routeBits+phoneBits+1) | route<<(phoneBits+1) | phone<<1 | revision&1
	return netip.AddrFrom4([4]byte{10, byte(n >> 16), byte(n >> 8), byte(n)}), nil
}
