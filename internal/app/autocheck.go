package app

import (
	"time"

	"github.com/rm4n0s/soft/internal/core/settings"
)

// CheckDue says whether updates.check asks a UI for a check now (docs/SPEC.md §13.1): at the
// start for onStart; for daily and weekly when the last such check is that long ago, at the
// start too, so that "once a day" holds across restarts and across the UIs.
func CheckDue(snap settings.Snapshot, now time.Time, atStart bool) bool {
	var every time.Duration
	switch snap.String(settings.UpdatesCheck) {
	case settings.CheckOnStart:
		return atStart
	case settings.CheckDaily:
		every = 24 * time.Hour
	case settings.CheckWeekly:
		every = 7 * 24 * time.Hour
	default:
		return false
	}
	last := snap.LastCheck()
	return last.IsZero() || !now.Before(last.Add(every))
}
