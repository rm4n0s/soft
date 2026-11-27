package app

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/keyring"
	"github.com/rm4n0s/soft/internal/core/storage"
)

func TestKey(t *testing.T) {
	f := newFixture(t)
	a := f.open(t, nil)
	ctx := context.Background()
	const key = "sk-ant-api03-test-key"
	if ok, err := a.KeyStatus(ctx); ok || err != nil {
		t.Fatalf("KeyStatus() = %v, %v", ok, err)
	}
	if err := a.SetKey(ctx, key); err != nil {
		t.Fatal(err)
	}
	if ok, err := a.KeyStatus(ctx); !ok || err != nil {
		t.Fatalf("KeyStatus() after SetKey = %v, %v", ok, err)
	}
	if removed, err := a.RemoveKey(ctx); !removed || err != nil {
		t.Fatalf("RemoveKey() = %v, %v", removed, err)
	}
	if removed, err := a.RemoveKey(ctx); removed || err != nil {
		t.Fatalf("a second RemoveKey() = %v, %v", removed, err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(f.iso.Dirs.LogFile())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), key) {
		t.Error("the key is in the log")
	}
	if !strings.Contains(string(log), "an API key was stored in the keyring") || !strings.Contains(string(log), "the API key was removed") {
		t.Errorf("the log does not say what happened to the key:\n%s", log)
	}
}

func TestKeyFailures(t *testing.T) {
	f := newFixture(t)
	f.keys.err = errors.New("FakeKeyringFailed", "the fake keyring fails")
	a := f.open(t, nil)
	ctx := context.Background()
	_, err := a.KeyStatus(ctx)
	errtest.Route(t, err, "FakeKeyringFailed")
	errtest.Route(t, a.SetKey(ctx, "k"), "FakeKeyringFailed")
	_, err = a.RemoveKey(ctx)
	errtest.Route(t, err, "FakeKeyringFailed")
}

func TestTheDefaultKeyringIsTheEnvironmentsBus(t *testing.T) {
	// Without a session bus in the environment given, the real keyring says so; the process's
	// own bus is never used.
	f := newFixture(t)
	a := f.open(t, func(o *Options) { o.Keyring = nil; o.Env = o.Env.With(storage.Env{"DBUS_SESSION_BUS_ADDRESS": ""}) })
	_, err := a.KeyStatus(context.Background())
	errtest.Route(t, err, "Keyring.Status->Keyring.open."+keyring.TagNoBus)
}
