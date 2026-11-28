// Package keyring keeps Soft's secrets in the desktop's keyring: the Secret Service on the session
// bus (GNOME Keyring, KWallet, KeePassXC), over D-Bus (docs/SPEC.md §7.6, D21). Each secret is an
// item of its own: the Claude API key, the GitHub token, the token of each GitHub profile and the
// Android signing key. A secret is read when it is needed
// and kept nowhere else; no error of this package holds it.
package keyring

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/godbus/dbus/v5"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of this package's errors.
const (
	TagNoBus               = "KeyringNoBus"
	TagConnectFailed       = "KeyringConnectFailed"
	TagUnavailable         = "KeyringUnavailable"
	TagOpenSessionFailed   = "KeyringOpenSessionFailed"
	TagSearchFailed        = "KeyringSearchFailed"
	TagUnlockFailed        = "KeyringUnlockFailed"
	TagPromptWatchFailed   = "KeyringPromptWatchFailed"
	TagPromptFailed        = "KeyringPromptFailed"
	TagPromptCancelled     = "KeyringPromptCancelled"
	TagPromptTimedOut      = "KeyringPromptTimedOut"
	TagPromptAnswerInvalid = "KeyringPromptAnswerInvalid"
	TagDismissed           = "KeyringDismissed"
	TagGetSecretFailed     = "KeyringGetSecretFailed"
	TagSecretUnreadable    = "KeyringSecretUnreadable"
	TagReadAliasFailed     = "KeyringReadAliasFailed"
	TagNoCollection        = "KeyringNoCollection"
	TagCreateItemFailed    = "KeyringCreateItemFailed"
	TagDeleteFailed        = "KeyringDeleteFailed"
	TagKeyMissing          = "KeyMissing"
	TagKeyInvalid          = "KeyInvalid"
	TagSigningKeyInvalid   = "KeyringSigningKeyInvalid"
)

// MaxKeyRunes is the longest key Soft stores.
const MaxKeyRunes = 1000

// MaxPEMBytes is the longest PEM text Soft stores: the Android signing key and its certificate.
const MaxPEMBytes = 32 << 10

// The names of the Secret Service API.
const (
	serviceName                       = "org.freedesktop.secrets"
	servicePath       dbus.ObjectPath = "/org/freedesktop/secrets"
	ifaceService                      = "org.freedesktop.Secret.Service"
	ifaceCollection                   = "org.freedesktop.Secret.Collection"
	ifaceItem                         = "org.freedesktop.Secret.Item"
	ifacePrompt                       = "org.freedesktop.Secret.Prompt"
	ifaceSession                      = "org.freedesktop.Secret.Session"
	propLabel                         = "org.freedesktop.Secret.Item.Label"
	propAttributes                    = "org.freedesktop.Secret.Item.Attributes"
	noObject          dbus.ObjectPath = "/"
	errServiceUnknown                 = "org.freedesktop.DBus.Error.ServiceUnknown"
)

// Item is a secret of Soft's in the keyring: its name in the keyring's own windows and the
// service it is found by.
type Item struct {
	label, service string
	// pem says that the secret is PEM text (ValidPEM), not a key (ValidKey).
	pem bool
	// profile is the login, in lower case, of the GitHub profile whose token the item is; empty
	// for the other items.
	profile string
}

// The items of Soft's secrets.
var (
	// ClaudeKey is the Claude API key.
	ClaudeKey = Item{label: "Soft: Claude API key", service: "claude-api"}
	// GitHubToken is the GitHub token of Discover.
	GitHubToken = Item{label: "Soft: GitHub token", service: "github-token"}
	// AndroidSigning is the key that signs the APKs, with its certificate, as PEM (docs/SPEC.md
	// §21.3).
	AndroidSigning = Item{label: "Soft: Android signing key", service: "android-signing", pem: true}
)

