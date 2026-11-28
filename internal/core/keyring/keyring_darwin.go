package keyring

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// EnvKeychain names a keychain file that replaces the user's login keychain; tests give one of
// their own (docs/SPEC.md §18.1).
const EnvKeychain = "SOFT_KEYCHAIN"

// The Tags of the errors of the keychain of macOS; the others are this package's shared ones.
const (
	TagNoHome          = "KeychainNoHome"
	TagKeychainMissing = "KeychainMissing"
	TagStatusTimedOut  = "KeychainStatusTimedOut"
	TagStatusFailed    = "KeychainStatusFailed"
	TagGetTimedOut     = "KeychainGetTimedOut"
	TagSetTimedOut     = "KeychainSetTimedOut"
	TagNotKept         = "KeychainNotKept"
	TagRemoveTimedOut  = "KeychainRemoveTimedOut"
)

// securityTool is Apple's tool for the keychains.
const securityTool = "/usr/bin/security"

// notFound is the status with which the security tool says that no item was found.
const notFound = 44

// maxToolOutput bounds what is read of the security tool's output: a secret, in base64.
const maxToolOutput = 64 << 10

// Keyring is one item of a keychain of macOS: the user's login keychain, else the one that
// SOFT_KEYCHAIN names. Each item is a generic password whose service is "soft.<service>" and
// whose account is the profile's login (or "soft"), labelled as on Linux. The secret is kept in
// base64, so that a PEM text with its lines is one word for the tool; it reaches the tool on its
// standard input, never on its command line, which other users can see.
type Keyring struct {
	keychain string
	item     Item
	// tool is the security tool; tests give a fake.
	tool string
	// promptTimeout is PromptTimeout; tests make it shorter.
	promptTimeout time.Duration
}

// New returns the Claude API key's item of the login keychain of the user whose home the
// environment names (HOME), or of the keychain that SOFT_KEYCHAIN names; the process's own
// environment is not read.
func New(env storage.Env) Keyring {
	keychain := env[EnvKeychain]
	if keychain == "" && filepath.IsAbs(env["HOME"]) {
		keychain = filepath.Join(env["HOME"], "Library", "Keychains", "login.keychain-db")
	}
	return Keyring{keychain: keychain, item: ClaudeKey, tool: securityTool, promptTimeout: PromptTimeout}
}

// For returns the same keyring working on another item.
func (k Keyring) For(item Item) Keyring {
	k.item = item
	return k
}

// service and account are what the item is found by.
func (i Item) service_() string { return "soft." + i.service }

func (i Item) account() string {
	if i.profile != "" {
		return i.profile
	}
	return "soft"
}

// quotedWord writes a word for the security tool's interactive mode, which reads its commands
// from standard input: in double quotes, with every character that could end it left out. Soft's
// words (services, logins, labels, base64) never hold one.
func quotedWord(s string) string {
	return `"` + strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, s) + `"`
}

// toolResult is what a run of the security tool gave.
type toolResult struct {
	stdout   []byte
	stderr   string
	status   int
	err      error
	timedOut bool
}

// run runs the security tool with args (and stdin, when given) and waits at most the prompt's
// time: a keychain that is locked shows its prompt, which nobody may answer.
func (k Keyring) run(ctx context.Context, stdin string, args ...string) toolResult {
	ctx, cancel := context.WithTimeoutCause(ctx, k.promptTimeout, errPromptTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, k.tool, args...)
	cmd.WaitDelay = time.Second
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	r := toolResult{stdout: stdout.Bytes(), stderr: sanitize.Display(strings.TrimSpace(stderr.String()), 500), err: err}
	if stdout.Len() > maxToolOutput {
		r.stdout = nil
	}
	if context.Cause(ctx) == errPromptTimeout {
		r.timedOut = true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		r.status = exitErr.ExitCode()
	}
	return r
}

// ready fails when there is no keychain to work in.
func (k Keyring) ready() error {
	if k.keychain == "" {
		return errors.New(TagNoHome, "Soft does not know the login keychain: HOME is not set")
	}
	if _, err := os.Stat(k.keychain); err != nil {
		return errors.NewErr(TagKeychainMissing, err).SetMetadata("keychain", k.keychain)
	}
	return nil
}

