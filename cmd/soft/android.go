package main

import (
	"context"
	"encoding/json"
	"flag"
	"path/filepath"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
)

// The Tags of soft android.
const (
	tagAndroidActionUnknown    = "SoftAndroidActionUnknown"
	tagAndroidActionMissing    = "SoftAndroidActionMissing"
	tagAndroidKeyActionUnknown = "SoftAndroidKeyActionUnknown"
	tagAndroidJSONFailed       = "SoftAndroidJSONFailed"
	tagAndroidReplaceRefused   = "SoftAndroidReplaceNotConfirmed"
	tagAndroidPathInvalid      = "SoftAndroidPathInvalid"
)

// androidFlags registers the flags of a soft android action and says how many arguments it takes
// (max -1 for any number).
func androidFlags(fs *flag.FlagSet, action string, cf *commandFlags) (min, max int, err error) {
	switch action {
	case "devices":
		return 0, 0, nil
	case "install":
		fs.StringVar(&cf.device, "device", "", "")
		fs.Var(&cf.apps, "app", "")
		fs.BoolVar(&cf.all, "all", false, "")
		fs.BoolVar(&cf.yes, "yes", false, "")
		return 1, -1, nil
	case "list":
		fs.StringVar(&cf.device, "device", "", "")
		fs.BoolVar(&cf.json, "json", false, "")
		return 0, 0, nil
	case "update":
		fs.StringVar(&cf.device, "device", "", "")
		fs.BoolVar(&cf.check, "check", false, "")
		fs.BoolVar(&cf.yes, "yes", false, "")
		return 0, -1, nil
	case "remove":
		fs.StringVar(&cf.device, "device", "", "")
		return 1, -1, nil
	case "open":
		fs.StringVar(&cf.device, "device", "", "")
		return 1, 1, nil
	case "key":
		fs.BoolVar(&cf.replace, "replace", false, "")
		fs.BoolVar(&cf.yes, "yes", false, "")
		return 0, 2, nil
	}
	return 0, 0, errors.New(tagAndroidActionUnknown, "soft android takes devices, install, list, update, remove, open or key", "action", action)
}

// android runs soft android <action>.
func (c *cli) android(ctx context.Context, a application, cf commandFlags, action string, args []string) error {
	switch action {
	case "devices":
		return c.androidDevices(ctx, a)
	case "install":
		results, err := a.AndroidInstall(ctx, cf.device, args, app.AndroidInstallOptions{Pick: c.pick(cf), Confirm: c.androidConfirm(cf.yes)}, c.progress)
		for _, r := range results {
			c.printf("%s\n", app.AndroidInstallWords(r))
			for _, w := range r.Warnings {
				c.warnf("%s\n", app.WarningWords(w))
			}
		}
		return err
	case "list":
		return c.androidList(ctx, a, cf)
	case "update":
		if cf.check {
			results, err := a.AndroidCheck(ctx, cf.device, args, c.progress)
			c.checkTable(results, app.NoAndroidAppsWords)
			return err
		}
		results, err := a.AndroidUpdate(ctx, cf.device, args, c.androidConfirm(cf.yes), c.progress)
		for _, r := range results {
			c.printf("%s\n", app.AndroidUpdateWords(r))
			for _, w := range r.Warnings {
				c.warnf("%s\n", app.WarningWords(w))
			}
		}
		if len(results) == 0 && err == nil {
			c.printf("%s\n", app.NoAndroidAppsWords)
		}
		return err
	case "remove":
		removed, err := a.AndroidRemove(ctx, cf.device, args, c.progress)
		for _, name := range removed {
			c.printf("%s\n", app.RemoveWords(name))
		}
		return err
	case "open":
		if err := a.AndroidOpen(ctx, cf.device, args[0]); err != nil {
			return err
		}
		c.printf("started %s on the phone\n", safe(args[0]))
		return nil
	}
	return c.androidKey(ctx, a, cf, args)
}

// androidConfirm asks the question before a build for a phone on the terminal; --yes answers it.
// Without both it is nil, and the install fails with AndroidNotConfirmed.
func (c *cli) androidConfirm(yes bool) app.AndroidConfirm {
	switch {
	case yes:
		return func(context.Context, app.AndroidQuestion) (bool, error) { return true, nil }
	case c.in == nil || !c.in.Terminal():
		return nil
	}
	return func(_ context.Context, q app.AndroidQuestion) (bool, error) {
		c.warnf("%s\n", app.AndroidQuestionWords(q))
		if c.err != nil {
			return false, c.err
		}
		answer, err := c.in.Line(c.stderr, "Build and install it? [y/N] ", false)
		if err != nil {
			return false, err
		}
		answer = strings.ToLower(answer)
		return answer == "y" || answer == "yes", nil
	}
}

// androidDevices runs soft android devices: a table of the phones adb sees.
func (c *cli) androidDevices(ctx context.Context, a application) error {
	phones, err := a.AndroidPhones(ctx)
	if err != nil {
		return err
	}
	if len(phones) == 0 {
		c.printf("%s\n", app.NoPhonesWords)
		return nil
	}
	rows := make([][]string, 0, len(phones))
	for _, p := range phones {
		rows = append(rows, []string{safe(p.Serial), safe(p.Model), app.AndroidVersionWords(p), app.PhoneStateWords(p)})
	}
	c.table([]string{"SERIAL", "MODEL", "ANDROID", "STATE"}, rows)
	return nil
}

