package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/gotool/gotooltest"
)

// pipe is the module of the tests of what a program requires (D56).
const pipe = "github.com/someone/pipe"

// pipeManifest is a soft.toml of pipe: gpipe, a desktop application that requires what is given
// (written as in soft.toml, such as `"./cmd/pipe"`), and pipe, which runs in a terminal.
func pipeManifest(requires string) string {
	return "[[app]]\ncmd = \"./cmd/gpipe\"\nname = \"Pipe\"\nid = \"io.github.someone.gpipe\"\nrequires = [" + requires + "]\n\n" +
		"[[app]]\ncmd = \"./cmd/pipe\"\nname = \"Pipe (terminal)\"\nterminal = true\n"
}

// pipeModule adds a version of pipe with gpipe, pipe and a tool that nothing requires.
func (f *fixture) pipeModule(version, manifest string) {
	f.go_.add(pipe, version, []string{"cmd/gpipe", "cmd/pipe", "cmd/tool"}, map[string]string{"go.mod": "module " + pipe, "soft.toml": manifest})
}

// installed installs the arguments, fails the test when that fails, and returns what was done.
func installed(t *testing.T, a *App, opts InstallOptions, args ...string) []InstallResult {
	t.Helper()
	results, err := a.Install(context.Background(), args, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	return results
}

// installs are the arguments the fake Go command was asked to install, in order.
func (g *fakeGo) installs() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	for _, c := range g.calls {
		if arg, ok := strings.CutPrefix(c, "install "); ok {
			out = append(out, strings.TrimPrefix(arg, pipe+"/"))
		}
	}
	return out
}

