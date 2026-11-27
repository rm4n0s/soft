// Package bus breaks rule 11: only the keyring imports godbus, and only the Claude client the SDK.
package bus

import (
	_ "github.com/anthropics/anthropic-sdk-go/v2/option"
	_ "github.com/godbus/dbus/v5"
)
