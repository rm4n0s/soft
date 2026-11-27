//go:build soft_display

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/storage/storagetest"
)

// The display tests run in a headless compositor (scripts/headless-wayland.sh), never on the
// user's desktop:
//
//	scripts/headless-wayland.sh -- go test -tags 'soft_display debug_mode' ./cmd/gsoft -run Display

// started starts a command in its own process group and stops it at the end of the test.
func started(t *testing.T, ctx context.Context, env []string, name string, args ...string) (*exec.Cmd, *bufio.Scanner) {
	t.Helper()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
	})
	return cmd, bufio.NewScanner(out)
}

// waitLine reads lines until one starts with prefix.
func waitLine(t *testing.T, lines *bufio.Scanner, prefix string) string {
	t.Helper()
	found := make(chan string, 1)
	go func() {
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), prefix) {
				found <- lines.Text()
				return
			}
		}
		close(found)
	}()
	select {
	case line, ok := <-found:
		if !ok {
			t.Fatalf("the output ended before a line %q", prefix)
		}
		return line
	case <-time.After(30 * time.Second):
		t.Fatalf("no line %q within 30 s", prefix)
	}
	return ""
}

// gsoftWindow says whether sway shows a window of gsoft.
func gsoftWindow(t *testing.T) bool {
	t.Helper()
	out, err := exec.Command("swaymsg", "-t", "get_tree", "-r").Output()
	if err != nil {
		t.Fatalf("swaymsg: %v", err)
	}
	var tree any
	if err := json.Unmarshal(out, &tree); err != nil {
		t.Fatal(err)
	}
	var walk func(n any) bool
	walk = func(n any) bool {
		node, ok := n.(map[string]any)
		if !ok {
			return false
		}
		if node["app_id"] == "gsoft" && node["visible"] == true {
			return true
		}
		for _, key := range []string{"nodes", "floating_nodes"} {
			children, _ := node[key].([]any)
			for _, c := range children {
				if walk(c) {
					return true
				}
			}
		}
		return false
	}
	return walk(tree)
}

// waitWindow waits until sway shows gsoft's window, or no longer shows it.
func waitWindow(t *testing.T, shown bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for gsoftWindow(t) != shown {
		if time.Now().After(deadline) {
			t.Fatalf("gsoft's window shown: %v, want %v", !shown, shown)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestDisplayTheWindowHidesInTheTrayAndASecondGsoftShowsIt(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("SWAYSOCK") == "" {
		t.Skip("run in scripts/headless-wayland.sh with sway")
	}
	for _, tool := range []string{"dbus-daemon", "python3", "swaymsg", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// gsoft, built cgo-free as it ships.
	bin := filepath.Join(t.TempDir(), "gsoft")
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	// A private session bus with a tray watcher: nothing reaches the user's session. Its
	// configuration has no service folders, so it starts no service of the system.
	busDir := t.TempDir()
	config := filepath.Join(busDir, "bus.conf")
	if err := os.WriteFile(config, []byte(`<busconfig><type>session</type><listen>unix:dir=`+busDir+`</listen>`+
		`<auth>EXTERNAL</auth><policy context="default"><allow send_destination="*" eavesdrop="true"/><allow eavesdrop="true"/>`+
		`<allow own="*"/></policy></busconfig>`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, busOut := started(t, ctx, []string{"PATH=" + os.Getenv("PATH")}, "dbus-daemon", "--config-file="+config, "--nofork", "--print-address=1")
	if !busOut.Scan() {
		t.Fatal("dbus-daemon printed no address")
	}
	bus := "DBUS_SESSION_BUS_ADDRESS=" + strings.TrimSpace(busOut.Text())
	_, watcher := started(t, ctx, []string{"PATH=" + os.Getenv("PATH"), bus}, "python3", filepath.Join("testdata", "sni-watcher.py"))
	waitLine(t, watcher, "ready")

	// Soft's folders, with the tray on.
	iso := storagetest.Isolate(t)
	a, err := app.Open(ctx, app.Options{Program: program, Env: iso.Env})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Set(ctx, settings.TrayEnabled, true); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	env := storage.Env(iso.Env).With(storage.Env{
		"PATH": os.Getenv("PATH"), "WAYLAND_DISPLAY": os.Getenv("WAYLAND_DISPLAY"),
		"XDG_RUNTIME_DIR": os.Getenv("XDG_RUNTIME_DIR"), "DBUS_SESSION_BUS_ADDRESS": strings.TrimPrefix(bus, "DBUS_SESSION_BUS_ADDRESS="),
		"GLUTTER_BACKEND": "wayland",
	}).List()

	first, _ := started(t, ctx, env, bin)
	waitWindow(t, true)
	waitLine(t, watcher, "registered ")

	// The close button hides the window in the tray; gsoft goes on.
	if out, err := exec.Command("swaymsg", `[app_id="gsoft"]`, "kill").CombinedOutput(); err != nil {
		t.Fatalf("swaymsg kill: %v\n%s", err, out)
	}
	waitWindow(t, false)
	if err := first.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("gsoft ended when its window was closed: %v", err)
	}

	// A second gsoft shows the first one's window and ends.
	second := exec.CommandContext(ctx, bin)
	second.Env = env
	if out, err := second.CombinedOutput(); err != nil {
		t.Fatalf("the second gsoft: %v\n%s", err, out)
	}
	waitWindow(t, true)
	if out := os.Getenv("SOFT_PROOF_OUT"); out != "" {
		time.Sleep(time.Second)
		if b, err := exec.Command("grim", out).CombinedOutput(); err != nil {
			t.Errorf("grim: %v\n%s", err, b)
		}
	}
}
