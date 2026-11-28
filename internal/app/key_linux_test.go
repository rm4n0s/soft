package app

import "github.com/rm4n0s/soft/internal/core/keyring"

// noKeyringRoute is the route of the error of the real keyring when the environment has none: no
// session bus.
const noKeyringRoute = "Keyring.Status->Keyring.open." + keyring.TagNoBus