func TestInstallInstallsWhatAProgramRequires(t *testing.T) {
	f := newFixture(t)
	f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`))
	a := f.open(t, nil)
	ctx := context.Background()
	k := &asked{answer: []int{0}} // only the application: nobody picked pipe
	var ev events

	results, err := a.Install(ctx, []string{pipe}, InstallOptions{Pick: k.pick}, ev.progress)
	if err != nil {
		t.Fatal(err)
	}
	if got := PickWords(k.questions[0].Choices[0]); got != "Pipe (io.github.someone.gpipe) [requires pipe]" {
		t.Errorf("the choice = %q", got)
	}
	if c := k.questions[0].Choices[1]; c.Requires != nil || PickWords(c) != "Pipe (terminal) (pipe)" {
		t.Errorf("the choice of a program that requires nothing = %+v", c)
	}
	noIcon := []string{"the application has no icon"}
	want := []InstallResult{
		{Arg: pipe + "/cmd/pipe@v1.2.0", Name: "pipe", Package: pipe + "/cmd/pipe", After: "v1.2.0", Menu: "Pipe (terminal)", RequiredBy: "gpipe", Warnings: noIcon},
		{Arg: pipe + "/cmd/gpipe@v1.2.0", Name: "gpipe", Package: pipe + "/cmd/gpipe", After: "v1.2.0", Menu: "Pipe", Warnings: noIcon},
	}
	if !reflect.DeepEqual(results, want) {
		t.Errorf("Install() =\n%+v\nwant\n%+v", results, want)
	}
	if got := []string{InstallWords(results[0]), InstallWords(results[1])}; !slices.Equal(got, []string{
		"installed pipe v1.2.0 (menu entry: Pipe (terminal)), which gpipe requires", "installed gpipe v1.2.0 (menu entry: Pipe)"}) {
		t.Errorf("the words = %q", got)
	}
	// The required program is finished before anything of the application is changed.
	gpipe, required := pipe+"/cmd/gpipe@v1.2.0", pipe+"/cmd/pipe@v1.2.0"
	wantStages := []string{pipe + "@v1.2.0 reading", gpipe + " building", gpipe + " reading",
		required + " building", required + " reading", required + " installing", required + " done", gpipe + " installing", gpipe + " done"}
	if got := ev.stages(); !slices.Equal(got, wantStages) {
		t.Errorf("stages =\n%q\nwant\n%q", got, wantStages)
	}
	if got := names(a, t); !slices.Equal(got, []string{"gpipe v1.2.0 latest", "pipe v1.2.0 latest"}) {
		t.Errorf("the list = %q", got)
	}
	for _, name := range []string{"gpipe", "pipe"} {
		if _, err := os.Stat(filepath.Join(f.iso.Dirs.Bin, name)); err != nil {
			t.Errorf("%s is not in the programs folder: %v", name, err)
		}
	}
	if s := staging(t, f.iso.Dirs.Bin); len(s) != 0 {
		t.Errorf("staging folders left: %v", s)
	}
	programs, err := a.Programs(ctx)
	if err != nil || len(programs) != 2 {
		t.Fatalf("Programs() = %v, %v", programs, err)
	}
	if !slices.Equal(programs[0].Requires, []string{pipe + "/cmd/pipe"}) || programs[1].Requires != nil {
		t.Errorf("what the list says they require: %q, %q", programs[0].Requires, programs[1].Requires)
	}
}

func TestInstallRequiredPrograms(t *testing.T) {
	ctx := context.Background()
	t.Run("a package argument, with the query of the program that requires", func(t *testing.T) {
		f := newFixture(t)
		f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`))
		a := f.open(t, nil)
		results := installed(t, a, InstallOptions{}, pipe+"/cmd/gpipe@v1")
		if len(results) != 2 || results[0].Name != "pipe" || results[0].RequiredBy != "gpipe" || results[1].Name != "gpipe" {
			t.Errorf("results = %+v", results)
		}
		if got := names(a, t); !slices.Equal(got, []string{"gpipe v1.2.0 v1", "pipe v1.2.0 v1"}) {
			t.Errorf("the list = %q", got)
		}
	})
	t.Run("one that is installed is left as it is", func(t *testing.T) {
		f := newFixture(t)
		f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`))
		a := f.open(t, nil)
		install(t, a, InstallOptions{}, pipe+"/cmd/pipe@v1.2.0")
		f.pipeModule("v1.3.0", pipeManifest(`"./cmd/pipe"`))
		results := installed(t, a, InstallOptions{}, pipe+"/cmd/gpipe")
		if len(results) != 1 || results[0].Name != "gpipe" || results[0].After != "v1.3.0" {
			t.Errorf("results = %+v", results)
		}
		if got := f.go_.installs(); !slices.Equal(got, []string{"cmd/pipe@v1.2.0", "cmd/gpipe@latest"}) {
			t.Errorf("go install ran for %q", got)
		}
		if got := names(a, t); !slices.Equal(got, []string{"gpipe v1.3.0 latest", "pipe v1.2.0 v1.2.0"}) {
			t.Errorf("the list = %q", got)
		}
	})
	t.Run("one that is picked too is installed once", func(t *testing.T) {
		f := newFixture(t)
		f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`))
		a := f.open(t, nil)
		k := &asked{answer: []int{0, 1}}
		results, err := a.Install(ctx, []string{pipe}, InstallOptions{Pick: k.pick}, nil)
		if err != nil || len(results) != 2 {
			t.Fatalf("Install() = %+v, %v", results, err)
		}
		if got := f.go_.installs(); !slices.Equal(got, []string{"cmd/gpipe@v1.2.0", "cmd/pipe@v1.2.0"}) {
			t.Errorf("go install ran for %q", got)
		}
	})
	t.Run("a pattern builds them together", func(t *testing.T) {
		f := newFixture(t)
		f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`))
		a := f.open(t, nil)
		results := installed(t, a, InstallOptions{}, pipe+"/...")
		if len(results) != 3 || slices.ContainsFunc(results, func(r InstallResult) bool { return r.RequiredBy != "" }) {
			t.Errorf("results = %+v", results)
		}
		if got := f.go_.installs(); !slices.Equal(got, []string{"...@latest"}) {
			t.Errorf("go install ran for %q", got)
		}
	})
	t.Run("a required program requires another", func(t *testing.T) {
		f := newFixture(t)
		f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`)+"requires = [\"./cmd/tool\"]\n")
		a := f.open(t, nil)
		results := installed(t, a, InstallOptions{}, pipe+"/cmd/gpipe")
		var got []string
		for _, r := range results {
			got = append(got, r.Name+" for "+r.RequiredBy)
		}
		if !slices.Equal(got, []string{"tool for pipe", "pipe for gpipe", "gpipe for "}) {
			t.Errorf("results = %q", got)
		}
	})
	t.Run("two programs that require each other", func(t *testing.T) {
		f := newFixture(t)
		f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`)+"requires = [\"./cmd/gpipe\"]\n")
		a := f.open(t, nil)
		results := installed(t, a, InstallOptions{}, pipe+"/cmd/pipe")
		if len(results) != 2 || results[0].Name != "gpipe" || results[0].RequiredBy != "pipe" || results[1].Name != "pipe" {
			t.Errorf("results = %+v", results)
		}
		if got := f.go_.installs(); !slices.Equal(got, []string{"cmd/pipe@latest", "cmd/gpipe@v1.2.0"}) {
			t.Errorf("go install ran for %q", got)
		}
	})
	t.Run("without menu entries", func(t *testing.T) {
		f := newFixture(t)
		f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`))
		a := f.open(t, nil)
		results := installed(t, a, InstallOptions{NoDesktop: true}, pipe+"/cmd/gpipe")
		if len(results) != 2 || results[0].Menu != "" || results[1].Menu != "" || results[0].RequiredBy != "gpipe" {
			t.Errorf("results = %+v", results)
		}
		programs, err := a.Programs(ctx)
		if err != nil || len(programs) != 2 || !programs[0].NoDesktop || !programs[1].NoDesktop || len(f.desk.Entries) != 0 {
			t.Errorf("Programs() = %+v, %v; entries %v", programs, err, f.desk.Entries)
		}
	})
	t.Run("a module without a manifest requires nothing", func(t *testing.T) {
		f := newFixture(t)
		f.go_.add(pipe, "v1.2.0", []string{"cmd/gpipe", "cmd/pipe"}, map[string]string{"go.mod": "module " + pipe})
		a := f.open(t, nil)
		if results := installed(t, a, InstallOptions{}, pipe+"/cmd/gpipe"); len(results) != 1 {
			t.Errorf("results = %+v", results)
		}
	})
}