// GitHubProfileToken is the item of the token of a GitHub profile of Discover (docs/SPEC.md §7.6,
// §22.4): one item for each login, found by the login in lower case. The login is the caller's to
// check.
func GitHubProfileToken(login string) Item {
	return Item{label: "Soft: GitHub token of " + login, service: "github-profile-token", profile: strings.ToLower(login)}
}

// valid says whether a secret may be stored in the item.
func (i Item) valid(secret string) bool {
	if i.pem {
		return ValidPEM(secret)
	}
	return ValidKey(secret)
}

// attributes are what the item is found by.
func (i Item) attributes() map[string]string {
	attrs := map[string]string{"application": "soft", "service": i.service}
	if i.profile != "" {
		attrs["profile"] = i.profile
	}
	return attrs
}

// secret is a secret as the Secret Service sends it: (oayays).
type secret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

// errPromptTimeout is the cause of the end of a prompt's wait that PromptTimeout ended. A
// standard error, not an *errors.Error: it is compared, never returned.
var errPromptTimeout = stdErrorText("the keyring's prompt was not answered in time")

// stdErrorText is an error that is only a text.
type stdErrorText string

// Error returns the text.
func (e stdErrorText) Error() string { return string(e) }

// PromptTimeout is how long Soft waits for the answer to a prompt of the keyring (its password,
// when it is locked) before it gives up and dismisses the prompt: a prompt that the desktop does
// not show must not leave an operation waiting for ever.
const PromptTimeout = 2 * time.Minute

// Keyring is one item of the Secret Service of one session bus.
type Keyring struct {
	address string
	item    Item
	// promptTimeout is PromptTimeout; tests make it shorter.
	promptTimeout time.Duration
}

// New returns the Claude API key's item of the keyring of the session bus that the environment
// names (DBUS_SESSION_BUS_ADDRESS); the process's own environment is not read.
func New(env storage.Env) Keyring {
	return Keyring{address: env["DBUS_SESSION_BUS_ADDRESS"], item: ClaudeKey, promptTimeout: PromptTimeout}
}

// For returns the same keyring working on another item.
func (k Keyring) For(item Item) Keyring {
	k.item = item
	return k
}

// ValidKey says whether a key is one Soft stores: 1 to MaxKeyRunes characters, none of them a
// space or a control character.
func ValidKey(key string) bool {
	n := 0
	for _, r := range key {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == unicode.ReplacementChar {
			return false
		}
		n++
	}
	return n >= 1 && n <= MaxKeyRunes
}

// ValidPEM says whether a text is one Soft stores as PEM: 1 to MaxPEMBytes bytes of printable
// ASCII, in lines. What the blocks hold is the reader's to check.
func ValidPEM(text string) bool {
	if len(text) == 0 || len(text) > MaxPEMBytes {
		return false
	}
	for i := 0; i < len(text); i++ {
		if c := text[i]; c != '\n' && (c < ' ' || c > '~') {
			return false
		}
	}
	return true
}

// Status says whether a key is stored, without reading it.
func (k Keyring) Status(ctx context.Context) (bool, error) {
	s, err := k.open(ctx)
	if err != nil {
		return false, err
	}
	defer s.close()
	unlocked, locked, err := s.search(ctx, k.item)
	if err != nil {
		return false, err
	}
	return len(unlocked)+len(locked) > 0, nil
}

// Get returns the stored key, unlocking the keyring through its prompt when it is locked.
func (k Keyring) Get(ctx context.Context) (string, error) {
	s, err := k.open(ctx)
	if err != nil {
		return "", err
	}
	defer s.close()
	unlocked, locked, err := s.search(ctx, k.item)
	if err != nil {
		return "", err
	}
	var item dbus.ObjectPath
	switch {
	case len(unlocked) > 0:
		item = unlocked[0]
	case len(locked) > 0:
		item = locked[0]
		if err := s.unlock(ctx, []dbus.ObjectPath{item}); err != nil {
			return "", err
		}
	default:
		return "", errors.New(TagKeyMissing, "the secret is not stored in the keyring", "item", k.item.label)
	}
	var sec secret
	if err := s.conn.Object(serviceName, item).CallWithContext(ctx, ifaceItem+".GetSecret", 0, s.path).Store(&sec); err != nil {
		return "", errors.NewErr(TagGetSecretFailed, err).SetMetadata("item", string(item))
	}
	key := string(sec.Value)
	if !k.item.valid(key) {
		return "", errors.New(TagSecretUnreadable, "the key in the keyring is not one Soft can use; store it again", "item", string(item))
	}
	return key, nil
}

