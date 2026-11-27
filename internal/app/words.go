package app

import (
	"fmt"
	"time"

	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/settings"
)

// StateWords is how the three programs say the state of a program (docs/SPEC.md §13).
func StateWords(s State) string {
	switch s {
	case UpToDate:
		return "up to date"
	case Outdated:
		return "update available"
	case Pinned:
		return "pinned"
	case Missing:
		return "missing"
	case CheckFailed:
		return "check failed"
	}
	return ""
}

// ProgramState is the state the UIs show for a listed program without asking the Go command:
// from its file and what the last check recorded.
func ProgramState(p Program) State {
	switch {
	case p.Missing:
		return Missing
	case p.AvailableVersion != "" && p.AvailableVersion != p.Version:
		return Outdated
	case pkgarg.IsPinned(p.Query):
		return Pinned
	case !p.CheckedAt.IsZero():
		return UpToDate
	}
	return ""
}

// ProgramStateWords is the state of a listed program in words: "update available (v1.5.0)",
// "up to date", "pinned", "missing", or "" when it was never checked.
func ProgramStateWords(p Program) string {
	s := ProgramState(p)
	if s == Outdated {
		return StateWords(s) + " (" + p.AvailableVersion + ")"
	}
	return StateWords(s)
}

// StageWords is how the UIs say a stage.
func StageWords(s StageName) string {
	switch s {
	case Resolving:
		return "looking for updates"
	case Building:
		return "building"
	case Reading:
		return "reading the module"
	case Installing:
		return "installing"
	case Removing:
		return "removing"
	case Done:
		return "done"
	case Failed:
		return "failed"
	}
	return string(s)
}

// Ago says how long ago t was, from now: "just now", "5 min ago", "3 h ago", "2 d ago", and
// the date for what is older than a month. A zero time is "never".
func Ago(t, now time.Time) string {
	if t.IsZero() {
		return "never"
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%d d ago", int(d/(24*time.Hour)))
	}
	return t.Local().Format("2006-01-02")
}

// SettingText is the label of a setting and its one-line explanation, as the UIs show them.
func SettingText(key string) (label, explanation string) {
	switch key {
	case settings.TrayEnabled:
		return "Keep in the system tray", "The desktop app stays in the tray while it runs; closing its window hides it."
	case settings.LoginStart:
		return "Start at login", "The desktop app starts when you log in, in the tray when that is on."
	case settings.UpdatesCheck:
		return "Look for updates", "When the apps look for updates by themselves. They never install one without you."
	case settings.NotifyUpdates:
		return "Notify about updates", "The desktop app shows a notification when it found updates by itself."
	case settings.UITheme:
		return "Theme", "Light, dark, or as the system says."
	}
	return key, ""
}

// ChoiceWords is how the UIs say a choice of a setting.
func ChoiceWords(choice string) string {
	switch choice {
	case settings.CheckNever:
		return "never"
	case settings.CheckOnStart:
		return "when an app starts"
	case settings.CheckDaily:
		return "every day"
	case settings.CheckWeekly:
		return "every week"
	case settings.ThemeSystem:
		return "as the system"
	case settings.ThemeLight:
		return "light"
	case settings.ThemeDark:
		return "dark"
	}
	return choice
}
