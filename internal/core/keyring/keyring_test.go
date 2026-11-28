package keyring

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

// testKey is a key as the API gives them; it is no real key.
const testKey = "sk-ant-api03-test-0123456789abcdef"

// noKeyIn fails the test when the key is anywhere in the error: its text, message or metadata.
func noKeyIn(t *testing.T, err error, key string) {
	t.Helper()
	if err == nil {
		return
	}
	if strings.Contains(fmt.Sprintf("%v %+v %#v", err, err, err), key) {
		t.Errorf("the key is in the error: %v", err)
	}
	meta := errtest.Route(t, err)
	for k, v := range meta {
		if strings.Contains(fmt.Sprint(v), key) {
			t.Errorf("the key is in the metadata %q", k)
		}
	}
}

func TestValidKey(t *testing.T) {
	for key, want := range map[string]bool{
		testKey: true, "k": true, strings.Repeat("k", MaxKeyRunes): true,
		"": false, " k": false, "k\t": false, "k k": false, "k\u0085": false, strings.Repeat("k", MaxKeyRunes+1): false,
	} {
		if got := ValidKey(key); got != want {
			t.Errorf("ValidKey(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestValidPEM(t *testing.T) {
	for text, want := range map[string]bool{
		"-----BEGIN X-----\nAAAA\n-----END X-----\n": true, "a": true, strings.Repeat("p", MaxPEMBytes): true,
		"": false, "a\tb": false, "a\rb": false, "\x1b[2J": false, "é": false, strings.Repeat("p", MaxPEMBytes+1): false,
	} {
		if got := ValidPEM(text); got != want {
			t.Errorf("ValidPEM(%q) = %v, want %v", text, got, want)
		}
	}
}
