package settings

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestDefaults(t *testing.T) {
	s := Default()
	if s.Bool(TrayEnabled) || s.Bool(LoginStart) || !s.Bool(NotifyUpdates) {
		t.Error("a boolean default is wrong")
	}
	if s.String(UpdatesCheck) != CheckNever || s.String(UITheme) != ThemeSystem {
		t.Error("a choice default is wrong")
	}
	if !s.LastCheck().IsZero() {
		t.Error("a check is recorded")
	}
	if s.Value("nope") != nil || s.Bool(UITheme) || s.String(TrayEnabled) != "" {
		t.Error("a value of the wrong kind or key is not empty")
	}
	if (Snapshot{}).String(LLMModel) != ModelNone {
		t.Error("a model is chosen by default")
	}
	if (Snapshot{}).Bool(NotifyUpdates) != true {
		t.Error("an empty snapshot does not follow the defaults")
	}
	var keys []string
	for _, d := range Schema() {
		keys = append(keys, d.Key)
		if _, ok := Lookup(d.Key); !ok {
			t.Errorf("Lookup(%s) failed", d.Key)
		}
	}
	if !reflect.DeepEqual(keys, []string{TrayEnabled, LoginStart, UpdatesCheck, NotifyUpdates, UITheme, TerminalCommand, IOSTeam, LLMModel}) {
		t.Errorf("Schema() = %v", keys)
	}
}

func TestEncodeAndReadBack(t *testing.T) {
	saved := map[string]string{}
	for key, value := range map[string]any{TrayEnabled: true, LoginStart: false, UpdatesCheck: CheckDaily, UITheme: ThemeDark} {
		text, err := Encode(key, value)
		if err != nil {
			t.Fatal(err)
		}
		saved[key] = text
	}
	if saved[TrayEnabled] != "true" || saved[UpdatesCheck] != `"daily"` {
		t.Errorf("encoded = %v", saved)
	}
	when := time.Date(2026, 11, 27, 10, 0, 0, 0, time.FixedZone("x", 3600))
	saved[LastCheck] = EncodeLastCheck(when)
	saved["from.a.newer.soft"] = `{"x":1}`
	s, problems := FromSaved(saved)
	if len(problems) != 0 {
		t.Errorf("problems = %v", problems)
	}
	if !s.Bool(TrayEnabled) || s.Bool(LoginStart) || s.String(UpdatesCheck) != CheckDaily || s.String(UITheme) != ThemeDark || !s.Bool(NotifyUpdates) {
		t.Errorf("snapshot = %+v", s)
	}
	if !s.LastCheck().Equal(when) || s.LastCheck().Location() != time.UTC {
		t.Errorf("LastCheck() = %v", s.LastCheck())
	}
}

func TestWrongSavedValuesFollowTheDefault(t *testing.T) {
	s, problems := FromSaved(map[string]string{
		TrayEnabled:  `"yes"`,
		UpdatesCheck: `"hourly"`,
		UITheme:      `not json`,
		LastCheck:    `"yesterday"`,
	})
	if s.Bool(TrayEnabled) || s.String(UpdatesCheck) != CheckNever || s.String(UITheme) != ThemeSystem || !s.LastCheck().IsZero() {
		t.Errorf("snapshot = %+v", s)
	}
	want := []Problem{{TrayEnabled, `"yes"`}, {UITheme, "not json"}, {UpdatesCheck, `"hourly"`}, {LastCheck, `"yesterday"`}}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("problems = %v", problems)
	}
}

