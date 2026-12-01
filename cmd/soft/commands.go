package main

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf16"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// The Tags of the commands' own errors.
const (
	tagJSONFailed       = "SoftJSONFailed"
	tagInfoNotInstalled = "SoftInfoNotInstalled"
	tagSettingUnknown   = "SoftSettingUnknown"
)

// maxValue is the most characters of a value from the database that is printed.
const maxValue = 200

// safe makes a value from the database or from a module safe to print.
func safe(s string) string {
	return sanitize.Display(s, maxValue)
}

// safeJSON escapes, in JSON that encoding/json wrote, every character that sanitize.Display would
// replace as \uXXXX (a pair of them beyond U+FFFF), so that printing it reaches the terminal with
// no format character, while the data stays the same (docs/SPEC.md §17). encoding/json escapes
// the C0 control characters and the line separators, and replaces invalid UTF-8, already; such a
// character can only be inside a JSON string. The newlines of the indentation stay.
func safeJSON(data []byte) []byte {
	var b strings.Builder
	for _, r := range string(data) {
		if r == '\n' || !sanitize.HasUnsafe(string(r)) {
			b.WriteRune(r)
			continue
		}
		units := []uint16{uint16(r)}
		if r > 0xFFFF {
			hi, lo := utf16.EncodeRune(r)
			units = []uint16{uint16(hi), uint16(lo)}
		}
		for _, u := range units {
			hex := strconv.FormatUint(uint64(u), 16)
			b.WriteString(`\u` + strings.Repeat("0", 4-len(hex)) + hex)
		}
	}
	return []byte(b.String())
}

// table prints rows as columns.
func (c *cli) table(header []string, rows [][]string) {
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, row := range append([][]string{header}, rows...) {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = safe(cell)
		}
		_, _ = w.Write([]byte(strings.Join(cells, "\t") + "\n")) // a strings.Builder does not fail
	}
	_ = w.Flush()
	c.printf("%s", b.String())
}

// install runs soft install.
func (c *cli) install(ctx context.Context, a application, cf commandFlags, args []string) error {
	results, err := a.Install(ctx, args, app.InstallOptions{NoDesktop: cf.noDesktop, Pick: c.pick(cf)}, c.progress)
	for _, r := range results {
		c.printf("%s\n", app.InstallWords(r))
		for _, w := range r.Warnings {
			c.warnf("%s\n", app.WarningWords(w))
		}
	}
	return err
}

// check runs soft update --check.
func (c *cli) check(ctx context.Context, a application, names []string) error {
	results, err := a.Check(ctx, names, c.progress)
	if results == nil && err != nil {
		return err
	}
	rows := make([][]string, 0, len(results))
	for _, r := range results {
		found := r.Available
		if r.State == app.CheckFailed {
			found = "?"
		}
		rows = append(rows, []string{r.Name, r.Installed, found, app.StateWords(r.State)})
	}
	if len(rows) == 0 {
		c.printf("%s\n", app.NoProgramsWords)
		return err
	}
	c.table([]string{"NAME", "INSTALLED", "FOUND", "STATE"}, rows)
	return err
}

// update runs soft update.
func (c *cli) update(ctx context.Context, a application, names []string) error {
	results, err := a.Update(ctx, names, c.progress)
	for _, r := range results {
		c.printf("%s\n", app.UpdateWords(r))
		for _, w := range r.Warnings {
			c.warnf("%s\n", app.WarningWords(w))
		}
	}
	if len(results) == 0 && err == nil {
		c.printf("%s\n", app.NoProgramsWords)
	}
	return err
}

// updateSelf runs soft update --self: Soft's own programs are checked and the outdated ones
// installed (docs/SPEC.md §12.8).
func (c *cli) updateSelf(ctx context.Context, a application) error {
	results, err := a.UpdateSoft(ctx, c.progress)
	for _, r := range results {
		c.printf("%s\n", app.UpdateWords(r))
		for _, w := range r.Warnings {
			c.warnf("%s\n", app.WarningWords(w))
		}
	}
	if words := app.SoftUpdatedWords(results); words != "" {
		c.printf("%s\n", words)
	}
	return err
}

// programJSON is a program as soft list --json prints it: the columns of docs/SPEC.md §11.
type programJSON struct {
	Name             string   `json:"name"`
	Package          string   `json:"package"`
	Module           string   `json:"module"`
	Version          string   `json:"version"`
	Query            string   `json:"query"`
	Toolchain        string   `json:"toolchain"`
	Kind             string   `json:"kind"`
	Path             string   `json:"path"`
	InstalledAt      string   `json:"installed_at"`
	UpdatedAt        string   `json:"updated_at"`
	NoDesktop        bool     `json:"no_desktop"`
	DesktopID        *string  `json:"desktop_id"`
	DesktopName      *string  `json:"desktop_name"`
	DesktopComment   *string  `json:"desktop_comment"`
	DesktopTerminal  *bool    `json:"desktop_terminal"`
	DesktopIcon      *string  `json:"desktop_icon"`
	AvailableVersion *string  `json:"available_version"`
	CheckedAt        *string  `json:"checked_at"`
	Files            []string `json:"files"`
	Missing          bool     `json:"missing"`
	Requires         []string `json:"requires"`
}

