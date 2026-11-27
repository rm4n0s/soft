package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/archtest"
)

// moduleRoot returns the folder with go.mod.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test")
		}
		dir = parent
	}
}

// withoutSentences are the folders whose Tags no program shows: the architecture tests and the
// helpers of tests.
var withoutSentences = []string{"internal/archtest/", "internal/core/gotool/gotooltest/", "internal/core/desktop/desktoptest/", "internal/app/apptest/", "cmd/"}

func TestEveryTagHasAMessage(t *testing.T) {
	report, err := archtest.ScanTags(moduleRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]bool{}
	var missing []string
	for _, use := range report.Uses {
		all[use.Tag] = true
		skip := false
		for _, prefix := range withoutSentences {
			skip = skip || strings.HasPrefix(use.File, prefix)
		}
		if skip {
			continue
		}
		_, ok := messages[use.Tag]
		for prefix := range fileTags {
			ok = ok || strings.HasPrefix(use.Tag, prefix)
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("%s (%s:%d)", use.Tag, use.File, use.Line))
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("these Tags have no sentence in messages:\n\t%s", strings.Join(missing, "\n\t"))
	}
	var stale []string
	for name := range messages {
		if !all[name] {
			stale = append(stale, name)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("these sentences are for Tags that no error has any more: %v", stale)
	}
}

// placeholders returns the keys in the braces of a sentence.
func placeholders(sentence string) []string {
	var keys []string
	for {
		open := strings.IndexByte(sentence, '{')
		if open < 0 {
			return keys
		}
		end := strings.IndexByte(sentence[open:], '}')
		if end < 0 {
			return append(keys, "<unclosed>")
		}
		keys = append(keys, sentence[open+1:open+end])
		sentence = sentence[open+end+1:]
	}
}

func TestSentencesAreWellFormed(t *testing.T) {
	check := func(name, sentence string) {
		appErr := errors.NewErr(name, io.EOF)
		for _, key := range placeholders(sentence) {
			if key == "" || strings.ContainsAny(key, " {") || key == "<unclosed>" {
				t.Errorf("%s: a placeholder is not well formed: %q", name, sentence)
			}
			_ = appErr.SetMetadata(key, "VALUE")
		}
		got := Message(appErr)
		if strings.ContainsAny(got, "{}") || strings.Contains(got, "?") != strings.Contains(sentence, "?") {
			t.Errorf("%s: filled in, the sentence is %q", name, got)
		}
		if !strings.HasSuffix(got, ".") && !strings.HasSuffix(got, "?") {
			t.Errorf("%s: the sentence does not end with a full stop: %q", name, got)
		}
		if sentence != strings.TrimSpace(sentence) || strings.Contains(sentence, "  ") {
			t.Errorf("%s: odd spacing in %q", name, sentence)
		}
	}
	for name, sentence := range messages {
		check(name, sentence)
	}
	for prefix, sentence := range fileTags {
		check(prefix+"Example", sentence)
	}
}

func TestMessage(t *testing.T) {
	hostile := "evil\x1b[31m\u202Ename\nExec=/bin/sh"
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, ""},
		{"a sentence with metadata", errors.New(TagProgramNotInstalled, "x", "program", "app"), "No program named app is installed by Soft."},
		{"hostile metadata is made safe", errors.New(TagProgramNotInstalled, "x", "program", hostile),
			"No program named evil�[31m�name�Exec=/bin/sh is installed by Soft."},
		{"a missing key", errors.New(TagProgramNotInstalled, "x"), "No program named ? is installed by Soft."},
		{"the cause", errors.NewErr("StorageFileOpenFailed", io.ErrUnexpectedEOF).SetMetadata("path", "/p"), "/p cannot be opened: unexpected EOF."},
		{"a file Tag", errors.New("TomlKeyDuplicate", "the key is given twice", "line", 3), "The module's soft.toml cannot be read, line 3: the key is given twice."},
		{"an unknown Tag", errors.New("SomethingNew", "a text of its own\x07"), "a text of its own�"},
		{"not ours", io.EOF, "EOF"},
		{"the tail of a failed Go command", errors.New(gotoolInstallFailed, "x", "arg", "a@latest", "output", "1\n2\n3\n4\n5\n6\x1b\n"),
			"go install a@latest failed.\n  2\n  3\n  4\n  5\n  6�"},
		{"several", errors.Join(errors.New(TagProgramNotInstalled, "x", "program", "a"), errors.New(TagRemoveNoNames, "x")),
			"No program named a is installed by Soft.\nName at least one program to remove."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Message(tt.err); got != tt.want {
				t.Errorf("Message() =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

// gotoolInstallFailed is the Tag of a failed go install.
const gotoolInstallFailed = "GoInstallFailed"
