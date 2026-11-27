package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// securityLink is a test named in docs/SECURITY.md: [`TestName`](../path/to/file_test.go).
var securityLink = regexp.MustCompile("\\[`(Test\\w+)`\\]\\(\\.\\./([^)]+_test\\.go)\\)")

// TestSecurityNamesRealTests checks docs/SECURITY.md: every test it links to is a function of the
// file it links, and every rule (a "## " section, but the last, which says what is not checked)
// names a test.
func TestSecurityNamesRealTests(t *testing.T) {
	root := moduleRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "docs", "SECURITY.md"))
	if err != nil {
		t.Fatal(err)
	}
	sections := strings.Split(string(data), "\n## ")[1:]
	if len(sections) < 2 {
		t.Fatalf("docs/SECURITY.md has %d sections", len(sections))
	}
	sources := map[string]string{}
	for _, section := range sections {
		heading, _, _ := strings.Cut(section, "\n")
		links := securityLink.FindAllStringSubmatch(section, -1)
		if heading == "What Soft does not check" {
			continue
		}
		if len(links) == 0 {
			t.Errorf("the rule %q names no test", heading)
		}
		for _, l := range links {
			name, file := l[1], l[2]
			src, ok := sources[file]
			if !ok {
				b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
				if err != nil {
					t.Errorf("the rule %q names %s in %s: %v", heading, name, file, err)
					continue
				}
				src = string(b)
				sources[file] = src
			}
			if !strings.Contains(src, "\nfunc "+name+"(t *testing.T) {") {
				t.Errorf("the rule %q names %s, which is no test of %s", heading, name, file)
			}
		}
	}
}
