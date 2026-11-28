package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// networkImports are packages that reach the network, or speak a protocol over it.
var networkImports = []string{"net/http", "net/rpc", "net/smtp", "net/mail", "net/textproto", "crypto/tls"}

// httpPackage is the one package of Soft that may speak HTTP: GitHub's search and raw files
// (docs/SPEC.md §22.3). The Claude API is reached through its SDK, a dependency.
const httpPackage = "internal/core/github/"

// socketPackage is the one package of Soft that may import net: it talks to another gsoft over
// a Unix socket (docs/SPEC.md §16.3).
const socketPackage = "internal/core/instance/"

// startCalls are the functions, by package, that start a program without os/exec.
var startCalls = map[string][]string{
	"os":                    {"StartProcess"},
	"syscall":               {"Exec", "ForkExec", "StartProcess"},
	"golang.org/x/sys/unix": {"Exec"},
}

// TestNoNetworkOfItsOwn checks that Soft adds no network access of its own (docs/SPEC.md §17)
// but GitHub's: no source file outside the tests imports a package that reaches the network but
// net/http in the GitHub package, only the instance package imports net, and every network it
// names there is "unix". Modules download through the Go command.
func TestNoNetworkOfItsOwn(t *testing.T) {
	files, err := loadSources(moduleRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.test {
			continue
		}
		for _, problem := range networkProblems(f) {
			t.Error(problem)
		}
	}
}

// networkProblems says how a source file breaks the rule of TestNoNetworkOfItsOwn.
func networkProblems(f *sourceFile) []string {
	var problems []string
	for _, path := range networkImports {
		if f.importName(path) != "" && (path != "net/http" || !strings.HasPrefix(f.rel, httpPackage)) {
			problems = append(problems, f.rel+" imports "+path+": Soft reaches the network only through the Go command and "+httpPackage)
		}
	}
	if f.importName("net") == "" {
		return problems
	}
	if !strings.HasPrefix(f.rel, socketPackage) {
		return append(problems, f.rel+" imports net: only "+socketPackage+" talks over a socket")
	}
	for _, network := range networksNamed(f) {
		if network != "unix" {
			problems = append(problems, f.rel+" names the network "+strconv.Quote(network)+": only Unix sockets")
		}
	}
	return problems
}

// networksNamed returns the networks that the file passes to a call named Listen... or Dial...
// (of net, of a Dialer or of a ListenConfig): the first argument, or the second of a ...Context
// method, whose first is the context. A network that is not a string literal is "?", so that a
// network given in a variable is not missed.
func networksNamed(f *sourceFile) []string {
	var networks []string
	ast.Inspect(f.ast, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || (!strings.HasPrefix(sel.Sel.Name, "Listen") && !strings.HasPrefix(sel.Sel.Name, "Dial")) {
			return true
		}
		at := 0
		if strings.HasSuffix(sel.Sel.Name, "Context") {
			at = 1
		}
		network := "?"
		if at < len(call.Args) {
			if lit, ok := call.Args[at].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil {
					network = s
				}
			}
		}
		networks = append(networks, network)
		return true
	})
	return networks
}

// TestNothingElseIsStarted checks that Soft starts no program but the Go command (docs/SPEC.md
// §17, CLAUDE.md "Hostile input"): only internal/core/gotool imports os/exec (rule 6 of
// CheckBoundaries), and no source file outside the tests starts a program another way.
func TestNothingElseIsStarted(t *testing.T) {
	files, err := loadSources(moduleRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.test {
			continue
		}
		for _, call := range startsPrograms(f) {
			t.Errorf("%s calls %s: Soft starts no program but the Go command", f.rel, call)
		}
	}
}

// startsPrograms returns the calls of the file that start a program without os/exec, as
// "<line>: <package>.<function>".
func startsPrograms(f *sourceFile) []string {
	var calls []string
	for path, funcs := range startCalls {
		name := f.importName(path)
		if name == "" {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == name && slices.Contains(funcs, sel.Sel.Name) {
				calls = append(calls, strconv.Itoa(f.line(sel.Pos()))+": "+path+"."+sel.Sel.Name)
			}
			return true
		})
	}
	slices.Sort(calls)
	return calls
}

// parseSource parses a Go source of a test as a file at rel.
func parseSource(t *testing.T, rel, src string) *sourceFile {
	t.Helper()
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, rel, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return &sourceFile{rel: rel, data: []byte(src), fset: fset, ast: parsed}
}

// TestTheCheckersFindWhatTheyRefuse runs the checks of this file over sources that break them.
func TestTheCheckersFindWhatTheyRefuse(t *testing.T) {
	t.Run("networks", func(t *testing.T) {
		f := parseSource(t, socketPackage+"x.go", `package instance
import "net"
func f(network string) {
	net.Listen("unix", "/run/x")
	net.Dial("tcp", "example.com:80")
	d := net.Dialer{}
	d.DialContext(nil, "udp", "example.com:53")
	net.Listen(network, ":0")
}`)
		if got, want := networksNamed(f), []string{"unix", "tcp", "udp", "?"}; !slices.Equal(got, want) {
			t.Errorf("networksNamed = %q, want %q", got, want)
		}
	})
	t.Run("network imports", func(t *testing.T) {
		tests := []struct {
			rel, imp string
			problems int
		}{
			{httpPackage + "x.go", "net/http", 0},
			{"internal/app/x.go", "net/http", 1},
			{httpPackage + "x.go", "crypto/tls", 1},
			{"internal/core/x/x.go", "net", 1},
		}
		for _, tt := range tests {
			f := parseSource(t, tt.rel, "package x\nimport _ \""+tt.imp+"\"\n")
			if got := networkProblems(f); len(got) != tt.problems {
				t.Errorf("%s importing %s: %q", tt.rel, tt.imp, got)
			}
		}
	})
	t.Run("programs started", func(t *testing.T) {
		f := parseSource(t, "internal/core/x/x.go", `package x
import (
	"os"
	sys "syscall"
	"golang.org/x/sys/unix"
)
func f() {
	os.StartProcess("/bin/sh", nil, nil)
	sys.Exec("/bin/sh", nil, nil)
	unix.Exec("/bin/sh", nil, nil)
	os.Exit(0)
}`)
		want := []string{"10: golang.org/x/sys/unix.Exec", "8: os.StartProcess", "9: syscall.Exec"}
		if got := startsPrograms(f); !slices.Equal(got, want) {
			t.Errorf("startsPrograms = %q, want %q", got, want)
		}
	})
}
