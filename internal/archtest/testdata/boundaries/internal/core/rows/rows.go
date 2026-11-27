// Package rows breaks rule 10: only the store knows the database.
package rows

import (
	_ "database/sql"

	_ "modernc.org/sqlite/lib"
)
