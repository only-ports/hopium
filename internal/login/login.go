// Package login has what proves that somebody is the owner: a password, codes from an app, spare codes, the
// one-time code of a new panel and the pause after mistakes.
package login

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// LeastPassword is how many characters a password needs.
const LeastPassword = 10

// LongEnough tells if a password can be used.
func LongEnough(password string) bool { return utf8.RuneCountInString(password) >= LeastPassword }

// Argon2id with the second recommended set of RFC 9106. One at a time, or many tries at once would take all
// the memory.
const (
	passes   = 3
	memory   = 64 * 1024
	lanes    = 4
	saltSize = 16
	hashSize = 32
)

var one sync.Mutex

var plain = base64.RawStdEncoding

// Hash returns what is kept instead of a password.
func Hash(password string) string {
	salt := random(saltSize)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, passes, lanes,
		plain.EncodeToString(salt), plain.EncodeToString(derive(password, salt, passes, memory, lanes)))
}

func derive(password string, salt []byte, t, m uint32, p uint8) []byte {
	one.Lock()
	defer one.Unlock()
	return argon2.IDKey([]byte(password), salt, t, m, p, hashSize)
}

// Fits tells if a password belongs to a hash.
func Fits(hash, password string) bool {
	var version int
	var t, m uint32
	var p uint8
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	_, err1 := fmt.Sscanf(parts[2]+" "+parts[3], "v=%d m=%d,t=%d,p=%d", &version, &m, &t, &p)
	salt, err2 := plain.DecodeString(parts[4])
	want, err3 := plain.DecodeString(parts[5])
	if err1 != nil || err2 != nil || err3 != nil || version != argon2.Version {
		return false
	}
	return subtle.ConstantTimeCompare(derive(password, salt, t, m, p), want) == 1
}

func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // it never fails
	return b
}

// Codes from an app as in RFC 6238, with the settings every app takes for granted.
const (
	stepTime   = 30
	secretSize = 20
)

// NewSecret makes the secret of an app with codes.
func NewSecret() []byte { return random(secretSize) }

// SecretText is the secret for typing by hand.
func SecretText(secret []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
}

// SecretLink is what the app scans.
func SecretLink(secret []byte) string {
	return "otpauth://totp/Hopium:owner?" + url.Values{"secret": {SecretText(secret)}, "issuer": {"Hopium"}}.Encode()
}

// Step returns the time step a code belongs to. One step to each side is allowed, clocks differ.
func Step(secret []byte, code string, now time.Time) (int64, bool) {
	at := now.Unix() / stepTime
	for _, step := range []int64{at, at - 1, at + 1} {
		if subtle.ConstantTimeCompare([]byte(Code(secret, step)), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// Code is what the app shows during a time step.
func Code(secret []byte, step int64) string {
	h := hmac.New(sha1.New, secret)
	_ = binary.Write(h, binary.BigEndian, step)
	sum := h.Sum(nil)
	at := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[at:at+4])&0x7fffffff%1_000_000)
}

// Letters that nobody confuses with each other.
const (
	firstLetters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	spareLetters = "abcdefghjkmnpqrstuvwxyz23456789"
)

func word(letters string, size int) string {
	out := make([]byte, 0, size)
	for len(out) < size {
		if i := int(random(1)[0]); i < 256/len(letters)*len(letters) { // every letter is as likely
			out = append(out, letters[i%len(letters)])
		}
	}
	return string(out)
}

// NewFirstCode makes the one-time code that a new panel shows in the terminal.
func NewFirstCode() string { return word(firstLetters, 4) + "-" + word(firstLetters, 4) }

// SameCode compares a one-time code with what somebody has typed.
func SameCode(code, typed string) bool {
	return code != "" && subtle.ConstantTimeCompare([]byte(clean(code)), []byte(clean(typed))) == 1
}

func clean(s string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return r
	}, s))
}

// NewSpareCodes makes ten codes that work once instead of the app, and what is kept of them.
func NewSpareCodes() (codes []string, hashes [][]byte) {
	for range 10 {
		code := word(spareLetters, 4) + "-" + word(spareLetters, 4)
		codes, hashes = append(codes, code), append(hashes, SpareHash(code))
	}
	return codes, hashes
}

// SpareHash is what is kept of a spare code. A stolen database is of no use for logging in anyway: the secret of
// the app lies next to it.
func SpareHash(code string) []byte {
	h := sha256.Sum256([]byte(clean(code)))
	return h[:]
}

// NewToken makes what a browser keeps after a login, and the hash of it for the database.
func NewToken() (token string, hash []byte) {
	token = base64.RawURLEncoding.EncodeToString(random(32))
	return token, TokenHash(token)
}

// TokenHash returns the hash of a token.
func TokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

const (
	freeMistakes = 4
	firstPause   = 10 * time.Second
	lastPause    = 10 * time.Minute
)

// Guard slows down whoever guesses. The pause is one for everybody: an address is easy to change.
type Guard struct {
	mu       sync.Mutex
	mistakes int
	until    time.Time
}

// Pause returns how long nobody can try.
func (g *Guard) Pause(now time.Time) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	return max(0, g.until.Sub(now))
}

// Mistake counts a wrong try and returns the pause after it.
func (g *Guard) Mistake(now time.Time) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mistakes++
	over := g.mistakes - freeMistakes
	if over <= 0 {
		return 0
	}
	pause := lastPause
	if over < 7 {
		pause = firstPause << (over - 1)
	}
	g.until = now.Add(pause)
	return pause
}

// Right forgets mistakes after a login.
func (g *Guard) Right() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mistakes, g.until = 0, time.Time{}
}
