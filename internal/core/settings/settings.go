// Package settings is Soft's settings (docs/SPEC.md §13.1): their names, kinds, defaults and
// checks. It knows no SQL: the store keeps each value as JSON text, and this package says what
// the text means.
package settings

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/sanitize"
)

// The Tags of this package's errors.
const (
	TagUnknown      = "SettingUnknown"
	TagInvalid      = "SettingInvalid"
	TagTextUnknown  = "SettingTextUnknown"
	TagTextInvalid  = "SettingTextInvalid"
	TagEncodeFailed = "SettingEncodeFailed"
)

// The keys of the settings.
const (
	TrayEnabled   = "tray.enabled"
	LoginStart    = "login.start"
	UpdatesCheck  = "updates.check"
	NotifyUpdates = "notify.updates"
	UITheme       = "ui.theme"
	// TerminalCommand is the terminal that opens command-line programs (docs/SPEC.md §12.7).
	TerminalCommand = "terminal.command"
	// IOSTeam is the Apple development team that signs a build for an iOS device (docs/SPEC.md
	// §23.3); empty takes it from the keychain's Apple Development certificates.
	IOSTeam  = "ios.team"
	LLMModel = "llm.model"
	// LastCheck is when a check that updates.check started last ran; it is kept with the
	// settings and is not shown as one.
	LastCheck = "updates.lastCheck"
)

// The choices of updates.check.
const (
	CheckNever   = "never"
	CheckOnStart = "onStart"
	CheckDaily   = "daily"
	CheckWeekly  = "weekly"
)

// The choices of ui.theme.
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// The choices of llm.model: none, or a Claude model by its id (docs/SPEC.md §13.1, D23).
const (
	ModelNone   = "none"
	ModelOpus   = "claude-opus-5-5"
	ModelSonnet = "claude-sonnet-5-5"
	ModelHaiku  = "claude-haiku-5-5"
	ModelFable  = "claude-fable-5-2"
)

// Kind is the kind of a setting's value.
type Kind int

// The kinds of settings.
const (
	// KindBool is true or false.
	KindBool Kind = iota + 1
	// KindChoice is one of a list of names.
	KindChoice
	// KindText is a line of text of at most MaxTextRunes characters, without control
	// characters.
	KindText
)

// MaxTextRunes is the longest value of a KindText setting.
const MaxTextRunes = 200

// Def defines a setting.
type Def struct {
	// Key names the setting.
	Key string
	// Kind is the kind of its value.
	Kind Kind
	// Default is its value when it was not set: a bool or a string.
	Default any
	// Choices are the names a KindChoice setting may have.
	Choices []string
	// DesktopOnly says that only the desktop app uses it.
	DesktopOnly bool
	// Pattern, when set, is what a KindText value other than the empty one must match; Want
	// says it in words.
	Pattern *regexp.Regexp
	Want    string
}

// teamPattern is an Apple development team: ten characters of A-Z and 0-9.
var teamPattern = regexp.MustCompile(`^[A-Z0-9]{10}$`)

// Schema returns the settings in the order the UIs show them.
func Schema() []Def {
	return []Def{
		{Key: TrayEnabled, Kind: KindBool, Default: false, DesktopOnly: true},
		{Key: LoginStart, Kind: KindBool, Default: false, DesktopOnly: true},
		{Key: UpdatesCheck, Kind: KindChoice, Default: CheckNever, Choices: []string{CheckNever, CheckOnStart, CheckDaily, CheckWeekly}},
		{Key: NotifyUpdates, Kind: KindBool, Default: true, DesktopOnly: true},
		{Key: UITheme, Kind: KindChoice, Default: ThemeSystem, Choices: []string{ThemeSystem, ThemeLight, ThemeDark}, DesktopOnly: true},
		{Key: TerminalCommand, Kind: KindText, Default: ""},
		{Key: IOSTeam, Kind: KindText, Default: "", Pattern: teamPattern, Want: "ten characters of A-Z and 0-9, or nothing"},
		{Key: LLMModel, Kind: KindChoice, Default: ModelNone, Choices: []string{ModelNone, ModelOpus, ModelSonnet, ModelHaiku, ModelFable}},
	}
}

// Lookup returns the definition of a setting.
func Lookup(key string) (Def, bool) {
	for _, d := range Schema() {
		if d.Key == key {
			return d, true
		}
	}
	return Def{}, false
}

// valid says whether a value fits a definition.
func (d Def) valid(value any) bool {
	switch d.Kind {
	case KindBool:
		_, ok := value.(bool)
		return ok
	case KindChoice:
		s, ok := value.(string)
		if !ok {
			return false
		}
		for _, c := range d.Choices {
			if c == s {
				return true
			}
		}
	case KindText:
		s, ok := value.(string)
		return ok && utf8.ValidString(s) && utf8.RuneCountInString(s) <= MaxTextRunes && !sanitize.HasUnsafe(s) && !strings.ContainsAny(s, "\t\n\r") &&
			(d.Pattern == nil || s == "" || d.Pattern.MatchString(s))
	}
	return false
}

