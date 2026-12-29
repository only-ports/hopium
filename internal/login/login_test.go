package login

import (
	"strings"
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	hash := Hash("correct horse")
	if !Fits(hash, "correct horse") || Fits(hash, "correct horsf") || Fits("", "") || Fits("$argon2id$v=19$m=1$x", "") {
		t.Error("the password")
	}
	if hash == Hash("correct horse") {
		t.Error("no salt")
	}
	if LongEnough("123456789") || !LongEnough("κωδικός123") {
		t.Error("the length counts characters")
	}
}

// Values from RFC 6238, the last six digits of them.
func TestCode(t *testing.T) {
	secret := []byte("12345678901234567890")
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 20000000000: "353130"} {
		if got := Code(secret, at/30); got != want {
			t.Errorf("%d: %s", at, got)
		}
		for shift, ok := range map[int64]bool{0: true, 30: true, -30: true, 90: false, -90: false} {
			if _, got := Step(secret, want, time.Unix(at+shift, 0)); got != ok {
				t.Errorf("%d, the clock is wrong by %d: %v", at, shift, got)
			}
		}
	}
	if text := SecretText(secret); text != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" || !strings.Contains(SecretLink(secret), "secret="+text) {
		t.Error(text, SecretLink(secret))
	}
}

func TestTypedCodes(t *testing.T) {
	code := NewFirstCode()
	if len(code) != 9 || !SameCode(code, strings.ToLower(strings.Replace(code, "-", " ", 1))) || SameCode(code, code[:8]) || SameCode("", "") {
		t.Error(code)
	}
	codes, hashes := NewSpareCodes()
	if len(codes) != 10 || string(SpareHash(strings.ToUpper(codes[3]))) != string(hashes[3]) || codes[0] == codes[1] {
		t.Error(codes)
	}
}

func TestGuard(t *testing.T) {
	var g Guard
	now := time.Unix(0, 0)
	var pauses []time.Duration
	for range 12 {
		pauses = append(pauses, g.Mistake(now)/time.Second)
	}
	for i, want := range []time.Duration{0, 0, 0, 0, 10, 20, 40, 80, 160, 320, 600, 600} {
		if pauses[i] != want {
			t.Fatal(pauses)
		}
	}
	if g.Pause(now.Add(9*time.Minute)) != time.Minute || g.Pause(now.Add(time.Hour)) != 0 {
		t.Error("the pause")
	}
	g.Right()
	if g.Pause(now) != 0 || g.Mistake(now) != 0 {
		t.Error("a login forgets mistakes")
	}
}
