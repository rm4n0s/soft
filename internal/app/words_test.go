package app

import (
	"testing"
	"time"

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
