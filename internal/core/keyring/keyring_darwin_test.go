package keyring

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// testKeychainPassword is the password of testdata/empty.keychain-db, an empty keychain made
// for these tests; it guards nothing.
const testKeychainPassword = "soft-test"

// newKeychain copies the empty test keychain into a folder of the test and unlocks it, so that
// the real security tool works on it without a prompt; the user's keychains are never touched.
func newKeychain(t *testing.T) Keyring {
	t.Helper()
	if _, err := os.Stat(securityTool); err != nil {
		t.Skip("no security tool:", err)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "empty.keychain-db"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "test.keychain-db")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, securityTool, "unlock-keychain", "-p", testKeychainPassword, path).CombinedOutput(); err != nil {
		t.Fatalf("unlock the test keychain: %v: %s", err, out)
	}
	k := New(storage.Env{EnvKeychain: path})
	k.promptTimeout = 20 * time.Second // never a prompt: the keychain is unlocked
	return k
}

// fakeTool gives a keyring whose security tool is a shell script with the body; its keychain
// is a file that exists.
func fakeTool(t *testing.T, body string) Keyring {
	t.Helper()
	dir := t.TempDir()
	keychain := filepath.Join(dir, "fake.keychain-db")
	tool := filepath.Join(dir, "security")
	if err := os.WriteFile(keychain, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tool, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	k := New(storage.Env{EnvKeychain: keychain})
	k.tool = tool
	k.promptTimeout = 10 * time.Second
	return k
}

func TestKeychainSetGetReplaceRemove(t *testing.T) {
	k := newKeychain(t)
	ctx := context.Background()
	if ok, err := k.Status(ctx); ok || err != nil {
		t.Fatalf("Status() before = %v, %v", ok, err)
	}
	_, err := k.Get(ctx)
	errtest.Route(t, err, "Keyring.Get.KeyMissing")
	if err := k.Set(ctx, testKey); err != nil {
		t.Fatal(err)
	}
	if ok, err := k.Status(ctx); !ok || err != nil {
		t.Fatalf("Status() after = %v, %v", ok, err)
	}
	if got, err := k.Get(ctx); got != testKey || err != nil {
		t.Fatalf("Get() = %q, %v", got, err)
	}
	if err := k.Set(ctx, testKey+"-new"); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Get(ctx); got != testKey+"-new" || err != nil {
		t.Fatalf("Get() after replacing = %q, %v", got, err)
	}
	// The item is the one of the spec: its service, account and label.
	out, err := exec.Command(securityTool, "find-generic-password", "-s", "soft.claude-api", "-a", "soft", k.keychain).CombinedOutput()
	if err != nil || !strings.Contains(string(out), `"Soft: Claude API key"`) {
		t.Errorf("the item: %v\n%s", err, out)
	}
	if removed, err := k.Remove(ctx); !removed || err != nil {
		t.Fatalf("Remove() = %v, %v", removed, err)
	}
	if removed, err := k.Remove(ctx); removed || err != nil {
		t.Fatalf("a second Remove() = %v, %v", removed, err)
	}
}

func TestKeychainItemsApart(t *testing.T) {
	const pemText = "-----BEGIN PRIVATE KEY-----\nMIIabc+/=\n-----END PRIVATE KEY-----\n"
	k := newKeychain(t)
	ctx := context.Background()
	items := []struct {
		k      Keyring
		secret string
	}{
		{k, testKey},
		{k.For(AndroidSigning), pemText},
		{k.For(GitHubToken), "ghp_global"},
		{k.For(GitHubProfileToken("Acme")), "ghp_acme"},
		{k.For(GitHubProfileToken("other")), "ghp_other"},
	}
	for _, i := range items {
		if err := i.k.Set(ctx, i.secret); err != nil {
			t.Fatal(err)
		}
	}
	for _, i := range items {
		if got, err := i.k.Get(ctx); got != i.secret || err != nil {
			t.Errorf("%s: Get() = %q, %v", i.k.item.label, got, err)
		}
	}
	if got, err := k.For(GitHubProfileToken("ACME")).Get(ctx); got != "ghp_acme" || err != nil {
		t.Errorf("the profile in other cases: Get() = %q, %v", got, err)
	}
	if removed, err := k.For(GitHubProfileToken("Acme")).Remove(ctx); !removed || err != nil {
		t.Fatalf("Remove() = %v, %v", removed, err)
	}
	if got, err := k.For(GitHubToken).Get(ctx); got != "ghp_global" || err != nil {
		t.Errorf("the GitHub token after a profile's went: %q, %v", got, err)
	}
}

func TestKeychainStoredSecretUnusable(t *testing.T) {
	k := newKeychain(t)
	// Not base64, as a hand might store it.
	if out, err := exec.Command(securityTool, "add-generic-password", "-s", "soft.claude-api", "-a", "soft", "-w", "not base64!", k.keychain).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	_, err := k.Get(context.Background())
	errtest.Route(t, err, "Keyring.Get.KeyringSecretUnreadable")
}

func TestKeychainRefusals(t *testing.T) {
	ctx := context.Background()
	t.Run("no HOME", func(t *testing.T) {
		_, err := New(storage.Env{}).Status(ctx)
		errtest.Route(t, err, "Keyring.Status->Keyring.ready.KeychainNoHome")
	})
	t.Run("no login keychain", func(t *testing.T) {
		_, err := New(storage.Env{"HOME": t.TempDir()}).Get(ctx)
		errtest.Route(t, err, "Keyring.Get->Keyring.ready.KeychainMissing")
	})
	// The key is checked before anything asks the keychain: the tool would fail the test.
	for _, key := range []string{"", "sk ant", "sk-ant\n", strings.Repeat("k", MaxKeyRunes+1)} {
		k := fakeTool(t, "exit 99")
		err := k.Set(ctx, key)
		errtest.Route(t, err, "Keyring.Set.KeyInvalid")
		if key != "" {
			noKeyIn(t, err, key)
		}
	}
	err := fakeTool(t, "exit 99").For(AndroidSigning).Set(ctx, "pem\x00")
	errtest.Route(t, err, "Keyring.Set.KeyringSigningKeyInvalid")
}

func TestKeychainFailures(t *testing.T) {
	const slow = "exec sleep 30"
	status := func(ctx context.Context, k Keyring) error { _, err := k.Status(ctx); return err }
	get := func(ctx context.Context, k Keyring) error { _, err := k.Get(ctx); return err }
	set := func(ctx context.Context, k Keyring) error { return k.Set(ctx, testKey) }
	remove := func(ctx context.Context, k Keyring) error { _, err := k.Remove(ctx); return err }
	tests := []struct {
		name  string
		tool  string
		call  func(ctx context.Context, k Keyring) error
		route string
	}{
		{"status times out", slow, status, "Keyring.Status.KeychainStatusTimedOut"},
		{"status fails", "exit 1", status, "Keyring.Status.KeychainStatusFailed"},
		{"get times out", slow, get, "Keyring.Get.KeychainGetTimedOut"},
		{"get fails", "exit 1", get, "Keyring.Get.KeyringGetSecretFailed"},
		{"set times out", slow, set, "Keyring.Set.KeychainSetTimedOut"},
		{"set fails", "exit 1", set, "Keyring.Set.KeyringCreateItemFailed"},
		{"set is not kept", `case "$1" in -i) cat >/dev/null; exit 0;; *) exit 44;; esac`, set, "Keyring.Set.KeychainNotKept"},
		{"remove times out", slow, remove, "Keyring.Remove.KeychainRemoveTimedOut"},
		{"remove fails", "exit 1", remove, "Keyring.Remove.KeyringDeleteFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k := fakeTool(t, tt.tool)
			if tt.tool == slow {
				k.promptTimeout = 300 * time.Millisecond
			}
			err := tt.call(context.Background(), k)
			errtest.Route(t, err, tt.route)
			noKeyIn(t, err, testKey)
			noKeyIn(t, err, "c2stYW50") // the start of the key in base64
		})
	}
}

func TestTheSecretIsNotOnTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	k := fakeTool(t, `echo "$@" >> `+dir+`/args; case "$1" in -i) cat >> `+dir+`/stdin; exit 0;; *) exit 0;; esac`)
	if err := k.Set(context.Background(), testKey); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(filepath.Join(dir, "args"))
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := os.ReadFile(filepath.Join(dir, "stdin"))
	if err != nil {
		t.Fatal(err)
	}
	const encoded = "c2stYW50LWFwaTAzLXRlc3QtMDEyMzQ1Njc4OWFiY2RlZg=="
	if strings.Contains(string(args), encoded) || strings.Contains(string(args), testKey) {
		t.Errorf("the secret is on a command line: %s", args)
	}
	if !strings.Contains(string(stdin), `-w "`+encoded+`"`) {
		t.Errorf("the standard input is %q", stdin)
	}
}

func TestQuotedWord(t *testing.T) {
	for in, want := range map[string]string{
		"soft.claude-api": `"soft.claude-api"`, `a"b\c` + "\n": `"abc"`, "Soft: GitHub token of Acme": `"Soft: GitHub token of Acme"`,
	} {
		if got := quotedWord(in); got != want {
			t.Errorf("quotedWord(%q) = %s, want %s", in, got, want)
		}
	}
}
