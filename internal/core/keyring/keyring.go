// Package keyring keeps Soft's secrets in the desktop's keyring: on Linux the Secret Service on the
// session bus (GNOME Keyring, KWallet, KeePassXC), over D-Bus (docs/SPEC.md §7.6, D21); on macOS
// the user's login keychain, through Apple's security tool (D48). Each secret is an
// item of its own: the Claude API key, the GitHub token, the token of each GitHub profile and the
// Android signing key. A secret is read when it is needed
// and kept nowhere else; no error of this package holds it.
package keyring

import (
	"strings"
	"time"
	"unicode"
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

// PromptTimeout is how long Soft waits for the answer to a prompt of the keyring (its password,
// when it is locked) before it gives up and dismisses the prompt: a prompt that the desktop does
// not show must not leave an operation waiting for ever.
const PromptTimeout = 2 * time.Minute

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

// errPromptTimeout is the cause of the end of a prompt's wait that PromptTimeout ended. A
// standard error, not an *errors.Error: it is compared, never returned.
var errPromptTimeout = stdErrorText("the keyring's prompt was not answered in time")

// stdErrorText is an error that is only a text.
type stdErrorText string

// Error returns the text.
func (e stdErrorText) Error() string { return string(e) }