// checkTable prints what a check found: names, installed versions, versions found and states;
// empty is what it says of a list without apps.
func (c *cli) checkTable(results []app.CheckResult, empty string) {
	if len(results) == 0 {
		c.printf("%s\n", empty)
		return
	}
	rows := make([][]string, 0, len(results))
	for _, r := range results {
		found := r.Available
		if r.State == app.CheckFailed {
			found = "?"
		}
		rows = append(rows, []string{safe(r.Name), safe(r.Installed), safe(found), app.StateWords(r.State)})
	}
	c.table([]string{"NAME", "INSTALLED", "FOUND", "STATE"}, rows)
}

// androidAppJSON is an app of a phone as soft android list --json prints it: the columns of
// docs/SPEC.md §11.
type androidAppJSON struct {
	Device           string  `json:"device"`
	AppID            string  `json:"app_id"`
	Name             string  `json:"name"`
	Label            string  `json:"label"`
	Model            string  `json:"model"`
	Package          string  `json:"package"`
	Module           string  `json:"module"`
	Version          string  `json:"version"`
	Query            string  `json:"query"`
	Toolchain        string  `json:"toolchain"`
	Tool             string  `json:"tool"`
	InstalledAt      string  `json:"installed_at"`
	UpdatedAt        string  `json:"updated_at"`
	AvailableVersion *string `json:"available_version"`
	CheckedAt        *string `json:"checked_at"`
	Missing          bool    `json:"missing"`
}

// androidList runs soft android list: a table of the phone's list, or JSON.
func (c *cli) androidList(ctx context.Context, a application, cf commandFlags) error {
	apps, err := a.AndroidApps(ctx, cf.device)
	if err != nil {
		return err
	}
	if cf.json {
		out := make([]androidAppJSON, 0, len(apps))
		for _, p := range apps {
			j := androidAppJSON{Device: p.Device, AppID: p.AppID, Name: p.Name, Label: p.Label, Model: p.Model, Package: p.Package, Module: p.Module,
				Version: p.Version, Query: p.Query, Toolchain: p.Toolchain, Tool: p.Tool, InstalledAt: timeText(p.InstalledAt),
				UpdatedAt: timeText(p.UpdatedAt), Missing: p.Missing}
			if p.AvailableVersion != "" {
				v := p.AvailableVersion
				j.AvailableVersion = &v
			}
			if !p.CheckedAt.IsZero() {
				t := timeText(p.CheckedAt)
				j.CheckedAt = &t
			}
			out = append(out, j)
		}
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return errors.NewErr(tagAndroidJSONFailed, err)
		}
		c.printf("%s\n", safeJSON(data))
		return nil
	}
	if len(apps) == 0 {
		c.printf("%s\n", app.NoAndroidAppsWords)
		return nil
	}
	rows := make([][]string, 0, len(apps))
	for _, p := range apps {
		rows = append(rows, []string{safe(p.Name), safe(p.Version), safe(p.Query), safe(p.Label), safe(p.AppID), app.AndroidStateWords(p)})
	}
	c.printf("%s (%s)\n", safe(apps[0].Model), safe(apps[0].Device))
	c.table([]string{"NAME", "VERSION", "QUERY", "LABEL", "ID", "STATE"}, rows)
	return nil
}

// androidKey runs soft android key: whether the signing key is stored, export <file> and
// import [--replace] <file>. The key is never printed.
func (c *cli) androidKey(ctx context.Context, a application, cf commandFlags, args []string) error {
	if len(args) == 0 {
		stored, err := a.SigningKeyStatus(ctx)
		if err != nil {
			return err
		}
		c.printf("%s\n", app.SigningKeyWords(stored))
		return nil
	}
	if len(args) != 2 || (args[0] != "export" && args[0] != "import") {
		return errors.New(tagAndroidKeyActionUnknown, "soft android key takes export <file> or import <file>", "action", args[0])
	}
	path, err := filepath.Abs(args[1])
	if err != nil {
		return errors.NewErr(tagAndroidPathInvalid, err).SetMetadata("path", args[1])
	}
	if args[0] == "export" {
		if err := a.ExportSigningKey(ctx, path); err != nil {
			return err
		}
		c.printf("The Android signing key was written to %s. Keep it safe: whoever has it can sign updates of your apps.\n", safe(path))
		return nil
	}
	if cf.replace && !cf.yes {
		stored, err := a.SigningKeyStatus(ctx)
		if err != nil {
			return err
		}
		if stored {
			if c.in == nil || !c.in.Terminal() {
				return errors.New(tagAndroidReplaceRefused, "replacing the signing key asks first; answer with --yes")
			}
			c.warnf("%s\n", app.ReplaceKeyWords)
			answer, err := c.in.Line(c.stderr, "Replace it? [y/N] ", false)
			if err != nil {
				return err
			}
			if answer = strings.ToLower(answer); answer != "y" && answer != "yes" {
				c.printf("The stored key was kept.\n")
				return nil
			}
		}
	}
	if err := a.ImportSigningKey(ctx, path, cf.replace); err != nil {
		return err
	}
	c.printf("The Android signing key of %s is stored in the keyring.\n", safe(path))
	return nil
}