// Encode checks a value for a setting and returns the JSON text to save.
func Encode(key string, value any) (string, error) {
	def, ok := Lookup(key)
	if !ok {
		return "", errors.New(TagUnknown, "there is no such setting", "key", key)
	}
	if !def.valid(value) {
		return "", errors.New(TagInvalid, "the value does not fit the setting", "key", key, "choices", strings.Join(def.Choices, ", "))
	}
	if def.Kind == KindBool {
		return Format(value), nil
	}
	if def.Kind == KindText {
		text, err := json.Marshal(value.(string))
		if err != nil {
			return "", errors.NewErr(TagEncodeFailed, err).SetMetadata("key", key)
		}
		return string(text), nil
	}
	// A choice is a plain name (letters only), so it needs no escapes in JSON.
	return `"` + value.(string) + `"`, nil
}

// Parse turns a value typed on the command line into the value of a setting: true or false for
// a boolean, the name of a choice otherwise.
func Parse(key, text string) (any, error) {
	def, ok := Lookup(key)
	if !ok {
		return nil, errors.New(TagTextUnknown, "there is no such setting", "key", key)
	}
	var value any = text
	if def.Kind == KindBool {
		switch text {
		case "true":
			value = true
		case "false":
			value = false
		}
	}
	if !def.valid(value) {
		want := "true or false"
		switch def.Kind {
		case KindChoice:
			want = strings.Join(def.Choices, ", ")
		case KindText:
			want = "one line of at most 200 characters"
			if def.Want != "" {
				want = def.Want
			}
		}
		return nil, errors.New(TagTextInvalid, "the value does not fit the setting", "key", key, "value", text, "want", want)
	}
	return value, nil
}

// Format writes a value as the command line shows it.
func Format(value any) string {
	switch v := value.(type) {
	case bool:
		if v {
			return "true"
		}
		return "false"
	case string:
		return v
	}
	return ""
}

// Snapshot is the value of every setting at one moment. It is a plain value, safe to keep.
type Snapshot struct {
	values    map[string]any
	lastCheck time.Time
}

// Problem is a saved value that does not fit its setting and was replaced by the default.
type Problem struct {
	// Key is the setting.
	Key string
	// Saved is the text that was saved.
	Saved string
}

// FromSaved makes a snapshot from the texts the store kept. A saved value that does not fit
// (written by a newer Soft, or broken) follows the default and is reported as a problem, to be
// logged. Keys this Soft does not know are left out.
func FromSaved(saved map[string]string) (Snapshot, []Problem) {
	s := Snapshot{values: map[string]any{}}
	var problems []Problem
	for _, def := range Schema() {
		s.values[def.Key] = def.Default
		text, ok := saved[def.Key]
		if !ok {
			continue
		}
		var value any
		if err := json.Unmarshal([]byte(text), &value); err != nil || !def.valid(value) {
			problems = append(problems, Problem{Key: def.Key, Saved: text})
			continue
		}
		s.values[def.Key] = value
	}
	if text, ok := saved[LastCheck]; ok {
		var when string
		t, err := time.Time{}, json.Unmarshal([]byte(text), &when)
		if err == nil {
			t, err = time.Parse(time.RFC3339, when)
		}
		if err != nil {
			problems = append(problems, Problem{Key: LastCheck, Saved: text})
		} else {
			s.lastCheck = t
		}
	}
	sort.Slice(problems, func(i, j int) bool { return problems[i].Key < problems[j].Key })
	return s, problems
}

// Default is the snapshot of a Soft whose settings were never set.
func Default() Snapshot {
	s, _ := FromSaved(nil)
	return s
}

// Value returns a setting's value: a bool or a string. It is nil for a key that is no setting.
func (s Snapshot) Value(key string) any {
	if v, ok := s.values[key]; ok {
		return v
	}
	if def, ok := Lookup(key); ok {
		return def.Default
	}
	return nil
}

// Bool returns a boolean setting; false for any other key.
func (s Snapshot) Bool(key string) bool {
	b, _ := s.Value(key).(bool)
	return b
}

// String returns a choice or text setting; "" for any other key.
func (s Snapshot) String(key string) string {
	v, _ := s.Value(key).(string)
	return v
}

// LastCheck is when a check that updates.check started last ran; zero when never.
func (s Snapshot) LastCheck() time.Time {
	return s.lastCheck
}

// EncodeLastCheck returns the text to save as updates.lastCheck.
func EncodeLastCheck(t time.Time) string {
	return `"` + t.UTC().Format(time.RFC3339) + `"`
}
