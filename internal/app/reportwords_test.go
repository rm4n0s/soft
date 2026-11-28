package app

import (
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/source"
	"github.com/rm4n0s/soft/internal/core/store"
)

func TestSizeAndThousands(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1 KiB", 48211: "47 KiB", 1 << 20: "1.0 MiB", 3 << 19: "1.5 MiB"} {
		if got := Size(n); got != want {
			t.Errorf("Size(%d) = %q, want %q", n, got, want)
		}
	}
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567"} {
		if got := thousands(n); got != want {
			t.Errorf("thousands(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestQuestionWordsAreSafe(t *testing.T) {
	q := Question{Program: "evil\x1b[2J", Kind: store.ReportReview, Version: "v1\u202e", Model: "claude-opus-5-5", Files: 1, Bytes: 10, Tokens: 3,
		LeftOut: []source.LeftOut{{Path: "a\x1b", Why: source.WhyBinary}, {Path: "b", Why: source.WhyBinary}, {Path: "c", Why: source.WhyBinary}, {Path: "d", Why: source.WhyBinary}}, MoreLeftOut: 5}
	text := strings.Join(QuestionWords(q), "\n")
	if strings.ContainsAny(text, "\x1b\u202e") {
		t.Errorf("unsafe question: %q", text)
	}
	if !strings.Contains(text, "1 file, 10 B, about 3 tokens.") || !strings.Contains(text, "and 6 more.") {
		t.Errorf("question:\n%s", text)
	}
	lines := strings.Join(AboutLines(About{Developer: Developer{Kind: DeveloperOrganization, Name: "Org\x1b"}}), "\n")
	if strings.Contains(lines, "\x1b") || !strings.Contains(lines, "(an organization)") || !strings.Contains(lines, "License: not known") {
		t.Errorf("about:\n%s", lines)
	}
	if VerdictWords("weird\x1b") != "weird\uFFFD" || VerdictWords(VerdictDangerous) != "dangerous" {
		t.Error("VerdictWords")
	}
}

func TestTheWordsOfAModulesReport(t *testing.T) {
	q := QuestionWords(Question{Module: "example.com/viewer", Kind: "review", Version: "v1.0.0", Model: "claude-opus-5-5"})
	if !strings.Contains(q[0], "the source of example.com/viewer v1.0.0") {
		t.Errorf("QuestionWords = %q", q[0])
	}
	h := ReportHeader(Report{Module: "example.com/viewer", Kind: "about", Version: "v1.0.0", Model: "claude-opus-5-5"}, "", "now")
	if !strings.HasPrefix(h, "About example.com/viewer v1.0.0") {
		t.Errorf("ReportHeader = %q", h)
	}
}
