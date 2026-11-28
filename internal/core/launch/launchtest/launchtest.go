// Package launchtest fakes package launch for tests: it records what would be started and
// starts nothing (CLAUDE.md: no test starts an installed program or opens a terminal).
package launchtest

import (
	"context"
	"sync"
)

// Fake records the programs it is asked to start.
type Fake struct {
	// Err, when set, is what every start returns.
	Err error

	mu    sync.Mutex
	calls []string
}

// Start records "start <path>".
func (f *Fake) Start(_ context.Context, path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "start "+path)
	return f.Err
}

// StartInTerminal records "terminal <path> <name> <terminal>".
func (f *Fake) StartInTerminal(_ context.Context, path, name, terminal string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "terminal "+path+" "+name+" "+terminal)
	return f.Err
}

// Calls returns what was asked so far, in order.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}
