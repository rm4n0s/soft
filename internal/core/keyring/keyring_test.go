package keyring

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/storage"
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

func TestSetGetReplaceRemove(t *testing.T) {
	f, k := newFake(t)
	ctx := ctxFor(t)
	if ok, err := k.Status(ctx); ok || err != nil {
		t.Fatalf("Status() before = %v, %v", ok, err)
	}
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
	f.mu.Lock()
	n := len(f.items)
	var item *fakeItem
	for _, i := range f.items {
		item = i
	}
	f.mu.Unlock()
	if n != 1 || item.label != ClaudeKey.label || item.attrs["application"] != "soft" || item.attrs["service"] != "claude-api" {
		t.Errorf("the keyring holds %d items, the last %+v", n, item)
	}
	if removed, err := k.Remove(ctx); !removed || err != nil {
		t.Fatalf("Remove() = %v, %v", removed, err)
	}
	if removed, err := k.Remove(ctx); removed || err != nil {
		t.Fatalf("a second Remove() = %v, %v", removed, err)
	}
	_, err := k.Get(ctx)
	errtest.Route(t, err, "Keyring.Get.KeyMissing")
	// Every session that was opened was closed.
	calls := f.callList()
	opened, closed := 0, 0
	for _, c := range calls {
		switch c {
		case "OpenSession":
			opened++
		case "Close":
			closed++
		}
	}
	if opened == 0 || opened != closed {
		t.Errorf("%d sessions opened, %d closed", opened, closed)
	}
}

func TestTheTokenBesideTheKey(t *testing.T) {
	f, k := newFake(t)
	ctx := ctxFor(t)
	token := k.For(GitHubToken)
	if err := k.Set(ctx, testKey); err != nil {
		t.Fatal(err)
	}
	if ok, err := token.Status(ctx); ok || err != nil {
		t.Fatalf("the token's Status() with only a key = %v, %v", ok, err)
	}
	_, err := token.Get(ctx)
	meta := errtest.Route(t, err, "Keyring.Get.KeyMissing")
	if meta["item"] != "Soft: GitHub token" {
		t.Errorf("the missing item is %q", meta["item"])
	}
	if err := token.Set(ctx, "ghp_token"); err != nil {
		t.Fatal(err)
	}
	if got, err := token.Get(ctx); got != "ghp_token" || err != nil {
		t.Fatalf("the token's Get() = %q, %v", got, err)
	}
	if got, err := k.Get(ctx); got != testKey || err != nil {
		t.Fatalf("the key's Get() beside the token = %q, %v", got, err)
	}
	f.mu.Lock()
	services := map[string]string{}
	for _, i := range f.items {
		services[i.attrs["service"]] = i.label
	}
	f.mu.Unlock()
	if len(services) != 2 || services["github-token"] != "Soft: GitHub token" || services["claude-api"] != "Soft: Claude API key" {
		t.Errorf("the keyring holds %q", services)
	}
	if removed, err := token.Remove(ctx); !removed || err != nil {
		t.Fatalf("the token's Remove() = %v, %v", removed, err)
	}
	if got, err := k.Get(ctx); got != testKey || err != nil {
		t.Fatalf("removing the token removed the key: %q, %v", got, err)
	}
}

func TestStatusDoesNotReadTheSecret(t *testing.T) {
	f, k := newFake(t)
	f.put(t, testKey)
	ctx := ctxFor(t)
	if ok, err := k.Status(ctx); !ok || err != nil {
		t.Fatalf("Status() = %v, %v", ok, err)
	}
	f.set(func(f *fakeSecrets) { f.locked = true })
	if ok, err := k.Status(ctx); !ok || err != nil {
		t.Fatalf("Status() of a locked keyring = %v, %v", ok, err)
	}
	if calls := f.callList(); slices.Contains(calls, "GetSecret") || slices.Contains(calls, "Prompt") {
		t.Errorf("Status read the secret or prompted: %v", calls)
	}
}

