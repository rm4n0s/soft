package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/sanitize"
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
	case Expiring:
		return "about to expire"
	case Expired:
		return "expired"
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
	case Signing:
		return "signing"
	case Removing:
		return "removing"
	case Sending:
		return "sending to Claude"
	case Waiting:
		return "waiting for Claude"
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
		return "Keep in the system tray", "The desktop app stays in the tray while it runs; its close button hides it."
	case settings.LoginStart:
		return "Start at login", "The desktop app starts when you log in, in the tray when that is on."
	case settings.UpdatesCheck:
		return "Look for updates", "When the apps look for updates by themselves. They never install them."
	case settings.NotifyUpdates:
		return "Notify about updates", "The desktop app shows a notification when it found updates by itself."
	case settings.UITheme:
		return "Theme", "Light, dark, or as the system says."
	case settings.LLMModel:
		return "Language model", "The Claude model of reviews and about. With none, nothing is sent."
	case settings.TerminalCommand:
		return "Terminal", "Opens command-line programs, such as wezterm start --; empty finds one."
	case settings.IOSTeam:
		return "Apple team", "Signs apps for iPhones and iPads; empty reads it from Xcode's certificate."
	}
	return key, ""
}

// ModelText is what a choice of llm.model is good at, as the UIs explain it.
func ModelText(choice string) string {
	switch choice {
	case settings.ModelNone:
		return "No model: nothing is sent, and reviews and about are off."
	case settings.ModelOpus:
		return "Thorough reviews of code; the default choice."
	case settings.ModelSonnet:
		return "Cheaper and faster; somewhat less thorough on subtle problems."
	case settings.ModelHaiku:
		return "Much cheaper; enough for about, weak for reviews of code."
	case settings.ModelFable:
		return "The most capable, and the most expensive."
	}
	return ""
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
	case settings.ModelNone:
		return "none"
	case settings.ModelOpus:
		return "Claude Opus 5.5"
	case settings.ModelSonnet:
		return "Claude Sonnet 5.5"
	case settings.ModelHaiku:
		return "Claude Haiku 5.5"
	case settings.ModelFable:
		return "Claude Fable 5.2"
	}
	return choice
}

// maxWordsValue is the most characters of one value that a result sentence keeps.
const maxWordsValue = 200

// safeValue makes a value safe to put into a sentence.
func safeValue(s string) string {
	return sanitize.Display(s, maxWordsValue)
}

// menuNote says the menu entry of a program, when it has one: " (menu entry: App)".
func menuNote(menu string) string {
	if menu == "" {
		return ""
	}
	return " (menu entry: " + safeValue(menu) + ")"
}

// requiredNote says why a program that nobody asked for was installed: ", which gapp requires".
func requiredNote(requiredBy string) string {
	if requiredBy == "" {
		return ""
	}
	return ", which " + safeValue(requiredBy) + " requires"
}

// InstallWords says what an install did to one program: "installed app v1.4.2 (menu entry:
// App)", "app v1.4.2 is already installed", "updated app v1.4.1 -> v1.4.2"; for a program that
// was installed because another requires it, "installed app v1.4.2, which gapp requires".
func InstallWords(r InstallResult) string {
	note := menuNote(r.Menu) + requiredNote(r.RequiredBy)
	switch r.Before {
	case "":
		return "installed " + safeValue(r.Name) + " " + safeValue(r.After) + note
	case r.After:
		return safeValue(r.Name) + " " + safeValue(r.After) + " is already installed" + note
	}
	return "updated " + safeValue(r.Name) + " " + safeValue(r.Before) + " -> " + safeValue(r.After) + note
}

// UpdateWords says what an update did to one program: "updated app v1.4.1 -> v1.4.2", "installed
// app v1.4.2 again", "app was not updated", "app v1.4.2 is up to date".
func UpdateWords(r UpdateResult) string {
	switch {
	case r.RequiredBy != "":
		return "installed " + safeValue(r.Name) + " " + safeValue(r.After) + menuNote(r.Menu) + requiredNote(r.RequiredBy)
	case r.Updated && r.State == Missing:
		return "installed " + safeValue(r.Name) + " " + safeValue(r.After) + " again" + menuNote(r.Menu)
	case r.Updated:
		return "updated " + safeValue(r.Name) + " " + safeValue(r.Before) + " -> " + safeValue(r.After) + menuNote(r.Menu)
	case r.Err != nil || r.State == CheckFailed:
		return safeValue(r.Name) + " was not updated"
	}
	return safeValue(r.Name) + " " + safeValue(r.After) + " is " + StateWords(r.State)
}

// RemoveWords says that a program was removed: "removed app".
func RemoveWords(name string) string {
	return "removed " + safeValue(name)
}

// WarningWords is a warning as the programs show it: "warning: …".
func WarningWords(w string) string {
	return "warning: " + safeValue(w)
}

// NoProgramsWords is what the programs say of an empty list.
const NoProgramsWords = "No programs are installed by Soft."

// CheckWords sums up a check in one sentence: "1 update available", "everything is up to
// date", "2 updates available, 1 program missing, the check failed for 1 program".
func CheckWords(results []CheckResult) string {
	if len(results) == 0 {
		return NoProgramsWords
	}
	counts := map[State]int{}
	for _, r := range results {
		counts[r.State]++
	}
	var parts []string
	if n := counts[Outdated]; n > 0 {
		parts = append(parts, plural(n, "update available", "updates available"))
	}
	if n := counts[Missing]; n > 0 {
		parts = append(parts, plural(n, "program missing", "programs missing"))
	}
	if n := counts[Expiring]; n > 0 {
		parts = append(parts, plural(n, "app about to expire", "apps about to expire"))
	}
	if n := counts[Expired]; n > 0 {
		parts = append(parts, plural(n, "app expired", "apps expired"))
	}
	if n := counts[CheckFailed]; n > 0 {
		parts = append(parts, "the check failed for "+plural(n, "program", "programs"))
	}
	if len(parts) == 0 {
		return "everything is up to date"
	}
	return strings.Join(parts, ", ")
}

// plural says n things: "1 program", "3 programs".
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// WhenWords writes a time for the details of a program: in UTC, with how long ago when that is
// less than a month ("2026-11-24 12:00 UTC (3 d ago)"), and "never" for a zero time. UTC keeps
// what the UIs show the same on every machine.
func WhenWords(t, now time.Time) string {
	if t.IsZero() {
		return "never"
	}
	text := t.UTC().Format("2006-01-02 15:04 UTC")
	if now.Sub(t) < 30*24*time.Hour {
		text += " (" + Ago(t, now) + ")"
	}
	return text
}

// UpdatesAvailableWords is what the desktop app's notification says after a check it started
// by itself: "1 update is available", "3 updates are available".
func UpdatesAvailableWords(n int) string {
	if n == 1 {
		return "1 update is available"
	}
	return fmt.Sprintf("%d updates are available", n)
}