// find runs find-generic-password for the item, with -w when the secret is wanted.
func (k Keyring) find(ctx context.Context, secret bool) toolResult {
	args := []string{"find-generic-password", "-s", k.item.service_(), "-a", k.item.account()}
	if secret {
		args = append(args, "-w")
	}
	return k.run(ctx, "", append(args, k.keychain)...)
}

// Status says whether a key is stored, without reading it.
func (k Keyring) Status(ctx context.Context) (bool, error) {
	if err := k.ready(); err != nil {
		return false, err
	}
	r := k.find(ctx, false)
	switch {
	case r.timedOut:
		return false, errors.New(TagStatusTimedOut, "the keychain did not answer in time", "timeout", k.promptTimeout.String())
	case r.err == nil:
		return true, nil
	case r.status == notFound:
		return false, nil
	}
	return false, errors.NewErr(TagStatusFailed, r.err).SetMetadata("output", r.stderr)
}

// Get returns the stored key; macOS asks for the keychain's password when it is locked.
func (k Keyring) Get(ctx context.Context) (string, error) {
	if err := k.ready(); err != nil {
		return "", err
	}
	r := k.find(ctx, true)
	switch {
	case r.timedOut:
		return "", errors.New(TagGetTimedOut, "the keychain's prompt was not answered in time", "timeout", k.promptTimeout.String())
	case r.status == notFound:
		return "", errors.New(TagKeyMissing, "the secret is not stored in the keyring", "item", k.item.label)
	case r.err != nil:
		return "", errors.NewErr(TagGetSecretFailed, r.err).SetMetadata("output", r.stderr)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(r.stdout)))
	key := string(raw)
	if err != nil || !k.item.valid(key) {
		return "", errors.New(TagSecretUnreadable, "the key in the keychain is not one Soft can use; store it again", "item", k.item.label)
	}
	return key, nil
}

// Set stores the key in the keychain, replacing the one stored before.
func (k Keyring) Set(ctx context.Context, key string) error {
	switch {
	case k.item.pem && !ValidPEM(key):
		return errors.New(TagSigningKeyInvalid, "a signing key is PEM text of at most 32 KiB")
	case !k.item.valid(key):
		return errors.New(TagKeyInvalid, "a key is 1 to 1000 characters without spaces or control characters")
	}
	if err := k.ready(); err != nil {
		return err
	}
	line := strings.Join([]string{"add-generic-password", "-U",
		"-s", quotedWord(k.item.service_()), "-a", quotedWord(k.item.account()), "-l", quotedWord(k.item.label),
		"-w", quotedWord(base64.StdEncoding.EncodeToString([]byte(key))), quotedWord(k.keychain)}, " ") + "\n"
	r := k.run(ctx, line, "-i")
	switch {
	case r.timedOut:
		return errors.New(TagSetTimedOut, "the keychain's prompt was not answered in time", "timeout", k.promptTimeout.String())
	case r.err != nil:
		return errors.NewErr(TagCreateItemFailed, r.err).SetMetadata("output", r.stderr)
	}
	// The tool's interactive mode ends well whatever its command did: the item says it.
	stored, err := k.Status(ctx)
	if err != nil {
		return err
	}
	if !stored {
		return errors.New(TagNotKept, "the keychain did not keep the secret", "output", r.stderr)
	}
	return nil
}

// Remove removes the stored key, and says whether there was one.
func (k Keyring) Remove(ctx context.Context) (bool, error) {
	if err := k.ready(); err != nil {
		return false, err
	}
	removed := false
	for range 8 { // an item stored twice (by hand) goes too; 8 is plenty
		r := k.run(ctx, "", "delete-generic-password", "-s", k.item.service_(), "-a", k.item.account(), k.keychain)
		switch {
		case r.timedOut:
			return removed, errors.New(TagRemoveTimedOut, "the keychain's prompt was not answered in time", "timeout", k.promptTimeout.String())
		case r.status == notFound:
			return removed, nil
		case r.err != nil:
			return removed, errors.NewErr(TagDeleteFailed, r.err).SetMetadata("output", r.stderr)
		}
		removed = true
	}
	return removed, nil
}
