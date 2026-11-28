package app

import (
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/source"
	"github.com/rm4n0s/soft/internal/core/store"
)

func TestReportTitle(t *testing.T) {
	tests := []struct {
		name string
		r    Report
		want string
	}{
		{"review", Report{Program: "viewer", Kind: store.ReportReview, Version: "v1.0.0"}, "Review of viewer v1.0.0"},
		{"about", Report{Program: "viewer", Kind: store.ReportAbout, Version: "v1.0.0"}, "About viewer v1.0.0"},
		{"module", Report{Module: "example.com/viewer", Kind: store.ReportReview, Version: "v2.0.0"}, "Review of example.com/viewer v2.0.0"},
		{"hostile", Report{Program: "evil\x1b[2J", Kind: store.ReportReview, Version: "v1\u202e"}, "Review of evil\uFFFD[2J v1\uFFFD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ReportTitle(tt.r); got != tt.want {
				t.Errorf("ReportTitle = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSentLines(t *testing.T) {
	tests := []struct {
		name string
		s    Sent
		want []string
	}{
		{"all sent", Sent{Files: 12, Bytes: 48_128, InputTokens: 13_502, OutputTokens: 1_204}, []string{"12 files, 47 KiB sent; 13,502 tokens in, 1,204 out."}},
		{"one file", Sent{Files: 1, Bytes: 10, InputTokens: 3, OutputTokens: 2}, []string{"1 file, 10 B sent; 3 tokens in, 2 out."}},
		{"left out", Sent{Files: 2, Bytes: 10, LeftOut: []source.LeftOut{{Path: "big.bin\x1b"}, {Path: "logo.png"}}, MoreLeftOut: 3},
			[]string{"2 files, 10 B sent; 0 tokens in, 0 out.", "Left out: big.bin\uFFFD, logo.png and 3 more."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SentLines(tt.s)
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("SentLines = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFindingCopyText(t *testing.T) {
	tests := []struct {
		name  string
		f     Finding
		place string
		want  string
	}{
		{"whole", Finding{Severity: "medium", Title: "Sends crash reports", File: "report.go", Line: 41, What: "It posts the stack.", Fix: "Turn it off."},
			"report.go:41", "MEDIUM  Sends crash reports\nreport.go:41\n\nIt posts the stack.\n\nWhat to do: Turn it off.\n"},
		{"file only", Finding{Severity: "low", Title: "Keeps a cache", File: "cache.go"}, "cache.go", "LOW  Keeps a cache\ncache.go\n"},
		{"no place", Finding{Severity: "info", Title: "Reads its configuration", Line: 3}, "", "INFO  Reads its configuration\n"},
		{"hostile", Finding{Severity: "high\x1b", Title: "Bad\u202e", File: "a\a.go", What: "x\x1b[2J"}, "a\uFFFD.go", "HIGH\uFFFD  Bad\uFFFD\na\uFFFD.go\n\nx\uFFFD[2J\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FindingPlace(tt.f); got != tt.place {
				t.Errorf("FindingPlace = %q, want %q", got, tt.place)
			}
			if got := FindingCopyText(tt.f); got != tt.want {
				t.Errorf("FindingCopyText = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReportCopyText(t *testing.T) {
	sent := Sent{Files: 12, Bytes: 48_128, InputTokens: 13_502, OutputTokens: 1_204}
	review := Report{Program: "viewer", Kind: store.ReportReview, Version: "v1.0.0", Model: "claude-opus-5-5", Sent: sent,
		Review: &Review{Verdict: VerdictConcerns, Summary: "It sends a crash report home.\x1b[2J", Findings: []Finding{
			{Severity: "medium", Title: "Sends crash reports", File: "report.go", Line: 41, What: "It posts the stack.", Fix: "Turn it off."},
		}}}
	about := Report{Program: "viewer", Kind: store.ReportAbout, Version: "v1.0.0", Model: "claude-opus-5-5", Sent: sent,
		About: &About{Summary: "A small viewer.", License: "MIT", Developer: Developer{Name: "Someone\u202e", Kind: DeveloperPerson}}}
	tests := []struct {
		name     string
		r        Report
		contains []string
		advice   bool
	}{
		{"review", review, []string{ReportHeader(review, "", "just now"), "Sends crash reports", "report.go:41", "Turn it off.", "12 files, 47 KiB sent"}, true},
		{"about", about, []string{ReportHeader(about, "", "just now"), "A small viewer.", "MIT", "Someone", "12 files, 47 KiB sent"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ReportCopyText(tt.r, "just now")
			for _, want := range tt.contains {
				if !strings.Contains(got, want) {
					t.Errorf("the copy lacks %q:\n%s", want, got)
				}
			}
			if strings.Contains(got, ReviewAdvice) != tt.advice {
				t.Errorf("the advice is there: %v, want %v:\n%s", !tt.advice, tt.advice, got)
			}
			if strings.ContainsAny(got, "\x1b\u202e") {
				t.Errorf("unsafe copy: %q", got)
			}
			if !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n") {
				t.Errorf("the copy does not end with one newline: %q", got)
			}
		})
	}
}