func TestALockedKeyringIsUnlockedByItsPrompt(t *testing.T) {
	t.Run("get", func(t *testing.T) {
		f, k := newFake(t)
		f.put(t, testKey)
		f.set(func(f *fakeSecrets) { f.locked = true })
		if got, err := k.Get(ctxFor(t)); got != testKey || err != nil {
			t.Fatalf("Get() = %q, %v", got, err)
		}
		if !slices.Contains(f.callList(), "Prompt") {
			t.Error("no prompt was shown")
		}
	})
	t.Run("set", func(t *testing.T) {
		f, k := newFake(t)
		f.set(func(f *fakeSecrets) { f.locked = true })
		if err := k.Set(ctxFor(t), testKey); err != nil {
			t.Fatal(err)
		}
		if got, err := k.Get(ctxFor(t)); got != testKey || err != nil {
			t.Fatalf("Get() = %q, %v", got, err)
		}
	})
	t.Run("remove", func(t *testing.T) {
		f, k := newFake(t)
		f.put(t, testKey)
		f.set(func(f *fakeSecrets) { f.locked = true })
		if removed, err := k.Remove(ctxFor(t)); !removed || err != nil {
			t.Fatalf("Remove() = %v, %v", removed, err)
		}
	})
}

func TestPrompts(t *testing.T) {
	tests := []struct {
		name   string
		change func(f *fakeSecrets)
		route  string
	}{
		{"dismissed", func(f *fakeSecrets) { f.dismiss = true }, "Keyring.Get->session.unlock->session.prompt.KeyringDismissed"},
		{"an answer Soft cannot read", func(f *fakeSecrets) { f.badAnswer = true }, "Keyring.Get->session.unlock->session.prompt.KeyringPromptAnswerInvalid"},
		{"the prompt fails", func(f *fakeSecrets) { f.fail["Prompt"] = true }, "Keyring.Get->session.unlock->session.prompt.KeyringPromptFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, k := newFake(t)
			f.put(t, testKey)
			f.set(func(f *fakeSecrets) { f.locked = true; tt.change(f) })
			_, err := k.Get(ctxFor(t))
			errtest.Route(t, err, tt.route)
		})
	}
	t.Run("a prompt that never ends, until the context does", func(t *testing.T) {
		f, k := newFake(t)
		f.put(t, testKey)
		f.set(func(f *fakeSecrets) { f.locked = true; f.hang = true })
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		_, err := k.Get(ctx)
		errtest.Route(t, err, "Keyring.Get->session.unlock->session.prompt.KeyringPromptCancelled")
	})
	t.Run("a prompt that is not answered in time is dismissed", func(t *testing.T) {
		f, k := newFake(t)
		f.put(t, testKey)
		f.set(func(f *fakeSecrets) { f.locked = true; f.hang = true })
		k.promptTimeout = 200 * time.Millisecond
		err := k.Set(ctxFor(t), "ghp_new")
		errtest.Route(t, err, "Keyring.Set->session.unlock->session.prompt.KeyringPromptTimedOut")
		if !slices.Contains(f.callList(), "Dismiss") {
			t.Errorf("the prompt was not dismissed: %q", f.callList())
		}
		if New(nil).promptTimeout != PromptTimeout {
			t.Errorf("a keyring waits %v for a prompt", New(nil).promptTimeout)
		}
	})
}