// Set stores the key in the keyring's default collection, replacing the one stored before.
func (k Keyring) Set(ctx context.Context, key string) error {
	switch {
	case k.item.pem && !ValidPEM(key):
		return errors.New(TagSigningKeyInvalid, "a signing key is PEM text of at most 32 KiB")
	case !k.item.valid(key):
		return errors.New(TagKeyInvalid, "a key is 1 to 1000 characters without spaces or control characters")
	}
	s, err := k.open(ctx)
	if err != nil {
		return err
	}
	defer s.close()
	var collection dbus.ObjectPath
	if err := s.service().CallWithContext(ctx, ifaceService+".ReadAlias", 0, "default").Store(&collection); err != nil {
		return errors.NewErr(TagReadAliasFailed, err)
	}
	if collection == noObject {
		return errors.New(TagNoCollection, "the keyring has no default collection")
	}
	if err := s.unlock(ctx, []dbus.ObjectPath{collection}); err != nil {
		return err
	}
	props := map[string]dbus.Variant{
		propLabel:      dbus.MakeVariant(k.item.label),
		propAttributes: dbus.MakeVariant(k.item.attributes()),
	}
	sec := secret{Session: s.path, Parameters: []byte{}, Value: []byte(key), ContentType: "text/plain"}
	var item, prompt dbus.ObjectPath
	if err := s.conn.Object(serviceName, collection).CallWithContext(ctx, ifaceCollection+".CreateItem", 0, props, sec, true).Store(&item, &prompt); err != nil {
		return errors.NewErr(TagCreateItemFailed, err).SetMetadata("collection", string(collection))
	}
	if prompt != noObject {
		return s.prompt(ctx, prompt)
	}
	return nil
}

// Remove removes the stored key, and says whether there was one.
func (k Keyring) Remove(ctx context.Context) (bool, error) {
	s, err := k.open(ctx)
	if err != nil {
		return false, err
	}
	defer s.close()
	unlocked, locked, err := s.search(ctx, k.item)
	if err != nil {
		return false, err
	}
	if len(locked) > 0 {
		if err := s.unlock(ctx, locked); err != nil {
			return false, err
		}
	}
	for _, item := range append(unlocked, locked...) {
		var prompt dbus.ObjectPath
		if err := s.conn.Object(serviceName, item).CallWithContext(ctx, ifaceItem+".Delete", 0).Store(&prompt); err != nil {
			return false, errors.NewErr(TagDeleteFailed, err).SetMetadata("item", string(item))
		}
		if prompt != noObject {
			if err := s.prompt(ctx, prompt); err != nil {
				return false, err
			}
		}
	}
	return len(unlocked)+len(locked) > 0, nil
}

// session is a connection to the bus with a session of the Secret Service.
type session struct {
	conn          *dbus.Conn
	path          dbus.ObjectPath
	promptTimeout time.Duration
}

// open connects to the bus and opens a session with the plain algorithm: the bus is the user's
// own, so the secret needs no encryption on its way.
func (k Keyring) open(ctx context.Context) (*session, error) {
	if k.address == "" {
		return nil, errors.New(TagNoBus, "there is no session bus: DBUS_SESSION_BUS_ADDRESS is not set")
	}
	conn, err := dbus.Connect(k.address, dbus.WithContext(ctx))
	if err != nil {
		return nil, errors.NewErr(TagConnectFailed, err)
	}
	s := &session{conn: conn, promptTimeout: k.promptTimeout}
	var output dbus.Variant
	err = s.service().CallWithContext(ctx, ifaceService+".OpenSession", 0, "plain", dbus.MakeVariant("")).Store(&output, &s.path)
	if err != nil {
		_ = conn.Close() // the session's error is the one that matters
		var dbusErr dbus.Error
		if errors.As(err, &dbusErr) && dbusErr.Name == errServiceUnknown {
			return nil, errors.NewErr(TagUnavailable, err)
		}
		return nil, errors.NewErr(TagOpenSessionFailed, err)
	}
	return s, nil
}

