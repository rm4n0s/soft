package app

import (
	"fmt"
	"strings"

	"github.com/rm4n0s/soft/internal/core/store"
)

// ReportTitle names a report, as its window's title: "Review of viewer v1.0.0", "About viewer
// v1.0.0".
func ReportTitle(r Report) string {
	kind := "Review of "
	if r.Kind == store.ReportAbout {
		kind = "About "
	}
	return kind + safeValue(subjectName(r.Program, r.Module)) + " " + safeValue(r.Version)
}

// SentLines say what was sent for a report: how many files, how large, the tokens counted, and
// what was left out.
func SentLines(s Sent) []string {
	lines := []string{fmt.Sprintf("%s, %s sent; %s tokens in, %s out.", plural(s.Files, "file", "files"), Size(s.Bytes), thousands(s.InputTokens), thousands(s.OutputTokens))}
	if n := len(s.LeftOut) + s.MoreLeftOut; n > 0 {
		names := make([]string, 0, len(s.LeftOut))
		for _, l := range s.LeftOut {
			names = append(names, safeValue(l.Path))
		}
		more := ""
		if n > len(names) {
			more = fmt.Sprintf(" and %d more", n-len(names))
		}
		lines = append(lines, fmt.Sprintf("Left out: %s%s.", strings.Join(names, ", "), more))
	}
	return lines
}

// FindingPlace is where a finding is: "report.go:41", the file alone, or "".
func FindingPlace(f Finding) string {
	where := ReportText(f.File)
	if where != "" && f.Line > 0 {
		where += fmt.Sprintf(":%d", f.Line)
	}
	return where
}

// FindingCopyText is a finding as plain text, made safe: its severity and title, where it is,
// what it is and what to do.
func FindingCopyText(f Finding) string {
	lines := []string{strings.ToUpper(ReportText(f.Severity)) + "  " + ReportText(f.Title)}
	if where := FindingPlace(f); where != "" {
		lines = append(lines, where)
	}
	if f.What != "" {
		lines = append(lines, "", ReportText(f.What))
	}
	if f.Fix != "" {
		lines = append(lines, "", "What to do: "+ReportText(f.Fix))
	}
	return strings.Join(lines, "\n") + "\n"
}

// ReportCopyText is a report as plain text, made safe as the UIs show it (docs/SPEC.md D44): its
// header (with when, as the UI writes times), the review or the about, what was sent, and for a
// review the advice that it is no guarantee.
func ReportCopyText(r Report, when string) string {
	lines := []string{ReportHeader(r, "", when), ""}
	switch {
	case r.Review != nil:
		lines = append(lines, ReviewLines(*r.Review)...)
	case r.About != nil:
		lines = append(lines, AboutLines(*r.About)...)
	}
	lines = append(lines, "")
	lines = append(lines, SentLines(r.Sent)...)
	if r.Review != nil {
		lines = append(lines, "", ReviewAdvice)
	}
	return strings.Join(lines, "\n") + "\n"
}