func TestFailures(t *testing.T) {
	tests := []struct {
		name  string
		fail  string
		call  func(ctx context.Context, k Keyring) error
		route string
	}{
		{"open a session", "OpenSession", func(ctx context.Context, k Keyring) error { _, err := k.Status(ctx); return err }, "Keyring.Status->Keyring.open.KeyringOpenSessionFailed"},
		{"search", "SearchItems", func(ctx context.Context, k Keyring) error { _, err := k.Get(ctx); return err }, "Keyring.Get->session.search.KeyringSearchFailed"},
		{"unlock", "Unlock", func(ctx context.Context, k Keyring) error { return k.Set(ctx, testKey) }, "Keyring.Set->session.unlock.KeyringUnlockFailed"},
		{"read the alias", "ReadAlias", func(ctx context.Context, k Keyring) error { return k.Set(ctx, testKey) }, "Keyring.Set.KeyringReadAliasFailed"},
		{"create the item", "CreateItem", func(ctx context.Context, k Keyring) error { return k.Set(ctx, testKey) }, "Keyring.Set.KeyringCreateItemFailed"},
		{"get the secret", "GetSecret", func(ctx context.Context, k Keyring) error { _, err := k.Get(ctx); return err }, "Keyring.Get.KeyringGetSecretFailed"},
		{"delete", "Delete", func(ctx context.Context, k Keyring) error { _, err := k.Remove(ctx); return err }, "Keyring.Remove.KeyringDeleteFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, k := newFake(t)
			f.put(t, testKey)
			f.set(func(f *fakeSecrets) { f.fail[tt.fail] = true })
			err := tt.call(ctxFor(t), k)
			errtest.Route(t, err, tt.route)
			noKeyIn(t, err, testKey)
		})
	}
}