func TestInstallRequiredProgramsRefuses(t *testing.T) {
	ctx := context.Background()
	// nothing checks that an install that failed left the list and the programs folder empty.
	nothing := func(t *testing.T, f *fixture, a *App) {
		t.Helper()
		if got := names(a, t); len(got) != 0 {
			t.Errorf("the list = %q", got)
		}
		entries, err := os.ReadDir(f.iso.Dirs.Bin)
		if err != nil || len(entries) != 0 || len(f.desk.Entries) != 0 {
			t.Errorf("the programs folder: %v, %v; menu entries: %v", entries, err, f.desk.Entries)
		}
	}
	t.Run("a required package that is no program of the module", func(t *testing.T) {
		f := newFixture(t)
		f.pipeModule("v1.2.0", pipeManifest(`"./cmd/nothing"`))
		a := f.open(t, nil)
		results, err := a.Install(ctx, []string{pipe + "/cmd/gpipe"}, InstallOptions{}, nil)
		meta := errtest.Route(t, err, "App.Install->App.installOne->App.installSteps->App.installRequired->App.installOne->App.installSteps->App.readBuilt.InstallNothingBuilt")
		if meta["arg"] != pipe+"/cmd/nothing@v1.2.0" || len(results) != 0 {
			t.Errorf("metadata %v, results %+v", meta, results)
		}
		nothing(t, f, a)
	})
	t.Run("the name of a required program is taken by another package", func(t *testing.T) {
		f := newFixture(t)
		f.go_.add("example.com/other", "v1.0.0", []string{"cmd/pipe"}, map[string]string{"go.mod": "module example.com/other"})
		f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`))
		a := f.open(t, nil)
		install(t, a, InstallOptions{}, "example.com/other/cmd/pipe")
		_, err := a.Install(ctx, []string{pipe + "/cmd/gpipe"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.installSteps->App.installRequired->App.installOne->App.installSteps->App.readBuilt.ProgramNameTaken")
		if got := names(a, t); !slices.Equal(got, []string{"pipe v1.0.0 latest"}) {
			t.Errorf("the list = %q", got)
		}
		if _, err := os.Stat(filepath.Join(f.iso.Dirs.Bin, "gpipe")); !os.IsNotExist(err) {
			t.Errorf("gpipe was installed without what it requires: %v", err)
		}
	})
	t.Run("the second required program fails after the first was installed", func(t *testing.T) {
		f := newFixture(t)
		f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe", "./cmd/nothing"`))
		a := f.open(t, nil)
		results, err := a.Install(ctx, []string{pipe + "/cmd/gpipe"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.installRequired->App.installOne->App.installSteps->App.readBuilt.InstallNothingBuilt")
		// The first is a whole program of its own and stays; the application is not installed.
		if len(results) != 1 || results[0].Name != "pipe" || !slices.Equal(names(a, t), []string{"pipe v1.2.0 latest"}) {
			t.Errorf("results %+v, the list %q", results, names(a, t))
		}
	})
	t.Run("more programs that require one another than an install follows", func(t *testing.T) {
		f := newFixture(t)
		var packages []string
		var manifest strings.Builder
		for i := 0; i <= maxRequired; i++ {
			packages = append(packages, fmt.Sprintf("cmd/p%d", i))
			fmt.Fprintf(&manifest, "[[app]]\ncmd = \"./cmd/p%d\"\nname = \"P%d\"\nrequires = [\"./cmd/p%d\"]\n\n", i, i, i+1)
		}
		f.go_.add(pipe, "v1.2.0", packages, map[string]string{"go.mod": "module " + pipe, "soft.toml": manifest.String()})
		a := f.open(t, nil)
		_, err := a.Install(ctx, []string{pipe + "/cmd/p0"}, InstallOptions{}, nil)
		meta := errtest.Route(t, err, "App.installRequired->App.installOne->App.installSteps->App.installRequired.InstallRequiresTooDeep")
		if meta["program"] != fmt.Sprintf("p%d", maxRequired-1) || meta["requires"] != fmt.Sprintf("%s/cmd/p%d", pipe, maxRequired) {
			t.Errorf("metadata = %v", meta)
		}
		if got := len(f.go_.installs()); got != maxRequired {
			t.Errorf("go install ran %d times, want %d", got, maxRequired)
		}
		nothing(t, f, a)
		if s := staging(t, f.iso.Dirs.Bin); len(s) != 0 {
			t.Errorf("staging folders left: %v", s)
		}
	})
	t.Run("a manifest that cannot be read", func(t *testing.T) {
		f := newFixture(t)
		f.pipeModule("v1.2.0", pipeManifest(`"../other"`))
		a := f.open(t, nil)
		_, err := a.Install(ctx, []string{pipe + "/cmd/gpipe"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.installSteps->App.readModule->App.planMenus->For->Read->parse->readApp->readRequires.ManifestRequiresInvalid")
		nothing(t, f, a)
	})
}

func TestInstallWithoutDesktopWhenTheModuleCannotBeRead(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name   string
		break_ func(f *fixture)
	}{
		{"a manifest that cannot be read", func(f *fixture) { f.pipeModule("v1.3.0", pipeManifest(`"../other"`)) }},
		{"a module that cannot be downloaded", func(f *fixture) {
			f.pipeModule("v1.3.0", pipeManifest(`"./cmd/pipe"`))
			f.go_.failDownload[pipe] = true
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`))
			a := f.open(t, nil)
			install(t, a, InstallOptions{NoDesktop: true}, pipe+"/cmd/gpipe")
			tt.break_(f)
			// --no-desktop installs the program whatever its module says, as go install does.
			results, err := a.Install(ctx, []string{pipe + "/cmd/gpipe"}, InstallOptions{NoDesktop: true}, nil)
			if err != nil || len(results) != 1 || results[0].After != "v1.3.0" || !slices.Equal(results[0].Warnings, []string{requiresUnknown}) {
				t.Fatalf("Install() = %+v, %v", results, err)
			}
			// What it required before is kept: nobody said that it changed.
			p, ok, err := a.store.Get(ctx, "gpipe")
			if err != nil || !ok || !slices.Equal(p.Requires, []string{pipe + "/cmd/pipe"}) {
				t.Errorf("gpipe = %+v, %v, %v", p, ok, err)
			}
		})
	}
}

func TestUpdateInstallsWhatTheNewVersionRequires(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.pipeModule("v1.2.0", pipeManifest(""))
	a := f.open(t, nil)
	install(t, a, InstallOptions{}, pipe+"/cmd/gpipe")
	if p, _, _ := a.store.Get(ctx, "gpipe"); p.Requires != nil {
		t.Fatalf("gpipe requires %q", p.Requires)
	}
	f.pipeModule("v1.3.0", pipeManifest(`"./cmd/pipe"`))
	f.advance(time.Hour)

	results, err := a.Update(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range results {
		got = append(got, UpdateWords(r))
	}
	want := []string{"installed pipe v1.3.0 (menu entry: Pipe (terminal)), which gpipe requires", "updated gpipe v1.2.0 -> v1.3.0 (menu entry: Pipe)"}
	if !slices.Equal(got, want) {
		t.Errorf("the words = %q, want %q", got, want)
	}
	if r := results[0]; r.Name != "pipe" || !r.Updated || r.RequiredBy != "gpipe" || r.Err != nil {
		t.Errorf("the required program = %+v", r)
	}
	if got := names(a, t); !slices.Equal(got, []string{"gpipe v1.3.0 latest", "pipe v1.3.0 latest"}) {
		t.Errorf("the list = %q", got)
	}
	if p, _, _ := a.store.Get(ctx, "gpipe"); !slices.Equal(p.Requires, []string{pipe + "/cmd/pipe"}) {
		t.Errorf("gpipe requires %q", p.Requires)
	}

	t.Run("a version that requires it no longer forgets it", func(t *testing.T) {
		f.pipeModule("v1.4.0", pipeManifest(""))
		if _, err := a.Update(ctx, []string{"gpipe"}, nil); err != nil {
			t.Fatal(err)
		}
		if p, _, _ := a.store.Get(ctx, "gpipe"); p.Version != "v1.4.0" || p.Requires != nil {
			t.Errorf("gpipe = %+v", p)
		}
		if removed, err := a.Remove(ctx, []string{"pipe"}, nil); err != nil || !slices.Equal(removed, []string{"pipe"}) {
			t.Errorf("Remove() = %q, %v", removed, err)
		}
	})
}

func TestRemoveRefusesAProgramThatAnotherRequires(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.pipeModule("v1.2.0", pipeManifest(`"./cmd/pipe"`))
	a := f.open(t, nil)
	install(t, a, InstallOptions{}, pipe+"/cmd/gpipe", pipe+"/cmd/tool")

	removed, err := a.Remove(ctx, []string{"tool", "pipe"}, nil)
	meta := errtest.Route(t, err, "App.Remove->App.checkNotRequired.RemoveProgramRequired")
	if meta["program"] != "pipe" || meta["requiredBy"] != "gpipe" || removed != nil {
		t.Errorf("metadata %v, removed %q", meta, removed)
	}
	if got := Message(err); got != "gpipe requires pipe, so pipe was not removed. Remove gpipe too, or first." {
		t.Errorf("the sentence = %q", got)
	}
	// Nothing was removed, the program before it in the arguments neither.
	if got := names(a, t); len(got) != 3 || len(f.desk.Entries) != 2 {
		t.Errorf("the list = %q, menu entries %v", got, f.desk.Entries)
	}
	for _, name := range []string{"gpipe", "pipe", "tool"} {
		if _, err := os.Stat(filepath.Join(f.iso.Dirs.Bin, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	t.Run("with the program that requires it", func(t *testing.T) {
		removed, err := a.Remove(ctx, []string{"pipe", "gpipe"}, nil)
		if err != nil || !slices.Equal(removed, []string{"pipe", "gpipe"}) {
			t.Errorf("Remove() = %q, %v", removed, err)
		}
	})
	t.Run("after the program that requires it", func(t *testing.T) {
		install(t, a, InstallOptions{}, pipe+"/cmd/gpipe")
		if _, err := a.Remove(ctx, []string{"gpipe"}, nil); err != nil {
			t.Fatal(err)
		}
		if removed, err := a.Remove(ctx, []string{"pipe"}, nil); err != nil || !slices.Equal(removed, []string{"pipe"}) {
			t.Errorf("Remove() = %q, %v", removed, err)
		}
		if got := names(a, t); !slices.Equal(got, []string{"tool v1.2.0 latest"}) {
			t.Errorf("the list = %q", got)
		}
	})
}

func TestRequiresWords(t *testing.T) {
	tests := []struct {
		names []string
		want  string
	}{
		{nil, ""},
		{[]string{"tube"}, "requires tube"},
		{[]string{"tube", "helper"}, "requires tube and helper"},
		{[]string{"a", "b", "c"}, "requires a, b and c"},
		{[]string{"a\x1b[2Jb"}, "requires a�[2Jb"},
	}
	for _, tt := range tests {
		if got := RequiresWords(tt.names); got != tt.want {
			t.Errorf("RequiresWords(%q) = %q, want %q", tt.names, got, tt.want)
		}
	}
	if got := InstallWords(InstallResult{Name: "tube", Before: "v1.0.0", After: "v1.0.0", RequiredBy: "gtube"}); got != "tube v1.0.0 is already installed, which gtube requires" {
		t.Errorf("InstallWords() = %q", got)
	}
}

func TestScenarioRequiredProgramWithTheRealGoCommand(t *testing.T) {
	a, proxy, iso := realApp(t)
	ctx := context.Background()
	proxy.Add(t, "example.com/duo", "v1.0.0", gotooltest.MainModule("example.com/duo", "gduo", "the window", map[string]string{
		"cmd/duo/main.go":    "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"the command line\") }\n",
		"soft.toml":          "[[app]]\ncmd = \"./cmd/gduo\"\nname = \"Duo\"\ncategories = [\"Graphics\"]\nid = \"com.example.gduo\"\nicon = \"packaging/gduo.svg\"\nrequires = [\"./cmd/duo\"]\n",
		"packaging/gduo.svg": "<svg xmlns=\"http://www.w3.org/2000/svg\"/>",
	}))
	pick := func(_ context.Context, q PickQuestion) ([]string, error) {
		return []string{q.Choices[0].Package}, nil // the application only
	}
	results, err := a.Install(ctx, []string{"example.com/duo"}, InstallOptions{Pick: pick}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Name != "duo" || results[0].RequiredBy != "gduo" || results[0].Menu != "" ||
		results[1].Name != "gduo" || results[1].Menu != "Duo" {
		t.Fatalf("results = %+v", results)
	}
	for name, says := range map[string]string{"gduo": "the window", "duo": "the command line"} {
		out, err := exec.Command(filepath.Join(iso.Dirs.Bin, name)).Output()
		if err != nil || strings.TrimSpace(string(out)) != says {
			t.Errorf("%s says %q, %v", name, out, err)
		}
	}
	checkMenuEntry(t, iso.Dirs, "com.example.gduo", "Duo", filepath.Join(iso.Dirs.Bin, "gduo"))

	// The program that the application requires stays while the application does.
	_, err = a.Remove(ctx, []string{"duo"}, nil)
	errtest.Route(t, err, "App.Remove->App.checkNotRequired.RemoveProgramRequired")
	if _, err := os.Stat(filepath.Join(iso.Dirs.Bin, "duo")); err != nil {
		t.Errorf("the required program after a refused removal: %v", err)
	}
	if removed, err := a.Remove(ctx, []string{"gduo", "duo"}, nil); err != nil || len(removed) != 2 {
		t.Errorf("Remove() = %q, %v", removed, err)
	}
}
