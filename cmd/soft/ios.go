package main

import (
	"context"
	"encoding/json"
	"flag"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/app"
)

// The Tags of soft ios.
const (
	tagIOSActionUnknown = "SoftIOSActionUnknown"
	tagIOSActionMissing = "SoftIOSActionMissing"
	tagIOSJSONFailed    = "SoftIOSJSONFailed"
)

// iosFlags registers the flags of a soft ios action and says how many arguments it takes (max
// -1 for any number).
func iosFlags(fs *flag.FlagSet, action string, cf *commandFlags) (min, max int, err error) {
	switch action {
	case "devices", "team":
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
	}
	return 0, 0, errors.New(tagIOSActionUnknown, "soft ios takes devices, install, list, update, remove, open or team", "action", action)
}

// ios runs soft ios <action>.
func (c *cli) ios(ctx context.Context, a application, cf commandFlags, action string, args []string) error {
	switch action {
	case "devices":
		return c.iosDevices(ctx, a)
	case "install":
		results, err := a.IOSInstall(ctx, cf.device, args, app.IOSInstallOptions{Pick: c.pick(cf), Confirm: c.iosConfirm(cf.yes)}, c.progress)
		for _, r := range results {
			c.printf("%s\n", app.IOSInstallWords(r))
			for _, w := range r.Warnings {
				c.warnf("%s\n", app.WarningWords(w))
			}
		}
		return err
	case "list":
		return c.iosList(ctx, a, cf)
	case "update":
		if cf.check {
			results, err := a.IOSCheck(ctx, cf.device, args, c.progress)
			c.checkTable(results, app.NoIOSAppsWords)
			return err
		}
		results, err := a.IOSUpdate(ctx, cf.device, args, c.iosConfirm(cf.yes), c.progress)
		for _, r := range results {
			c.printf("%s\n", app.IOSUpdateWords(r))
			for _, w := range r.Warnings {
				c.warnf("%s\n", app.WarningWords(w))
			}
		}
		if len(results) == 0 && err == nil {
			c.printf("%s\n", app.NoIOSAppsWords)
		}
		return err
	case "remove":
		removed, err := a.IOSRemove(ctx, cf.device, args, c.progress)
		for _, name := range removed {
			c.printf("%s\n", app.RemoveWords(name))
		}
		return err
	case "open":
		if err := a.IOSOpen(ctx, cf.device, args[0]); err != nil {
			return err
		}
		c.printf("started %s on the device\n", safe(args[0]))
		return nil
	}
	team, err := a.IOSTeam(ctx)
	if err != nil {
		return err
	}
	c.printf("Soft signs the apps for iPhones and iPads with the team %s.\n", app.IOSTeamWords(team))
	return nil
}

// iosConfirm asks the question before a build for an iOS device or Simulator on the terminal;
// --yes answers it. Without both it is nil, and the install fails with IOSNotConfirmed.
func (c *cli) iosConfirm(yes bool) app.IOSConfirm {
	switch {
	case yes:
		return func(context.Context, app.IOSQuestion) (bool, error) { return true, nil }
	case c.in == nil || !c.in.Terminal():
		return nil
	}
	return func(_ context.Context, q app.IOSQuestion) (bool, error) {
		c.warnf("%s\n", app.IOSQuestionWords(q))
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

// iosDevices runs soft ios devices: a table of the devices and Simulators.
func (c *cli) iosDevices(ctx context.Context, a application) error {
	devices, err := a.IOSDevices(ctx)
	if err != nil {
		return err
	}
	if len(devices) == 0 {
		c.printf("%s\n", app.NoIOSDevicesWords)
		return nil
	}
	rows := make([][]string, 0, len(devices))
	for _, d := range devices {
		rows = append(rows, []string{safe(d.UDID), safe(d.Name), safe(d.Model), safe(d.OSVersion), app.IOSKindWords(d), app.IOSDeviceStateWords(d)})
	}
	c.table([]string{"UDID", "NAME", "MODEL", "IOS", "KIND", "STATE"}, rows)
	return nil
}

// iosAppJSON is an app of an iOS device as soft ios list --json prints it: the columns of
// docs/SPEC.md §11.
type iosAppJSON struct {
	Device           string  `json:"device"`
	Simulator        bool    `json:"simulator"`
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
	Team             *string `json:"team"`
	ExpiresAt        *string `json:"expires_at"`
	InstalledAt      string  `json:"installed_at"`
	UpdatedAt        string  `json:"updated_at"`
	AvailableVersion *string `json:"available_version"`
	CheckedAt        *string `json:"checked_at"`
	Missing          bool    `json:"missing"`
}

// iosList runs soft ios list: a table of the device's list, or JSON.
func (c *cli) iosList(ctx context.Context, a application, cf commandFlags) error {
	apps, err := a.IOSApps(ctx, cf.device)
	if err != nil {
		return err
	}
	if cf.json {
		out := make([]iosAppJSON, 0, len(apps))
		for _, p := range apps {
			j := iosAppJSON{Device: p.Device, Simulator: p.Simulator, AppID: p.AppID, Name: p.Name, Label: p.Label, Model: p.Model, Package: p.Package,
				Module: p.Module, Version: p.Version, Query: p.Query, Toolchain: p.Toolchain, Tool: p.Tool, InstalledAt: timeText(p.InstalledAt),
				UpdatedAt: timeText(p.UpdatedAt), Missing: p.Missing}
			if p.Team != "" {
				team := p.Team
				j.Team = &team
			}
			if !p.ExpiresAt.IsZero() {
				t := timeText(p.ExpiresAt)
				j.ExpiresAt = &t
			}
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
			return errors.NewErr(tagIOSJSONFailed, err)
		}
		c.printf("%s\n", safeJSON(data))
		return nil
	}
	if len(apps) == 0 {
		c.printf("%s\n", app.NoIOSAppsWords)
		return nil
	}
	now := time.Now()
	rows := make([][]string, 0, len(apps))
	for _, p := range apps {
		rows = append(rows, []string{safe(p.Name), safe(p.Version), safe(p.Query), safe(p.Label), safe(p.AppID), app.IOSExpiryWords(p.ExpiresAt, now),
			app.IOSAppStateWords(p, now)})
	}
	c.printf("%s, UDID %s\n", safe(apps[0].Model), safe(apps[0].Device))
	c.table([]string{"NAME", "VERSION", "QUERY", "LABEL", "ID", "PROFILE", "STATE"}, rows)
	return nil
}
