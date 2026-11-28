package pkgarg

import (
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestParse(t *testing.T) {
	tests := []struct {
		arg     string
		pkg     string
		query   string
		pinned  bool
		pattern bool
	}{
		{"github.com/someone/app/cmd/app", "github.com/someone/app/cmd/app", "latest", false, false},
		{"github.com/someone/app/cmd/app@latest", "github.com/someone/app/cmd/app", "latest", false, false},
		{"github.com/someone/app/cmd/app@v1.4.2", "github.com/someone/app/cmd/app", "v1.4.2", true, false},
		{"example.com/a@v1.4.2-rc.1+build.5", "example.com/a", "v1.4.2-rc.1+build.5", true, false},
		{"example.com/a@v0.0.0-20261127101500-abcdef123456", "example.com/a", "v0.0.0-20261127101500-abcdef123456", true, false},
		{"example.com/a@v1", "example.com/a", "v1", false, false},
		{"example.com/a@v1.4", "example.com/a", "v1.4", false, false},
		{"example.com/a@main", "example.com/a", "main", false, false},
		{"example.com/a@feature/x", "example.com/a", "feature/x", false, false},
		{"example.com/a@abcdef1", "example.com/a", "abcdef1", false, false},
		{"example.com/a@upgrade", "example.com/a", "upgrade", false, false},
		{"example.com/a/...@latest", "example.com/a/...", "latest", false, true},
		{"example.com/Upper/π@v2.0.0", "example.com/Upper/π", "v2.0.0", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			a, err := Parse(tt.arg)
			if err != nil {
				t.Fatal(err)
			}
			if a.Package != tt.pkg || a.Query != tt.query {
				t.Errorf("Parse() = %+v", a)
			}
			if a.Pinned() != tt.pinned {
				t.Errorf("Pinned() = %v", a.Pinned())
			}
			if a.IsPattern() != tt.pattern {
				t.Errorf("IsPattern() = %v", a.IsPattern())
			}
			if a.String() != tt.pkg+"@"+tt.query {
				t.Errorf("String() = %s", a.String())
			}
		})
	}
}

func TestParseRefuses(t *testing.T) {
	tests := []struct {
		arg       string
		wantRoute string
	}{
		{"", "Parse.ArgumentEmpty"},
		{"@v1.0.0", "Parse.ArgumentEmpty"},
		{".", "Parse.ArgumentLocalPath"},
		{"..", "Parse.ArgumentLocalPath"},
		{"./cmd/app", "Parse.ArgumentLocalPath"},
		{"../app@latest", "Parse.ArgumentLocalPath"},
		{"/home/someone/app", "Parse.ArgumentLocalPath"},
		{"~/app", "Parse.ArgumentLocalPath"},
		{"-toolexec=evil", "Parse.ArgumentInvalid"},
		{"example.com/a b", "Parse.ArgumentInvalid"},
		{"example.com/a\tb", "Parse.ArgumentInvalid"},
		{"example.com/a\nb@latest", "Parse.ArgumentInvalid"},
		{"example.com\\a", "Parse.ArgumentInvalid"},
		{"example.com/a@v1@v2", "Parse.ArgumentInvalid"},
		{"example.com/a\x1b[31m", "Parse.ArgumentInvalid"},
		{"example.com/a\x7f", "Parse.ArgumentInvalid"},
		{"example.com/\xff", "Parse.ArgumentInvalid"},
		{"example.com/a@", "Parse.ArgumentVersionInvalid"},
		{"example.com/a@-x", "Parse.ArgumentVersionInvalid"},
		{"example.com/a@v1 .0", "Parse.ArgumentVersionInvalid"},
		{"example.com/a@v1\x00", "Parse.ArgumentVersionInvalid"},
	}
	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			_, err := Parse(tt.arg)
			meta := errtest.Route(t, err, tt.wantRoute)
			if meta["arg"] != tt.arg {
				t.Errorf("metadata = %v", meta)
			}
		})
	}
}

func TestIsPinned(t *testing.T) {
	for query, want := range map[string]bool{
		"v1.2.3": true, "v0.0.1": true, "v1.2.3-pre": true, "v1.2.3+meta": true, "v2.0.0+incompatible": true,
		"latest": false, "v1": false, "v1.2": false, "1.2.3": false, "v01.2.3": false, "v1.2.3.4": false, "main": false, "": false,
	} {
		if got := IsPinned(query); got != want {
			t.Errorf("IsPinned(%q) = %v, want %v", query, got, want)
		}
	}
}

func TestProgramName(t *testing.T) {
	for pkg, want := range map[string]string{
		"github.com/someone/app/cmd/app": "app",
		"github.com/someone/app":         "app",
		"github.com/someone/app/v2":      "app",
		"github.com/someone/app/v10":     "app",
		"github.com/someone/app/v1":      "v1",
		"github.com/someone/app/v0":      "v0",
		"github.com/someone/tool/v2x":    "v2x",
		"v2":                             "v2",
		"example.com/a/cmd/b/v3":         "b",
	} {
		if got := ProgramName(pkg); got != want {
			t.Errorf("ProgramName(%q) = %q, want %q", pkg, got, want)
		}
	}
}

func TestIsRepository(t *testing.T) {
	tests := []struct {
		pkg  string
		want bool
	}{
		{"github.com/someone/viewer", true},
		{"github.com/someone/viewer/v2", true},
		{"gitlab.com/someone/viewer", true},
		{"codeberg.org/someone/viewer", true},
		{"github.com/someone/viewer/cmd/viewer", false},
		{"github.com/someone/viewer/tools", false},
		{"github.com/someone", false},
		{"example.com/someone/viewer", false},
		{"golang.org/x/tools", false},
	}
	for _, tt := range tests {
		t.Run(tt.pkg, func(t *testing.T) {
			if got := IsRepository(tt.pkg); got != tt.want {
				t.Errorf("IsRepository(%q) = %v, want %v", tt.pkg, got, tt.want)
			}
		})
	}
}
