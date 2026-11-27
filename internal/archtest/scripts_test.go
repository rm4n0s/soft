package archtest

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runScript runs a script of the scripts folder with the test's environment plus extra
// variables, and returns its standard output, its standard error and its exit status.
func runScript(t *testing.T, extraEnv []string, script string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(moduleRoot(t), "scripts", script), args...)
	cmd.Env = append(os.Environ(), extraEnv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	status := 0
	if err != nil {
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("%s: %v", script, err)
		}
		status = exitErr.ExitCode()
	}
	return stdout.String(), stderr.String(), status
}

// envOf parses the output of env into a map.
func envOf(output string) map[string]string {
	vars := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		if name, value, ok := strings.Cut(line, "="); ok {
			vars[name] = value
		}
	}
	return vars
}

func TestIsolatedScript(t *testing.T) {
	dirty := []string{
		"HOME=/home/someone", "XDG_CONFIG_HOME=/home/someone/.config", "XDG_DATA_HOME=/home/someone/.local/share",
		"XDG_RUNTIME_DIR=/run/user/4242", "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/4242/bus",
		"SOFT_STATE_DIR=/home/someone/.local/state/soft", "SOFT_DATA_DIR=/home/someone/.local/share",
		"SOFT_BIN_DIR=/home/someone/go/bin", "GOBIN=/home/someone/go/bin",
	}
	t.Run("the folders are under a temporary folder that is removed", func(t *testing.T) {
		out, stderr, status := runScript(t, dirty, "isolated.sh", "--", "env")
		if status != 0 {
			t.Fatalf("status %d: %s", status, stderr)
		}
		vars := envOf(out)
		root := vars["SOFT_ISOLATED_ROOT"]
		if root == "" {
			t.Fatal("SOFT_ISOLATED_ROOT is not set")
		}
		for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME",
			"XDG_RUNTIME_DIR", "TMPDIR", "SOFT_STATE_DIR", "SOFT_DATA_DIR", "SOFT_BIN_DIR"} {
			if !strings.HasPrefix(vars[name], root+"/") {
				t.Errorf("%s = %q is not under %s", name, vars[name], root)
			}
		}
		for _, name := range []string{"DBUS_SESSION_BUS_ADDRESS", "GOBIN"} {
			if value, ok := vars[name]; ok {
				t.Errorf("%s is still set: %q", name, value)
			}
		}
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Errorf("the temporary folder %s was not removed", root)
		}
	})
	t.Run("--keep keeps the folder", func(t *testing.T) {
		out, stderr, status := runScript(t, nil, "isolated.sh", "--keep", "--", "env")
		if status != 0 {
			t.Fatalf("status %d: %s", status, stderr)
		}
		root := envOf(out)["SOFT_ISOLATED_ROOT"]
		if !strings.Contains(stderr, "kept "+root) {
			t.Errorf("standard error = %q", stderr)
		}
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("the command's exit status", func(t *testing.T) {
		if _, _, status := runScript(t, nil, "isolated.sh", "--", "sh", "-c", "exit 7"); status != 7 {
			t.Errorf("status = %d, want 7", status)
		}
	})
	t.Run("a usage mistake", func(t *testing.T) {
		for _, args := range [][]string{nil, {"--"}, {"--what", "--", "true"}} {
			if _, _, status := runScript(t, nil, "isolated.sh", args...); status != 64 {
				t.Errorf("%q: status = %d, want 64", args, status)
			}
		}
	})
}

func TestIsolatedScriptWithAProxy(t *testing.T) {
	if testing.Short() {
		t.Skip("builds mkproxy")
	}
	fixture := filepath.Join(moduleRoot(t), "cmd", "soft", "testdata", "proxy", "v1")
	out, stderr, status := runScript(t, nil, "isolated.sh", "--proxy", fixture, "--",
		"sh", "-c", `env; echo "LIST=$(cat "$SOFT_PROXY_DIR/example.com/viewer/@v/list")"; command -v mkproxy`)
	if status != 0 {
		t.Fatalf("status %d: %s", status, stderr)
	}
	vars := envOf(out)
	root := vars["SOFT_ISOLATED_ROOT"]
	if vars["GOPROXY"] != "file://"+root+"/proxy" || vars["GOSUMDB"] != "off" || vars["GOTOOLCHAIN"] != "local" ||
		!strings.HasPrefix(vars["GOMODCACHE"], root+"/") || !strings.HasPrefix(vars["GOPATH"], root+"/") {
		t.Errorf("the Go setup is not the run's own: %v", vars)
	}
	if vars["LIST"] != "v1.0.0" {
		t.Errorf("the proxy lists %q", vars["LIST"])
	}
	if !strings.Contains(out, root+"/tools/mkproxy") {
		t.Errorf("mkproxy is not in PATH:\n%s", out)
	}
	if !strings.HasPrefix(vars["PATH"], root+"/bin:"+root+"/tools:") {
		t.Errorf("PATH = %s", vars["PATH"])
	}
	if _, _, status := runScript(t, nil, "isolated.sh", "--proxy", filepath.Join(fixture, "missing"), "--", "true"); status != 64 {
		t.Errorf("a fixture that does not exist: status %d", status)
	}
}
