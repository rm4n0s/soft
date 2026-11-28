package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
)

// notesModule is a module of an application and two command-line programs, at v1.3.0.
func (f *fixture) notesModule(t *testing.T) {
	t.Helper()
	f.go_.add("github.com/someone/notes", "v1.3.0", []string{"tools/gen", "cmd/notes", "cmd/notes-sync"}, map[string]string{
		"go.mod":    "module github.com/someone/notes",
		"soft.toml": "[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\ncomment = \"Writes notes\"\nid = \"io.github.someone.notes\"\n",
	})
	f.go_.libraries = []string{"internal/store"}
}

// asked records the questions of a Pick and answers with the packages of the choices at the
// indexes it was given.
type asked struct {
	questions []PickQuestion
	answer    []int
	err       error
}

func (k *asked) pick(_ context.Context, q PickQuestion) ([]string, error) {
	k.questions = append(k.questions, q)
	var out []string
	for _, i := range k.answer {
		out = append(out, q.Choices[i].Package)
	}
	return out, k.err
}

// names are the programs of a list, in order.
func names(a *App, t *testing.T) []string {
	t.Helper()
	programs, err := a.Programs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range programs {
		out = append(out, p.Name+" "+p.Version+" "+p.Query)
	}
	return out
}

func TestPickingFromAModule(t *testing.T) {
	f := newFixture(t)
	f.notesModule(t)
	a := f.open(t, nil)
	k := &asked{answer: []int{0, 2}}
	results, err := a.Install(context.Background(), []string{"github.com/someone/notes"}, InstallOptions{Pick: k.pick}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(k.questions) != 1 {
		t.Fatalf("%d questions", len(k.questions))
	}
	q := k.questions[0]
	var choices []string
	for _, c := range q.Choices {
		choices = append(choices, PickWords(c))
	}
	want := []string{"Notes (io.github.someone.notes): Writes notes", "notes-sync: a command-line program", "gen: a command-line program"}
	if q.Module != "github.com/someone/notes" || q.Version != "v1.3.0" || !slices.Equal(choices, want) {
		t.Errorf("question %s %s %q", q.Module, q.Version, choices)
	}
	if PickHeader(q) != "github.com/someone/notes v1.3.0 has 3 programs:" || !q.Choices[1].Terminal || q.Choices[0].Terminal {
		t.Errorf("header %q, terminals %v %v", PickHeader(q), q.Choices[0].Terminal, q.Choices[1].Terminal)
	}
	if len(results) != 2 || results[0].Menu != "Notes" || results[1].Name != "gen" {
		t.Errorf("results %+v", results)
	}
	if got := names(a, t); !slices.Equal(got, []string{"gen v1.3.0 latest", "notes v1.3.0 latest"}) {
		t.Errorf("installed %q", got)
	}
}

func TestTheChoicesIcons(t *testing.T) {
	f := newFixture(t)
	f.go_.add("example.com/suite", "v1.0.0", []string{"cmd/draw", "cmd/paint", "cmd/broken", "cmd/plain"}, map[string]string{
		"go.mod": "module example.com/suite",
		"soft.toml": "[[app]]\ncmd = \"./cmd/draw\"\nname = \"Draw\"\nid = \"io.example.Draw\"\nicons = [\"p/draw-*.png\", \"p/draw.svg\"]\n" +
			"[[app]]\ncmd = \"./cmd/paint\"\nname = \"Paint\"\nid = \"io.example.Paint\"\nicons = \"p/paint-*.png\"\n" +
			"[[app]]\ncmd = \"./cmd/broken\"\nname = \"Broken\"\nid = \"io.example.Broken\"\nicon = \"p/broken.png\"\n",
		"p/draw-48.png":   pngData(t, 48),
		"p/draw.svg":      "<svg/>",
		"p/paint-48.png":  pngData(t, 48),
		"p/paint-256.png": pngData(t, 256),
		"p/broken.png":    "\x89PNG\r\n\x1a\nnot a png",
	})
	k := &asked{answer: []int{0}}
	if _, err := f.open(t, nil).Install(context.Background(), []string{"example.com/suite"}, InstallOptions{Pick: k.pick}, nil); err != nil {
		t.Fatal(err)
	}
	c := k.questions[0].Choices
	if len(c) != 4 || !c[0].Icon.SVG || string(c[0].Icon.Data) != "<svg/>" {
		t.Fatalf("choices %+v", c)
	}
	if c[1].Icon.SVG || string(c[1].Icon.Data) != pngData(t, 256) {
		t.Errorf("Paint's icon is not its largest PNG")
	}
	if c[2].Icon.Data != nil || c[3].Icon.Data != nil {
		t.Errorf("a broken icon or a program without an [[app]] has an icon")
	}
}

func TestPickingIsNotAskedForOneProgram(t *testing.T) {
	f := newFixture(t)
	f.appModule(t, "v1.0.0")
	a := f.open(t, nil)
	k := &asked{}
	if _, err := a.Install(context.Background(), []string{"github.com/someone/app@v1"}, InstallOptions{Pick: k.pick}, nil); err != nil {
		t.Fatal(err)
	}
	if len(k.questions) != 0 {
		t.Errorf("one program was asked about: %+v", k.questions)
	}
	if got := names(a, t); !slices.Equal(got, []string{"app v1.0.0 v1"}) {
		t.Errorf("installed %q", got)
	}
}

func TestAModuleWithoutSoftToml(t *testing.T) {
	f := newFixture(t)
	f.go_.add("example.com/tools", "v0.2.0", []string{"cmd/a", "cmd/b"}, map[string]string{"go.mod": "module example.com/tools"})
	a := f.open(t, nil)
	k := &asked{answer: []int{1}}
	if _, err := a.Install(context.Background(), []string{"example.com/tools"}, InstallOptions{Pick: k.pick}, nil); err != nil {
		t.Fatal(err)
	}
	if len(k.questions) != 1 || len(k.questions[0].Choices) != 2 || k.questions[0].Choices[0].Program != "a" {
		t.Errorf("questions %+v", k.questions)
	}
	if got := names(a, t); !slices.Equal(got, []string{"b v0.2.0 latest"}) {
		t.Errorf("installed %q", got)
	}
}

func TestAPackageIsInstalledAsBefore(t *testing.T) {
	f := newFixture(t)
	f.notesModule(t)
	a := f.open(t, nil)
	if _, err := a.Install(context.Background(), []string{"github.com/someone/notes/cmd/notes-sync@v1.3.0"}, InstallOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if got := names(a, t); !slices.Equal(got, []string{"notes-sync v1.3.0 v1.3.0"}) {
		t.Errorf("installed %q", got)
	}
}

func TestARepositoryTheGoCommandCannotFindSaysWhy(t *testing.T) {
	f := newFixture(t)
	f.notesModule(t)
	f.go_.failResolve["github.com/someone/missing"] = true
	f.go_.failResolve["github.com/someone/notes/cmd/notes-sync"] = true
	a := f.open(t, nil)
	asked := false
	pick := func(context.Context, PickQuestion) ([]string, error) { asked = true; return nil, nil }
	_, err := a.Install(context.Background(), []string{"github.com/someone/missing"}, InstallOptions{Pick: pick}, nil)
	errtest.Route(t, err, "App.Install->App.expand->fakeGo.Resolve.FakeGoResolveFailed")
	if asked || slices.ContainsFunc(f.go_.calls, func(c string) bool { return strings.HasPrefix(c, "install") }) {
		t.Errorf("a repository that cannot be found was asked about (%v) or built: %v", asked, f.go_.calls)
	}
	// A package of a module is no module: it is installed as a package, as go install does.
	if _, err := a.Install(context.Background(), []string{"github.com/someone/notes/cmd/notes-sync@v1.3.0"}, InstallOptions{Pick: pick}, nil); err != nil {
		t.Fatal(err)
	}
	if got := names(a, t); !slices.Equal(got, []string{"notes-sync v1.3.0 v1.3.0"}) {
		t.Errorf("installed %q", got)
	}
}

func TestPickingRefusals(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name  string
		pick  Pick
		route string
	}{
		{"nothing can ask", nil, "App.Install->App.expand->App.pickFrom.InstallPickNeeded"},
		{"nothing picked", (&asked{}).pick, "App.Install->App.expand->App.pickFrom.InstallNothingPicked"},
		{"a program the module does not have", func(context.Context, PickQuestion) ([]string, error) {
			return []string{"github.com/someone/notes/cmd/evil"}, nil
		}, "App.Install->App.expand->App.pickFrom.InstallPickInvalid"},
		{"the question fails", func(context.Context, PickQuestion) ([]string, error) {
			return nil, errors.New("TestPickFailed", "the terminal went away")
		}, "TestPickFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.notesModule(t)
			a := f.open(t, nil)
			_, err := a.Install(ctx, []string{"github.com/someone/notes"}, InstallOptions{Pick: tt.pick}, nil)
			meta := errtest.Route(t, err, tt.route)
			if tt.pick == nil && meta["choices"] != "notes, notes-sync, gen" {
				t.Errorf("choices %q", meta["choices"])
			}
			if got := names(a, t); len(got) != 0 {
				t.Errorf("installed %q", got)
			}
		})
	}
	t.Run("a module with no program", func(t *testing.T) {
		f := newFixture(t)
		f.go_.add("example.com/lib", "v1.0.0", nil, map[string]string{"go.mod": "module example.com/lib"})
		_, err := f.open(t, nil).Install(ctx, []string{"example.com/lib"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.Install->App.expand->App.pickFrom.InstallNothingToPick")
	})
	t.Run("the module cannot be downloaded", func(t *testing.T) {
		f := newFixture(t)
		f.notesModule(t)
		f.go_.failDownload["github.com/someone/notes"] = true
		_, err := f.open(t, nil).Install(ctx, []string{"github.com/someone/notes"}, InstallOptions{}, nil)
		errtest.Route(t, err, "App.Install->App.expand->App.pickFrom->App.choices->fakeGo.Download.FakeGoDownloadFailed")
	})
}

func TestTheChoicesAreBounded(t *testing.T) {
	f := newFixture(t)
	var packages []string
	for i := range maxChoices + 20 {
		packages = append(packages, fmt.Sprintf("cmd/p%03d", i))
	}
	f.go_.add("example.com/many", "v1.0.0", packages, map[string]string{"go.mod": "module example.com/many"})
	k := &asked{answer: []int{0}}
	if _, err := f.open(t, nil).Install(context.Background(), []string{"example.com/many"}, InstallOptions{Pick: k.pick}, nil); err != nil {
		t.Fatal(err)
	}
	if n := len(k.questions[0].Choices); n != maxChoices {
		t.Errorf("%d choices", n)
	}
}

func TestPickWordsAreSafe(t *testing.T) {
	c := Choice{Program: "x", App: "App\x1b[2J", ID: "id", Comment: "line\nbreak"}
	if w := PickWords(c); strings.ContainsAny(w, "\x1b\n") {
		t.Errorf("PickWords = %q", w)
	}
	q := PickQuestion{Module: "example.com/\x1b", Version: "v1", Choices: []Choice{c}}
	if h := PickHeader(q); strings.Contains(h, "\x1b") || !strings.HasSuffix(h, "has 1 program:") {
		t.Errorf("PickHeader = %q", h)
	}
}

func TestAnApplicationForAPhoneOnly(t *testing.T) {
	f := newFixture(t)
	f.go_.add("github.com/someone/pair", "v1.0.0", []string{"cmd/desk", "cmd/phone"}, map[string]string{
		"go.mod": "module github.com/someone/pair",
		"soft.toml": "[[app]]\ncmd = \"./cmd/phone\"\nname = \"Phone\"\nid = \"io.example.phone\"\nplatforms = [\"android\"]\n" +
			"[[app]]\ncmd = \"./cmd/desk\"\nname = \"Desk\"\nid = \"io.example.desk\"\nplatforms = [\"linux\", \"macos\", \"android\"]\n",
	})
	a := f.open(t, nil)
	k := &asked{answer: []int{0, 1}}
	results, err := a.Install(context.Background(), []string{"github.com/someone/pair"}, InstallOptions{Pick: k.pick}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var choices []string
	for _, c := range k.questions[0].Choices {
		choices = append(choices, PickWords(c))
	}
	if want := []string{"Desk (io.example.desk)", "phone: a command-line program"}; !slices.Equal(choices, want) {
		t.Errorf("choices %q, want %q", choices, want)
	}
	menus := map[string]string{}
	for _, r := range results {
		menus[r.Name] = r.Menu
	}
	if len(menus) != 2 || menus["desk"] != "Desk" || menus["phone"] != "" {
		t.Errorf("menus %q: an application for a phone only got a menu entry on the computer", menus)
	}
}
