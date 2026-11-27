// Package desktoptest has a Desktop that keeps menu entries in memory, for the tests of the
// application layer.
package desktoptest

import (
	"context"
	"sort"
	"sync"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/desktop"
	"github.com/rm4n0s/soft/internal/core/icons"
)

// The Tags of the failures the fake makes on demand.
const (
	TagFakeCheckFailed   = "FakeDesktopCheckFailed"
	TagFakeInstallFailed = "FakeDesktopInstallFailed"
	TagFakeRemoveFailed  = "FakeDesktopRemoveFailed"
	TagFakeFileExists    = "FakeDesktopFileExists"
)

// Fake is a Desktop in memory. Its fields that end in Err make the next calls fail.
type Fake struct {
	mu sync.Mutex
	// Entries are the menu entries written, by id.
	Entries map[string]desktop.Entry
	// Files are the files written, by path, with the program they were written for.
	Files map[string]string
	// Foreign are paths that exist and were not written by Soft.
	Foreign map[string]bool
	// CheckErr, InstallErr and RemoveErr make Check, Install and Remove fail.
	CheckErr, InstallErr, RemoveErr bool
	// Calls lists the calls made, as "Check id", "Install id" and "Remove program".
	Calls []string
}

// New returns an empty Fake.
func New() *Fake {
	return &Fake{Entries: map[string]desktop.Entry{}, Files: map[string]string{}, Foreign: map[string]bool{}}
}

// paths returns the files an entry and a plan stand for: the icons, then "<id>.desktop".
func paths(e desktop.Entry, plan icons.Plan) []string {
	var out []string
	for _, f := range plan.Files {
		out = append(out, f.Path)
	}
	return append(out, e.ID+".desktop")
}

// Check implements desktop.Desktop.
func (f *Fake) Check(_ context.Context, e desktop.Entry, plan icons.Plan, owned []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, "Check "+e.ID)
	if f.CheckErr {
		return errors.New(TagFakeCheckFailed, "the fake was told to fail", "id", e.ID)
	}
	return f.check(e, plan, owned)
}

// check is Check with the lock held.
func (f *Fake) check(e desktop.Entry, plan icons.Plan, owned []string) error {
	isOwned := map[string]bool{}
	for _, p := range owned {
		isOwned[p] = true
	}
	for _, p := range paths(e, plan) {
		if isOwned[p] {
			continue
		}
		if prog, ok := f.Files[p]; f.Foreign[p] || (ok && prog != e.Program) {
			return errors.New(TagFakeFileExists, "the fake has that file for another program", "path", p)
		}
	}
	return nil
}

// Install implements desktop.Desktop.
func (f *Fake) Install(_ context.Context, e desktop.Entry, plan icons.Plan, owned []string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, "Install "+e.ID)
	if f.InstallErr {
		return nil, errors.New(TagFakeInstallFailed, "the fake was told to fail", "id", e.ID)
	}
	if err := f.check(e, plan, owned); err != nil {
		return nil, err
	}
	written := paths(e, plan)
	isNew := map[string]bool{}
	for _, p := range written {
		isNew[p] = true
		f.Files[p] = e.Program
	}
	for _, p := range owned {
		if !isNew[p] {
			delete(f.Files, p)
		}
	}
	f.Entries[e.ID] = e
	sort.Strings(written)
	return written, nil
}

// Remove implements desktop.Desktop.
func (f *Fake) Remove(_ context.Context, program string, files []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, "Remove "+program)
	if f.RemoveErr {
		return errors.New(TagFakeRemoveFailed, "the fake was told to fail", "program", program)
	}
	for _, p := range files {
		if f.Files[p] == program {
			delete(f.Files, p)
		}
	}
	for id, e := range f.Entries {
		if e.Program == program {
			delete(f.Entries, id)
		}
	}
	return nil
}
