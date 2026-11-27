// Package bus breaks rule 11: only the keyring imports godbus.
package bus

import _ "github.com/godbus/dbus/v5"
