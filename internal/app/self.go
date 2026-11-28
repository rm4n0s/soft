package app

import (
	"context"

	"github.com/rm4n0s/errors"
)

// TagSoftNotInstalledBySoft is the Tag of an update of Soft that finds none of Soft's programs
// in the list.
const TagSoftNotInstalledBySoft = "SoftNotInstalledBySoft"

// SoftModule is the module of Soft's own programs (docs/SPEC.md §12.8).
const SoftModule = "github.com/rm4n0s/soft"

// SoftNewer is the newer version of Soft that the last check found of Soft's own programs in
// programs; "" when it found none, or none of them is in the list.
func SoftNewer(programs []Program) string {
	for _, p := range programs {
		if p.Module == SoftModule && p.AvailableVersion != "" {
			return p.AvailableVersion
		}
	}
	return ""
}

// UpdateSoft checks Soft's own programs in the list (those of SoftModule) and installs what is
// outdated, as Update does (docs/SPEC.md §12.8, D43); the programs of other modules are not
// touched. A running program keeps running as it was: the new version runs from its next start.
func (a *App) UpdateSoft(ctx context.Context, progress Progress) ([]UpdateResult, error) {
	programs, err := a.store.Programs(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, p := range programs {
		if p.Module == SoftModule {
			names = append(names, p.Name)
		}
	}
	if len(names) == 0 {
		return nil, errors.New(TagSoftNotInstalledBySoft, "none of Soft's programs is in the list", "module", SoftModule)
	}
	return a.Update(ctx, names, progress)
}

// SoftUpdatedWords says, after UpdateSoft, that the new version runs from the next start, when
// something was updated; "" otherwise.
func SoftUpdatedWords(results []UpdateResult) string {
	for _, r := range results {
		if r.Updated {
			return "Soft's programs run the new version from their next start."
		}
	}
	return ""
}
