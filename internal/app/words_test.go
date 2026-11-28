package app

import (
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/store"
)

func TestWords(t *testing.T) {
	for s, want := range map[State]string{UpToDate: "up to date", Outdated: "update available", Pinned: "pinned", Missing: "missing", CheckFailed: "check failed", "": ""} {
		if got := StateWords(s); got != want {
			t.Errorf("StateWords(%q) = %q", s, got)
		}
	}
	for _, s := range []StageName{Resolving, Building, Reading, Installing, Removing, Done, Failed} {
		if StageWords(s) == "" {
			t.Errorf("StageWords(%q) has no words", s)
		}
	}
	if StageWords("other") != "other" {
		t.Error("an unknown stage is not said as it is")
	}
	checked := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		p    Program
		want string
	}{
		{Program{Missing: true, Program: store.Program{Version: "v1", AvailableVersion: "v2"}}, "missing"},
		{Program{Program: store.Program{Version: "v1", AvailableVersion: "v2", CheckedAt: checked}}, "update available (v2)"},
		{Program{Program: store.Program{Version: "v1.0.0", Query: "v1.0.0"}}, "pinned"},
		{Program{Program: store.Program{Version: "v1", Query: "latest", CheckedAt: checked}}, "up to date"},
		{Program{Program: store.Program{Version: "v1", Query: "latest"}}, ""},
	}
	for _, tt := range tests {
		if got := ProgramStateWords(tt.p); got != tt.want {
			t.Errorf("ProgramStateWords(%+v) = %q, want %q", tt.p, got, tt.want)
		}
	}
	now := checked.Add(100 * 24 * time.Hour)
	for d, want := range map[time.Duration]string{
		10 * time.Second: "just now", 5 * time.Minute: "5 min ago", 3 * time.Hour: "3 h ago", 49 * time.Hour: "2 d ago",
	} {
		if got := Ago(now.Add(-d), now); got != want {
			t.Errorf("Ago(-%v) = %q, want %q", d, got, want)
		}
	}
	if Ago(time.Time{}, now) != "never" || Ago(checked, now) != checked.Local().Format("2006-01-02") {
		t.Error("Ago of never or of long ago is wrong")
	}
	for _, d := range settings.Schema() {
		label, explanation := SettingText(d.Key)
		if label == d.Key || explanation == "" {
			t.Errorf("%s has no words", d.Key)
		}
		for _, c := range d.Choices {
			if ChoiceWords(c) == "" {
				t.Errorf("the choice %s has no words", c)
			}
		}
	}
	if l, e := SettingText("nope"); l != "nope" || e != "" {
		t.Error("an unknown setting has words")
	}
	if ChoiceWords("other") != "other" {
		t.Error("an unknown choice is not said as it is")
	}
}

func TestResultWords(t *testing.T) {
	failed := &errors.Error{Tag: "X"}
	tests := []struct {
		got, want string
	}{
		{InstallWords(InstallResult{Name: "app", After: "v1.4.2", Menu: "App"}), "installed app v1.4.2 (menu entry: App)"},
		{InstallWords(InstallResult{Name: "app", After: "v1.4.2"}), "installed app v1.4.2"},
		{InstallWords(InstallResult{Name: "app", Before: "v1.4.2", After: "v1.4.2"}), "app v1.4.2 is already installed"},
		{InstallWords(InstallResult{Name: "app", Before: "v1.4.1", After: "v1.4.2", Menu: "App"}), "updated app v1.4.1 -> v1.4.2 (menu entry: App)"},
		{InstallWords(InstallResult{Name: "a\x1bpp", After: "v1\n"}), "installed a\uFFFDpp v1\uFFFD"},
		{UpdateWords(UpdateResult{Name: "app", Before: "v1", After: "v2", Updated: true, State: Outdated}), "updated app v1 -> v2"},
		{UpdateWords(UpdateResult{Name: "app", After: "v2", Updated: true, State: Missing, Menu: "App"}), "installed app v2 again (menu entry: App)"},
		{UpdateWords(UpdateResult{Name: "app", After: "v1", State: Outdated, Err: failed}), "app was not updated"},
		{UpdateWords(UpdateResult{Name: "app", After: "v1", State: CheckFailed}), "app was not updated"},
		{UpdateWords(UpdateResult{Name: "app", After: "v1", State: UpToDate}), "app v1 is up to date"},
		{UpdateWords(UpdateResult{Name: "app", After: "v1", State: Pinned}), "app v1 is pinned"},
		{RemoveWords("app"), "removed app"},
		{WarningWords("an icon\u202e was left out"), "warning: an icon\uFFFD was left out"},
		{CheckWords(nil), NoProgramsWords},
		{CheckWords([]CheckResult{{State: UpToDate}, {State: Pinned}}), "everything is up to date"},
		{CheckWords([]CheckResult{{State: Outdated}, {State: UpToDate}}), "1 update available"},
		{CheckWords([]CheckResult{{State: Outdated}, {State: Outdated}, {State: Missing}}), "2 updates available, 1 program missing"},
		{CheckWords([]CheckResult{{State: Missing}, {State: Missing}, {State: CheckFailed}}), "2 programs missing, the check failed for 1 program"},
		{CheckWords([]CheckResult{{State: Outdated}, {State: Expiring}, {State: Expired}, {State: Expired}}), "1 update available, 1 app about to expire, 2 apps expired"},
		{CheckWords([]CheckResult{{State: CheckFailed}, {State: CheckFailed}}), "the check failed for 2 programs"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

func TestWhenWords(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		t    time.Time
		want string
	}{
		{time.Time{}, "never"},
		{now.Add(-3 * 24 * time.Hour), "2026-11-24 12:00 UTC (3 d ago)"},
		{now.Add(-40 * 24 * time.Hour), "2026-10-18 12:00 UTC"},
		{now.Add(-2 * time.Hour).In(time.FixedZone("X", 3600)), "2026-11-27 10:00 UTC (2 h ago)"},
	} {
		if got := WhenWords(tt.t, now); got != tt.want {
			t.Errorf("WhenWords(%v) = %q, want %q", tt.t, got, tt.want)
		}
	}
}

func TestCheckDue(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		check   string
		last    time.Time
		atStart bool
		want    bool
	}{
		{settings.CheckNever, time.Time{}, true, false},
		{settings.CheckOnStart, now, true, true},
		{settings.CheckOnStart, time.Time{}, false, false},
		{settings.CheckDaily, now.Add(-24 * time.Hour), false, true},
		{settings.CheckDaily, now.Add(-24*time.Hour + time.Second), false, false},
		{settings.CheckWeekly, now.Add(-7 * 24 * time.Hour), true, true},
		{"newer", time.Time{}, true, false},
	} {
		saved := map[string]string{settings.UpdatesCheck: `"` + tt.check + `"`}
		if !tt.last.IsZero() {
			saved[settings.LastCheck] = settings.EncodeLastCheck(tt.last)
		}
		snap, _ := settings.FromSaved(saved)
		if got := CheckDue(snap, now, tt.atStart); got != tt.want {
			t.Errorf("CheckDue(%s, %v, %v) = %v, want %v", tt.check, tt.last, tt.atStart, got, tt.want)
		}
	}
}

func TestUpdatesAvailableWords(t *testing.T) {
	for n, want := range map[int]string{1: "1 update is available", 3: "3 updates are available"} {
		if got := UpdatesAvailableWords(n); got != want {
			t.Errorf("UpdatesAvailableWords(%d) = %q", n, got)
		}
	}
}
