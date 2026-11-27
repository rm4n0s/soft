// Package store may use the database.
package store

import (
	_ "database/sql"

	_ "modernc.org/sqlite"
)
