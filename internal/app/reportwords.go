package app

import (
	"fmt"
	"strings"

	"github.com/rm4n0s/soft/internal/core/sanitize"
	"github.com/rm4n0s/soft/internal/core/store"
)

// maxReportValue is the most characters of one text of a report that the words keep; the texts
// are bounded already, and this makes them safe.
const maxReportValue = 2000

// ReportText makes a text of a report safe to show.
func ReportText(s string) string {
	return sanitize.Display(s, maxReportValue)
}

// Size says a number of bytes as the UIs do: "820 B", "12 KiB", "1.0 MiB".
func Size(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%d KiB", (n+512)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
}

// QuestionWords are the lines of the question that a review or about asks before it sends
// anything: what goes where (docs/SPEC.md §7.5 "Before sending").
func QuestionWords(q Question) []string {
	what := "the source of " + safeValue(subjectName(q.Program, q.Module)) + " " + safeValue(q.Version)
	verb := "for a review of its code"
	if q.Kind == store.ReportAbout {
		verb = "to find out about it and its developer"
	}
	lines := []string{
		fmt.Sprintf("Soft will send %s to %s (%s) %s, over the Claude API:", what, ChoiceWords(q.Model), safeValue(q.Model), verb),
		fmt.Sprintf("  %s, %s, about %s tokens.", plural(q.Files, "file", "files"), Size(q.Bytes), thousands(q.Tokens)),
	}
	if q.WebSearch {
		lines = append(lines, "  Claude may also search the web for the project and its developer.")
	}
	if n := len(q.LeftOut) + q.MoreLeftOut; n > 0 {
		names := make([]string, 0, 3)
		for _, l := range q.LeftOut[:min(3, len(q.LeftOut))] {
			names = append(names, safeValue(l.Path))
		}
		more := ""
		if n > len(names) {
			more = fmt.Sprintf(" and %d more", n-len(names))
		}
		lines = append(lines, fmt.Sprintf("  Left out: %s%s.", strings.Join(names, ", "), more))
	}
	return lines
}

// thousands writes a number with a comma every three digits.
func thousands(n int64) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// VerdictWords is how the UIs say a review's verdict.
func VerdictWords(verdict string) string {
	switch verdict {
	case VerdictNoConcerns:
		return "no concerns"
	case VerdictConcerns:
		return "concerns"
	case VerdictDangerous:
		return "dangerous"
	}
	return ReportText(verdict)
}

// ReviewAdvice is what the UIs say under every review: what it cannot promise (docs/SPEC.md §17).
const ReviewAdvice = "A review is advice from a model that read code written by others, and can be misled by it; it is no guarantee."

// ReportHeader is the first line of a report: what it is, of which version, by which model, and
// when (as the UI writes times); installed is the version installed now, said when it differs.
func ReportHeader(r Report, installed, when string) string {
	kind := "Review of"
	if r.Kind == store.ReportAbout {
		kind = "About"
	}
	line := fmt.Sprintf("%s %s %s, by %s, %s", kind, safeValue(subjectName(r.Program, r.Module)), safeValue(r.Version), ChoiceWords(r.Model), when)
	if installed != "" && installed != r.Version {
		line += " (installed now: " + safeValue(installed) + ")"
	}
	return line
}

// ReviewLines are the lines of a review: the verdict, the summary, and the findings by severity.
func ReviewLines(r Review) []string {
	lines := []string{"Verdict: " + VerdictWords(r.Verdict), ReportText(r.Summary)}
	if len(r.Findings) == 0 {
		lines = append(lines, "No findings.")
	}
	for _, f := range r.Findings {
		where := ReportText(f.File)
		if f.Line > 0 {
			where += fmt.Sprintf(":%d", f.Line)
		}
		head := strings.ToUpper(ReportText(f.Severity)) + "  " + ReportText(f.Title)
		if where != "" {
			head += "  (" + where + ")"
		}
		lines = append(lines, "", head)
		if f.What != "" {
			lines = append(lines, "  "+ReportText(f.What))
		}
		if f.Fix != "" {
			lines = append(lines, "  What to do: "+ReportText(f.Fix))
		}
	}
	return lines
}

// AboutLines are the lines of about: what the application is, and its developer.
func AboutLines(a About) []string {
	field := func(label, value string) string {
		if value == "" {
			value = "not known"
		}
		return label + ": " + ReportText(value)
	}
	d := a.Developer
	lines := []string{ReportText(a.Summary), "", field("License", a.License), field("Platforms", a.Platforms), field("Needs", a.Needs), "",
		field("Developer", d.Name) + kindWords(d.Kind), field("Profile", d.Profile), field("Activity", d.Activity)}
	if len(d.OtherProjects) > 0 {
		names := make([]string, 0, len(d.OtherProjects))
		for _, p := range d.OtherProjects {
			names = append(names, ReportText(p))
		}
		lines = append(lines, "Other projects: "+strings.Join(names, ", "))
	}
	if len(a.Sources) > 0 {
		lines = append(lines, "", "Sources:")
		for _, s := range a.Sources {
			lines = append(lines, "  "+ReportText(s))
		}
	}
	return lines
}

// kindWords says what kind of developer it is, after the name.
func kindWords(kind string) string {
	switch kind {
	case DeveloperPerson:
		return " (a person)"
	case DeveloperOrganization:
		return " (an organization)"
	}
	return ""
}

// subjectName is how a report or a question names what it is of: the installed program, else the
// module.
func subjectName(program, module string) string {
	if program != "" {
		return program
	}
	return module
}
