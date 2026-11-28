package app

import "github.com/rm4n0s/soft/internal/core/keyring"

// noKeyringRoute is the route of the error of the real keyring when the environment has none: the
// test's HOME has no login keychain.
const noKeyringRoute = "Keyring.Status->Keyring.ready." + keyring.TagKeychainMissing
