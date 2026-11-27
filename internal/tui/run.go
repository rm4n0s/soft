package tui

import (
	"context"
	"io"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// TagRunFailed is the error of a terminal that Bubble Tea could not run in.
const TagRunFailed = "TuiRunFailed"

// RunOptions are the options of Run.
type RunOptions struct {
	// Env is the program's environment: NO_COLOR, and what Bubble Tea reads of the terminal.
	Env storage.Env
	// Input and Output are the terminal; nil is the program's own.
	Input  io.Reader
	Output io.Writer
	// Width and Height, when both are set, are the size of a terminal that cannot tell it.
	Width, Height int
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// Run runs the TUI over an application until the user quits or ctx is cancelled (which is no
// error: a signal asked the program to end).
func Run(ctx context.Context, application Application, opts RunOptions) error {
	m := New(application, Options{Context: ctx, NoColor: opts.Env["NO_COLOR"] != "", Now: opts.Now})
	popts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithEnvironment(opts.Env.List())}
	if opts.Input != nil {
		popts = append(popts, tea.WithInput(opts.Input))
	}
	if opts.Output != nil {
		popts = append(popts, tea.WithOutput(opts.Output))
	}
	if opts.Width > 0 && opts.Height > 0 {
		popts = append(popts, tea.WithWindowSize(opts.Width, opts.Height))
	}
	if _, err := tea.NewProgram(m, popts...).Run(); err != nil {
		if ctx.Err() != nil && errors.Is(err, tea.ErrProgramKilled) {
			return nil
		}
		return errors.NewErr(TagRunFailed, err)
	}
	return nil
}