// close closes the session and the connection. Their errors are lost: the work is done, and the
// service closes a session whose connection went.
func (s *session) close() {
	_ = s.conn.Object(serviceName, s.path).Call(ifaceSession+".Close", 0).Err
	_ = s.conn.Close()
}

// service is the Secret Service's own object.
func (s *session) service() dbus.BusObject {
	return s.conn.Object(serviceName, servicePath)
}

// search finds the items of a secret, unlocked and locked.
func (s *session) search(ctx context.Context, item Item) (unlocked, locked []dbus.ObjectPath, err error) {
	if err := s.service().CallWithContext(ctx, ifaceService+".SearchItems", 0, item.attributes()).Store(&unlocked, &locked); err != nil {
		return nil, nil, errors.NewErr(TagSearchFailed, err)
	}
	return unlocked, locked, nil
}

// unlock unlocks objects, through the service's prompt when it asks for one.
func (s *session) unlock(ctx context.Context, objects []dbus.ObjectPath) error {
	var unlocked []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := s.service().CallWithContext(ctx, ifaceService+".Unlock", 0, objects).Store(&unlocked, &prompt); err != nil {
		return errors.NewErr(TagUnlockFailed, err)
	}
	if prompt == noObject {
		return nil
	}
	return s.prompt(ctx, prompt)
}

// prompt shows a prompt of the service (the desktop draws it) and waits until it is completed.
func (s *session) prompt(ctx context.Context, path dbus.ObjectPath) error {
	ctx, cancel := context.WithTimeoutCause(ctx, s.promptTimeout, errPromptTimeout)
	defer cancel()
	signals := make(chan *dbus.Signal, 8)
	s.conn.Signal(signals)
	defer s.conn.RemoveSignal(signals)
	if err := s.conn.AddMatchSignalContext(ctx, dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(ifacePrompt), dbus.WithMatchMember("Completed")); err != nil {
		return errors.NewErr(TagPromptWatchFailed, err).SetMetadata("prompt", string(path))
	}
	if err := s.conn.Object(serviceName, path).CallWithContext(ctx, ifacePrompt+".Prompt", 0, "").Err; err != nil {
		return errors.NewErr(TagPromptFailed, err).SetMetadata("prompt", string(path))
	}
	for {
		select {
		case <-ctx.Done():
			if context.Cause(ctx) == errPromptTimeout {
				// The prompt goes, so that it does not wait on the desktop for an answer nobody reads.
				_ = s.conn.Object(serviceName, path).Call(ifacePrompt+".Dismiss", 0).Err
				return errors.New(TagPromptTimedOut, "the keyring's prompt was not answered in time", "prompt", string(path), "timeout", s.promptTimeout.String())
			}
			return errors.NewErr(TagPromptCancelled, ctx.Err()).SetMetadata("prompt", string(path))
		case sig := <-signals:
			if sig.Path != path || sig.Name != ifacePrompt+".Completed" {
				continue
			}
			dismissed, ok := false, len(sig.Body) == 2
			if ok {
				dismissed, ok = sig.Body[0].(bool)
			}
			if !ok {
				return errors.New(TagPromptAnswerInvalid, "the keyring's prompt answered something Soft cannot read", "prompt", string(path))
			}
			if dismissed {
				return errors.New(TagDismissed, "the keyring's prompt was dismissed", "prompt", string(path))
			}
			return nil
		}
	}
}
