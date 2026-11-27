// Command tsoft breaks rule 3 twice and imports what it may.
package main

import (
	_ "charm.land/bubbletea/v2"
	_ "github.com/rm4n0s/glutter/widgets"
	_ "github.com/rm4n0s/soft/internal/app"
	_ "github.com/rm4n0s/soft/internal/gui"
	_ "github.com/rm4n0s/soft/internal/tui"
)