// timeText writes a time for JSON and info: RFC 3339 in UTC.
func timeText(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// list runs soft list.
func (c *cli) list(ctx context.Context, a application, asJSON bool) error {
	programs, err := a.Programs(ctx)
	if err != nil {
		return err
	}
	if asJSON {
		out := make([]programJSON, 0, len(programs))
		for _, p := range programs {
			j := programJSON{
				Name: p.Name, Package: p.Package, Module: p.Module, Version: p.Version, Query: p.Query, Toolchain: p.Toolchain, Kind: p.KindOrGo(),
				Path: p.Path, InstalledAt: timeText(p.InstalledAt), UpdatedAt: timeText(p.UpdatedAt), NoDesktop: p.NoDesktop,
				Files: p.Files, Missing: p.Missing, Requires: p.Requires,
			}
			if j.Files == nil {
				j.Files = []string{}
			}
			if j.Requires == nil {
				j.Requires = []string{}
			}
			if d := p.Desktop; d != nil {
				j.DesktopID, j.DesktopName, j.DesktopComment, j.DesktopTerminal, j.DesktopIcon = &d.ID, &d.Name, &d.Comment, &d.Terminal, &d.Icon
			}
			if p.AvailableVersion != "" {
				v := p.AvailableVersion
				j.AvailableVersion = &v
			}
			if !p.CheckedAt.IsZero() {
				v := timeText(p.CheckedAt)
				j.CheckedAt = &v
			}
			out = append(out, j)
		}
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return errors.NewErr(tagJSONFailed, err)
		}
		c.printf("%s\n", safeJSON(data))
		return nil
	}
	if len(programs) == 0 {
		c.printf("%s\n", app.NoProgramsWords)
		return nil
	}
	rows := make([][]string, 0, len(programs))
	for _, p := range programs {
		menu := ""
		if p.Desktop != nil {
			menu = p.Desktop.Name
		}
		rows = append(rows, []string{p.Name, p.Version, p.Query, menu, app.ProgramStateWords(p)})
	}
	c.table([]string{"NAME", "VERSION", "QUERY", "MENU", "STATE"}, rows)
	return nil
}

// info runs soft info.
func (c *cli) info(ctx context.Context, a application, name string) error {
	programs, err := a.Programs(ctx)
	if err != nil {
		return err
	}
	for _, p := range programs {
		if p.Name != name {
			continue
		}
		rows := [][]string{
			{"name:", p.Name}, {"package:", p.Package}, {"module:", p.Module}, {"version:", p.Version}, {"query:", p.Query},
			{"built with:", p.Toolchain}, {"path:", p.Path}, {"installed:", timeText(p.InstalledAt)}, {"updated:", timeText(p.UpdatedAt)},
		}
		if p.Missing {
			rows = append(rows, []string{"file:", "missing"})
		}
		if len(p.Requires) > 0 {
			rows = append(rows, []string{"requires:", strings.Join(p.Requires, ", ")})
		}
		checked := "never"
		if !p.CheckedAt.IsZero() {
			checked = timeText(p.CheckedAt)
		}
		rows = append(rows, []string{"checked:", checked})
		if p.AvailableVersion != "" {
			rows = append(rows, []string{"available:", p.AvailableVersion})
		}
		reports, err := a.Reports(ctx, p.Name)
		if err != nil {
			return err
		}
		for _, r := range reports {
			if r.Review != nil {
				rows = append(rows, []string{"last review:", timeText(r.CreatedAt) + ", " + app.VerdictWords(r.Review.Verdict) + " (" + r.Version + "; soft review --last " + p.Name + ")"})
			}
		}
		switch {
		case p.Desktop != nil:
			rows = append(rows, []string{"menu entry:", p.Desktop.Name + " (" + p.Desktop.ID + ")"})
			if p.Desktop.Comment != "" {
				rows = append(rows, []string{"comment:", p.Desktop.Comment})
			}
			if p.Desktop.Terminal {
				rows = append(rows, []string{"terminal:", "yes"})
			}
		case p.NoDesktop:
			rows = append(rows, []string{"menu entry:", "none (--no-desktop)"})
		default:
			rows = append(rows, []string{"menu entry:", "none"})
		}
		for i, f := range p.Files {
			label := ""
			if i == 0 {
				label = "files:"
			}
			rows = append(rows, []string{label, f})
		}
		var b strings.Builder
		w := tabwriter.NewWriter(&b, 0, 0, 1, ' ', 0)
		for _, r := range rows {
			_, _ = w.Write([]byte(r[0] + "\t" + safe(r[1]) + "\n")) // a strings.Builder does not fail
		}
		_ = w.Flush()
		c.printf("%s", b.String())
		return nil
	}
	return errors.New(tagInfoNotInstalled, "no program named "+name+" is installed by Soft", "program", name)
}

// remove runs soft remove.
func (c *cli) remove(ctx context.Context, a application, names []string) error {
	removed, err := a.Remove(ctx, names, c.progress)
	for _, name := range removed {
		c.printf("%s\n", app.RemoveWords(name))
	}
	return err
}

// settings runs soft settings.
func (c *cli) settings(ctx context.Context, a application, args []string) error {
	if len(args) == 2 {
		value, err := settings.Parse(args[0], args[1])
		if err != nil {
			return err
		}
		if err := a.Set(ctx, args[0], value); err != nil {
			return err
		}
		c.printf("%s = %s\n", args[0], settings.Format(value))
		return nil
	}
	snap, err := a.Settings(ctx)
	if err != nil {
		return err
	}
	if len(args) == 1 {
		if _, ok := settings.Lookup(args[0]); !ok {
			return errors.New(tagSettingUnknown, "there is no setting "+args[0]+"; run soft settings to see them", "key", args[0])
		}
		c.printf("%s\n", settings.Format(snap.Value(args[0])))
		return nil
	}
	var rows [][]string
	for _, d := range settings.Schema() {
		_, explanation := app.SettingText(d.Key)
		rows = append(rows, []string{d.Key, settings.Format(snap.Value(d.Key)), settings.Format(d.Default), explanation})
	}
	c.table([]string{"KEY", "VALUE", "DEFAULT", "MEANING"}, rows)
	return nil
}