func TestRefusals(t *testing.T) {
	t.Run("no session bus", func(t *testing.T) {
		_, err := New(storage.Env{}).Status(context.Background())
		errtest.Route(t, err, "Keyring.Status->Keyring.open.KeyringNoBus")
	})
	t.Run("a bus that is not there", func(t *testing.T) {
		k := New(storage.Env{"DBUS_SESSION_BUS_ADDRESS": "unix:path=" + t.TempDir() + "/none"})
		_, err := k.Get(context.Background())
		errtest.Route(t, err, "Keyring.Get->Keyring.open.KeyringConnectFailed")
	})
	t.Run("no Secret Service on the bus", func(t *testing.T) {
		k := New(storage.Env{"DBUS_SESSION_BUS_ADDRESS": privateBus(t)})
		_, err := k.Status(ctxFor(t))
		errtest.Route(t, err, "Keyring.Status->Keyring.open.KeyringUnavailable")
	})
	t.Run("no default collection", func(t *testing.T) {
		f, k := newFake(t)
		f.set(func(f *fakeSecrets) { f.noAlias = true })
		err := k.Set(ctxFor(t), testKey)
		errtest.Route(t, err, "Keyring.Set.KeyringNoCollection")
	})
	t.Run("a stored key Soft cannot use", func(t *testing.T) {
		f, k := newFake(t)
		f.put(t, "two words")
		_, err := k.Get(ctxFor(t))
		errtest.Route(t, err, "Keyring.Get.KeyringSecretUnreadable")
		noKeyIn(t, err, "two words")
	})
	for _, key := range []string{"", "sk ant", "sk-ant\n", "sk-\x1bant", strings.Repeat("k", MaxKeyRunes+1), "sk-\xffant"} {
		t.Run(fmt.Sprintf("the key %q", key), func(t *testing.T) {
			f, k := newFake(t)
			err := k.Set(ctxFor(t), key)
			errtest.Route(t, err, "Keyring.Set.KeyInvalid")
			if key != "" {
				noKeyIn(t, err, key)
			}
			if calls := f.callList(); len(calls) != 0 {
				t.Errorf("the keyring was asked %v before the key was checked", calls)
			}
		})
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

func TestTheTokenIsChecked(t *testing.T) {
	for _, token := range []string{"", "ghp x", "ghp_x\n", "ghp_\x1bx", strings.Repeat("t", MaxKeyRunes+1)} {
		t.Run(fmt.Sprintf("the token %q", token), func(t *testing.T) {
			f, k := newFake(t)
			err := k.For(GitHubToken).Set(ctxFor(t), token)
			errtest.Route(t, err, "Keyring.Set.KeyInvalid")
			if token != "" {
				noKeyIn(t, err, token)
			}
			if calls := f.callList(); len(calls) != 0 {
				t.Errorf("the keyring was asked %v before the token was checked", calls)
			}
		})
	}
}

func TestTheSigningKeyBesideTheKey(t *testing.T) {
	const pemText = "-----BEGIN PRIVATE KEY-----\nMIIabc+/=\n-----END PRIVATE KEY-----\n-----BEGIN CERTIFICATE-----\nMIIdef\n-----END CERTIFICATE-----\n"
	f, k := newFake(t)
	ctx := ctxFor(t)
	signing := k.For(AndroidSigning)
	if err := k.Set(ctx, testKey); err != nil {
		t.Fatal(err)
	}
	if err := signing.Set(ctx, pemText); err != nil {
		t.Fatal(err)
	}
	if got, err := signing.Get(ctx); got != pemText || err != nil {
		t.Fatalf("the signing key's Get() = %q, %v", got, err)
	}
	if got, err := k.Get(ctx); got != testKey || err != nil {
		t.Fatalf("the Claude key's Get() beside the signing key = %q, %v", got, err)
	}
	f.mu.Lock()
	services := map[string]string{}
	for _, i := range f.items {
		services[i.attrs["service"]] = i.label
	}
	f.mu.Unlock()
	if len(services) != 2 || services["android-signing"] != "Soft: Android signing key" || services["claude-api"] != "Soft: Claude API key" {
		t.Errorf("the keyring holds %q", services)
	}
	// A key with a space, a tab or a line is not a Claude key, and PEM text is not a key.
	if err := k.Set(ctx, pemText); err == nil {
		t.Error("PEM text was stored as the Claude key")
	}
	for _, bad := range []string{"", "pem\x00", "pem\r\n", "café", strings.Repeat("p", MaxPEMBytes+1)} {
		f, k := newFake(t)
		err := k.For(AndroidSigning).Set(ctxFor(t), bad)
		errtest.Route(t, err, "Keyring.Set.KeyringSigningKeyInvalid")
		if bad != "" {
			noKeyIn(t, err, bad)
		}
		if calls := f.callList(); len(calls) != 0 {
			t.Errorf("the keyring was asked %v before the signing key was checked", calls)
		}
	}
	t.Run("a stored signing key Soft cannot use", func(t *testing.T) {
		f, k := newFake(t)
		f.putItem(t, AndroidSigning, "binary\x00")
		_, err := k.For(AndroidSigning).Get(ctxFor(t))
		errtest.Route(t, err, "Keyring.Get.KeyringSecretUnreadable")
	})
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

func TestProfilesTokensApart(t *testing.T) {
	f, k := newFake(t)
	ctx := ctxFor(t)
	global, acme, other := k.For(GitHubToken), k.For(GitHubProfileToken("Acme")), k.For(GitHubProfileToken("other"))
	for _, set := range []struct {
		k      Keyring
		secret string
	}{{global, "ghp_global"}, {acme, "ghp_acme"}, {other, "ghp_other"}} {
		if err := set.k.Set(ctx, set.secret); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name string
		k    Keyring
		want string
	}{
		{"the GitHub token", global, "ghp_global"},
		{"a profile's", acme, "ghp_acme"},
		{"the same profile in other cases", k.For(GitHubProfileToken("ACME")), "ghp_acme"},
		{"another profile's", other, "ghp_other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := tt.k.Get(ctx); got != tt.want || err != nil {
				t.Errorf("Get() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	f.mu.Lock()
	labels := map[string]string{}
	for _, i := range f.items {
		labels[i.attrs["service"]+"/"+i.attrs["profile"]] = i.label
	}
	f.mu.Unlock()
	want := map[string]string{"github-token/": "Soft: GitHub token", "github-profile-token/acme": "Soft: GitHub token of Acme", "github-profile-token/other": "Soft: GitHub token of other"}
	if !reflect.DeepEqual(labels, want) {
		t.Errorf("the keyring holds %q", labels)
	}
	if removed, err := acme.Remove(ctx); !removed || err != nil {
		t.Fatalf("Remove() of a profile's token = %v, %v", removed, err)
	}
	if ok, err := acme.Status(ctx); ok || err != nil {
		t.Errorf("Status() of the removed token = %v, %v", ok, err)
	}
	for _, kept := range []Keyring{global, other} {
		if ok, err := kept.Status(ctx); !ok || err != nil {
			t.Errorf("removing a profile's token removed another: %v, %v", ok, err)
		}
	}
}
