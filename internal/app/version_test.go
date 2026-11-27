package app

import "testing"

func TestVersionFrom(t *testing.T) {
	tests := []struct {
		name          string
		moduleVersion string
		want          string
	}{
		{"a release tag", "v1.4.2", "1.4.2"},
		{"the first release", "v0.1.0", "0.1.0"},
		{"a development build", "(devel)", devVersion},
		{"no version", "", devVersion},
		{"a pseudo-version", "v0.1.1-0.20261127101500-abcdef123456", devVersion},
		{"a tag with changes", "v0.1.0+dirty", devVersion},
		{"a pre-release", "v0.2.0-rc.1", devVersion},
		{"a tag without v", "0.1.0", devVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := versionFrom(tt.moduleVersion); got != tt.want {
				t.Errorf("versionFrom(%q) = %q, want %q", tt.moduleVersion, got, tt.want)
			}
		})
	}
}

func TestVersionOfATestBuild(t *testing.T) {
	// A test binary is never built from a release tag.
	if got := Version(); got != devVersion {
		t.Errorf("Version() = %q, want %q", got, devVersion)
	}
}