func TestEncodeRefuses(t *testing.T) {
	tests := []struct {
		key       string
		value     any
		wantRoute string
	}{
		{"nope", true, "Encode.SettingUnknown"},
		{LastCheck, "x", "Encode.SettingUnknown"},
		{TrayEnabled, "true", "Encode.SettingInvalid"},
		{UpdatesCheck, "hourly", "Encode.SettingInvalid"},
		{UpdatesCheck, true, "Encode.SettingInvalid"},
		{UITheme, nil, "Encode.SettingInvalid"},
	}
	for _, tt := range tests {
		_, err := Encode(tt.key, tt.value)
		errtest.Route(t, err, tt.wantRoute)
	}
}

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		key, text string
		want      any
	}{
		{TrayEnabled, "true", true}, {NotifyUpdates, "false", false}, {UpdatesCheck, "weekly", CheckWeekly}, {UITheme, "light", ThemeLight},
	} {
		got, err := Parse(tt.key, tt.text)
		if err != nil || got != tt.want {
			t.Errorf("Parse(%s, %s) = %v, %v", tt.key, tt.text, got, err)
		}
	}
	_, err := Parse("nope", "true")
	errtest.Route(t, err, "Parse.SettingTextUnknown")
	for key, text := range map[string]string{TrayEnabled: "yes", UpdatesCheck: "Daily", UITheme: ""} {
		_, err := Parse(key, text)
		meta := errtest.Route(t, err, "Parse.SettingTextInvalid")
		if meta["want"] == "" {
			t.Errorf("metadata = %v", meta)
		}
	}
}

func TestFormat(t *testing.T) {
	if Format(true) != "true" || Format(false) != "false" || Format("daily") != "daily" || Format(3) != "" {
		t.Error("Format is wrong")
	}
}

func TestTheTextSetting(t *testing.T) {
	if Default().String(TerminalCommand) != "" {
		t.Error("terminal.command has a default")
	}
	for _, value := range []string{"wezterm start --", `foot -a "x y"`, ""} {
		text, err := Encode(TerminalCommand, value)
		if err != nil {
			t.Fatalf("Encode(%q): %v", value, err)
		}
		s, problems := FromSaved(map[string]string{TerminalCommand: text})
		if len(problems) != 0 || s.String(TerminalCommand) != value {
			t.Errorf("%q read back as %q, %v", value, s.String(TerminalCommand), problems)
		}
		if got, err := Parse(TerminalCommand, value); err != nil || got != value {
			t.Errorf("Parse(%q) = %v, %v", value, got, err)
		}
	}
	for _, value := range []any{"a\nb", "a\tb", "a\x1bb", "a\u202eb", strings.Repeat("x", MaxTextRunes+1), true} {
		_, err := Encode(TerminalCommand, value)
		errtest.Route(t, err, "Encode.SettingInvalid")
	}
	_, err := Parse(TerminalCommand, "a\nb")
	meta := errtest.Route(t, err, "Parse.SettingTextInvalid")
	if meta["want"] != "one line of at most 200 characters" {
		t.Errorf("metadata = %v", meta)
	}
}

func TestTheTeamSetting(t *testing.T) {
	if Default().String(IOSTeam) != "" {
		t.Error("ios.team has a default")
	}
	for _, value := range []string{"Q7W3E9R2T5", "ABCDE12345", ""} {
		text, err := Encode(IOSTeam, value)
		if err != nil {
			t.Fatalf("Encode(%q): %v", value, err)
		}
		if s, problems := FromSaved(map[string]string{IOSTeam: text}); len(problems) != 0 || s.String(IOSTeam) != value {
			t.Errorf("%q read back as %q, %v", value, s.String(IOSTeam), problems)
		}
		if got, err := Parse(IOSTeam, value); err != nil || got != value {
			t.Errorf("Parse(%q) = %v, %v", value, got, err)
		}
	}
	for _, value := range []string{"q7w3e9r2t5", "Q7W3E9R2T", "Q7W3E9R2T5X", "Q7W3E9R2T-", " Q7W3E9R2T", "-Q7W3E9R2T"} {
		_, err := Encode(IOSTeam, value)
		errtest.Route(t, err, "Encode.SettingInvalid")
	}
	_, err := Parse(IOSTeam, "team")
	if meta := errtest.Route(t, err, "Parse.SettingTextInvalid"); meta["want"] != "ten characters of A-Z and 0-9, or nothing" {
		t.Errorf("metadata = %v", meta)
	}
	// A saved value that no longer fits goes back to the default.
	if s, problems := FromSaved(map[string]string{IOSTeam: `"--team"`}); len(problems) != 1 || s.String(IOSTeam) != "" {
		t.Errorf("a bad saved team: %q, %v", s.String(IOSTeam), problems)
	}
}
