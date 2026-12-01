package manifest

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

// module makes a module folder with the given files (path with slashes: content).
func module(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const mod = "github.com/someone/app"

func TestReadAFullManifest(t *testing.T) {
	dir := module(t, map[string]string{
		"soft.toml": `
[[app]]
cmd        = "./cmd/app"
name       = "App"
comment    = "What it does, in one line"
categories = ["Network", "System"]
keywords   = ["ssh", "server"]
terminal   = false
id         = "io.github.someone.app"
wm-class   = "io.github.someone.app"
icon       = "packaging/logo.svg"
icons      = ["packaging/icons/app-*.png", "packaging/logo.svg"]
future     = "a key of a newer Soft"

[[app]]
cmd  = "."
name = "Root"
terminal = true
icons = "packaging/icons/root-*.png"

[future-table]
x = 1
`,
		"packaging/logo.svg":         "<svg/>",
		"packaging/icons/app-16.png": "png",
		"packaging/icons/app-48.png": "png",
		"packaging/icons/other.png":  "png",
		"go.mod":                     "module " + mod,
	})
	apps, warnings, found, err := Read(context.Background(), dir, mod)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("found = false")
	}
	want := []App{
		{
			Package: mod + "/cmd/app", ID: "io.github.someone.app", Name: "App", Comment: "What it does, in one line",
			Categories: []string{"Network", "System"}, Keywords: []string{"ssh", "server"}, WMClass: "io.github.someone.app",
			Icons: []string{
				filepath.Join(dir, "packaging/icons/app-16.png"), filepath.Join(dir, "packaging/icons/app-48.png"),
				filepath.Join(dir, "packaging/logo.svg"),
			},
			Platforms: []string{Computer},
		},
		{Package: mod, ID: "app", Name: "Root", Terminal: true, Categories: nil, Keywords: nil, Platforms: []string{Computer}},
	}
	if !reflect.DeepEqual(apps, want) {
		t.Errorf("Read() =\n%#v\nwant\n%#v", apps, want)
	}
	var texts []string
	for _, w := range warnings {
		texts = append(texts, w.Text)
	}
	wantWarnings := []string{
		`soft.toml: "future-table" is not known to this Soft and is left out`,
		`soft.toml: the key "future" of an [[app]] is not known to this Soft and is left out`,
		`the icon pattern "packaging/icons/root-*.png" matches no file`,
	}
	if !reflect.DeepEqual(texts, wantWarnings) {
		t.Errorf("warnings = %q", texts)
	}
}

func TestReadWithoutAManifest(t *testing.T) {
	apps, warnings, found, err := Read(context.Background(), module(t, map[string]string{"go.mod": "module x"}), mod)
	if err != nil || found || apps != nil || warnings != nil {
		t.Errorf("Read() = %v, %v, %v, %v", apps, warnings, found, err)
	}
}

func TestReadAManifestWithoutApps(t *testing.T) {
	apps, _, found, err := Read(context.Background(), module(t, map[string]string{"soft.toml": "# nothing yet\n"}), mod)
	if err != nil || !found || len(apps) != 0 {
		t.Errorf("Read() = %v, %v, %v", apps, found, err)
	}
}

func TestWarningsAreSafe(t *testing.T) {
	dir := module(t, map[string]string{"soft.toml": "\"bad\\u001b[31m\" = 1\n"})
	_, warnings, _, err := Read(context.Background(), dir, mod)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || strings.ContainsRune(warnings[0].Text, 0x1b) {
		t.Errorf("warnings = %q", warnings)
	}
}

func TestReadRefuses(t *testing.T) {
	long := strings.Repeat("x", 81)
	const app = "[[app]]\ncmd = \".\"\nname = \"A\"\n"
	tests := []struct {
		name      string
		manifest  string
		files     map[string]string
		wantRoute string
	}{
		{"app as a table", "[app]\ncmd = \".\"", nil, "Read->parse.ManifestAppsInvalid"},
		{"app as a key", "app = 1", nil, "Read->parse.ManifestAppsInvalid"},
		{"a TOML error", "[[app]\n", nil, "Read->parse->Parse->parser.header.TomlTableNameUnterminated"},
		{"no cmd", "[[app]]\nname = \"A\"", nil, "readApp.ManifestCmdMissing"},
		{"cmd not a string", "[[app]]\ncmd = 1\nname = \"A\"", nil, "readApp->stringField.ManifestStringTypeInvalid"},
		{"cmd without ./", "[[app]]\ncmd = \"cmd/app\"\nname = \"A\"", nil, "readApp.ManifestCmdInvalid"},
		{"cmd with ..", "[[app]]\ncmd = \"./../evil\"\nname = \"A\"", nil, "readApp.ManifestCmdInvalid"},
		{"cmd with an empty name", "[[app]]\ncmd = \"./cmd//app\"\nname = \"A\"", nil, "readApp.ManifestCmdInvalid"},
		{"cmd ending in /", "[[app]]\ncmd = \"./cmd/\"\nname = \"A\"", nil, "readApp.ManifestCmdInvalid"},
		{"cmd with a backslash", "[[app]]\ncmd = './cmd\\app'\nname = \"A\"", nil, "readApp.ManifestCmdInvalid"},
		{"cmd absolute", "[[app]]\ncmd = \"/usr/bin\"\nname = \"A\"", nil, "readApp.ManifestCmdInvalid"},
		{"cmd with a space", "[[app]]\ncmd = \"./a b\"\nname = \"A\"", nil, "readApp.ManifestCmdInvalid"},
		{"no name", "[[app]]\ncmd = \".\"", nil, "readApp.ManifestNameMissing"},
		{"an empty name", "[[app]]\ncmd = \".\"\nname = \"\"", nil, "readApp->checkApp.ManifestNameInvalid"},
		{"a long name", "[[app]]\ncmd = \".\"\nname = \"" + long + "\"", nil, "readApp->checkApp.ManifestNameInvalid"},
		{"a name with a newline", "[[app]]\ncmd = \".\"\nname = \"A\\nExec=/bin/sh\"", nil, "readApp->checkApp.ManifestNameInvalid"},
		{"a long comment", "[[app]]\ncmd = \".\"\nname = \"A\"\ncomment = \"" + strings.Repeat("c", 201) + "\"", nil, "readApp->checkApp.ManifestCommentInvalid"},
		{"a comment with a tab", "[[app]]\ncmd = \".\"\nname = \"A\"\ncomment = \"a\\tb\"", nil, "readApp->checkApp.ManifestCommentInvalid"},
		{"keywords not a list", "[[app]]\ncmd = \".\"\nname = \"A\"\nkeywords = \"k\"", nil, "readApp->listField.ManifestListTypeInvalid"},
		{"a keyword not a string", "[[app]]\ncmd = \".\"\nname = \"A\"\nkeywords = [1]", nil, "readApp->listField.ManifestListItemTypeInvalid"},
		{"too many keywords", "[[app]]\ncmd = \".\"\nname = \"A\"\nkeywords = [" + strings.Repeat("\"k\",", 17) + "]", nil, "readApp->checkApp.ManifestTooManyKeywords"},
		{"an empty keyword", "[[app]]\ncmd = \".\"\nname = \"A\"\nkeywords = [\"\"]", nil, "readApp->checkApp.ManifestKeywordInvalid"},
		{"a keyword with ;", "[[app]]\ncmd = \".\"\nname = \"A\"\nkeywords = [\"a;b\"]", nil, "readApp->checkApp.ManifestKeywordInvalid"},
		{"too many categories", "[[app]]\ncmd = \".\"\nname = \"A\"\ncategories = [" + strings.Repeat("\"C\",", 9) + "]", nil, "readApp->checkApp.ManifestTooManyCategories"},
		{"a category with a space", "[[app]]\ncmd = \".\"\nname = \"A\"\ncategories = [\"A B\"]", nil, "readApp->checkApp.ManifestCategoryInvalid"},
		{"a category with ;", "[[app]]\ncmd = \".\"\nname = \"A\"\ncategories = [\"A;B\"]", nil, "readApp->checkApp.ManifestCategoryInvalid"},
		{"an empty category", "[[app]]\ncmd = \".\"\nname = \"A\"\ncategories = [\"\"]", nil, "readApp->checkApp.ManifestCategoryInvalid"},
		{"terminal not a boolean", "[[app]]\ncmd = \".\"\nname = \"A\"\nterminal = \"yes\"", nil, "readApp->boolField.ManifestBoolTypeInvalid"},
		{"a long wm-class", "[[app]]\ncmd = \".\"\nname = \"A\"\nwm-class = \"" + strings.Repeat("w", 101) + "\"", nil, "readApp->checkApp.ManifestWMClassInvalid"},
		{"an id with a slash", "[[app]]\ncmd = \".\"\nname = \"A\"\nid = \"../evil\"", nil, "readApp.ManifestIDInvalid"},
		{"an id starting with a dot", "[[app]]\ncmd = \".\"\nname = \"A\"\nid = \".hidden\"", nil, "readApp.ManifestIDInvalid"},
		{"an id ending in .desktop", "[[app]]\ncmd = \".\"\nname = \"A\"\nid = \"a.desktop\"", nil, "readApp.ManifestIDInvalid"},
		{"a long id", "[[app]]\ncmd = \".\"\nname = \"A\"\nid = \"" + strings.Repeat("i", 101) + "\"", nil, "readApp.ManifestIDInvalid"},
		{"a program name that is no id", "[[app]]\ncmd = \"./cmd/ăpp\"\nname = \"A\"", nil, "readApp.ManifestIDInvalid"},
		{"icon not a string", "[[app]]\ncmd = \".\"\nname = \"A\"\nicon = [\"a.png\"]", nil, "iconsOf->stringField.ManifestStringTypeInvalid"},
		{"icons not a list of strings", "[[app]]\ncmd = \".\"\nname = \"A\"\nicons = 1", nil, "iconsOf->listField.ManifestListTypeInvalid"},
		{"an absolute icon path", "[[app]]\ncmd = \".\"\nname = \"A\"\nicon = \"/etc/passwd\"", nil, "ResolveIcons.ManifestIconPathInvalid"},
		{"an icon path with ..", "[[app]]\ncmd = \".\"\nname = \"A\"\nicon = \"../x.png\"", nil, "ResolveIcons.ManifestIconPathInvalid"},
		{"a * in a folder", "[[app]]\ncmd = \".\"\nname = \"A\"\nicons = \"*/a.png\"", nil, "ResolveIcons.ManifestIconPathInvalid"},
		{"an icon that does not exist", "[[app]]\ncmd = \".\"\nname = \"A\"\nicon = \"logo.png\"", nil, "checkIconFile.ManifestIconMissing"},
		{"an icon that is a folder", "[[app]]\ncmd = \".\"\nname = \"A\"\nicon = \"dir\"", map[string]string{"dir/x": ""}, "checkIconFile.ManifestIconNotFile"},
		{"a pattern of everything", "[[app]]\ncmd = \".\"\nname = \"A\"\nicons = \"dir/*\"", map[string]string{"dir/x": ""}, "matchPattern.ManifestIconPatternTooBroad"},
		{"two apps with one cmd", "[[app]]\ncmd = \".\"\nname = \"A\"\n[[app]]\ncmd = \"./\"\nname = \"B\"\nid = \"b\"", nil, "Read->parse.ManifestCmdDuplicate"},
		{"two apps with one id", "[[app]]\ncmd = \"./a\"\nname = \"A\"\nid = \"x\"\n[[app]]\ncmd = \"./b\"\nname = \"B\"\nid = \"x\"", nil, "Read->parse.ManifestIDDuplicate"},
		{"a manifest too large", "# " + strings.Repeat("x", MaxManifestBytes), nil, "Read->ReadFile.FileTooLarge"},
		{"platforms not a list", app + "platforms = \"linux\"", nil, "readApp->readPlatforms->listField.ManifestListTypeInvalid"},
		{"a platform not a string", app + "platforms = [1]", nil, "readApp->readPlatforms->listField.ManifestListItemTypeInvalid"},
		{"too many platforms", app + "platforms = [" + strings.Repeat("\"linux\",", MaxPlatforms+1) + "]", nil, "readApp->readPlatforms.ManifestTooManyPlatforms"},
		{"android without an id", app + "platforms = [\"android\"]", nil, "readApp->readPlatforms.ManifestAndroidIDMissing"},
		{"an Android ID of one part", app + "id = \"app\"\nplatforms = [\"android\"]", nil, "readApp->readPlatforms.ManifestAndroidIDInvalid"},
		{"an Android ID part with a digit first", app + "id = \"io.1app\"\nplatforms = [\"android\"]", nil, "readApp->readPlatforms.ManifestAndroidIDInvalid"},
		{"an Android ID with a -", app + "id = \"io.my-app\"\nplatforms = [\"android\"]", nil, "readApp->readPlatforms.ManifestAndroidIDInvalid"},
		{"an Android ID with an empty part", app + "id = \"io..app\"\nplatforms = [\"android\"]", nil, "readApp->readPlatforms.ManifestAndroidIDInvalid"},
		{"an Android ID ending in .", app + "id = \"io.app.\"\nplatforms = [\"android\"]", nil, "readApp->readPlatforms.ManifestAndroidIDInvalid"},
		{"ios without an id", app + "platforms = [\"ios\"]", nil, "readApp->readPlatforms.ManifestIOSIDMissing"},
		{"a bundle ID of one part", app + "id = \"app\"\nplatforms = [\"ios\"]", nil, "readApp->readPlatforms.ManifestIOSIDInvalid"},
		{"a bundle ID with an empty part", app + "id = \"io..app\"\nplatforms = [\"ios\"]", nil, "readApp->readPlatforms.ManifestIOSIDInvalid"},
		{"a bundle ID part starting with -", app + "id = \"io.-app\"\nplatforms = [\"ios\"]", nil, "readApp->readPlatforms.ManifestIOSIDInvalid"},
		{"a bundle ID with _", app + "id = \"io.my_app\"\nplatforms = [\"ios\"]", nil, "readApp->readPlatforms.ManifestIOSIDInvalid"},
		{"permissions not a list", app + "id = \"io.app\"\nplatforms = [\"android\"]\nandroid-permissions = \"x\"", nil, "readApp->readPlatforms->listField.ManifestListTypeInvalid"},
		{"too many permissions", app + "id = \"io.app\"\nplatforms = [\"android\"]\nandroid-permissions = [" + strings.Repeat("\"p\",", MaxPermissions+1) + "]", nil, "readApp->readPlatforms.ManifestTooManyPermissions"},
		{"an empty permission", app + "id = \"io.app\"\nplatforms = [\"android\"]\nandroid-permissions = [\"\"]", nil, "readApp->readPlatforms.ManifestPermissionInvalid"},
		{"a permission with a space", app + "id = \"io.app\"\nplatforms = [\"android\"]\nandroid-permissions = [\"a b\"]", nil, "readApp->readPlatforms.ManifestPermissionInvalid"},
		{"a permission with a /", app + "id = \"io.app\"\nplatforms = [\"android\"]\nandroid-permissions = [\"../x\"]", nil, "readApp->readPlatforms.ManifestPermissionInvalid"},
		{"a long permission", app + "id = \"io.app\"\nplatforms = [\"android\"]\nandroid-permissions = [\"" + strings.Repeat("p", MaxPermissionRunes+1) + "\"]", nil, "readApp->readPlatforms.ManifestPermissionInvalid"},
		{"requires not a list", app + "requires = \"./cmd/b\"", nil, "readApp->readRequires->listField.ManifestListTypeInvalid"},
		{"requires of numbers", app + "requires = [1]", nil, "readApp->readRequires->listField.ManifestListItemTypeInvalid"},
		{"too many required programs", app + "requires = [" + strings.Repeat("\"./b\",", MaxRequires+1) + "]", nil, "readApp->readRequires.ManifestTooManyRequires"},
		{"a required program of another module", app + "requires = [\"github.com/other/tool\"]", nil, "readApp->readRequires.ManifestRequiresInvalid"},
		{"a required program above the module", app + "requires = [\"./../tool\"]", nil, "readApp->readRequires.ManifestRequiresInvalid"},
		{"a required program with a flag's name", app + "requires = [\"-toolexec=x\"]", nil, "readApp->readRequires.ManifestRequiresInvalid"},
		{"a required pattern", app + "requires = [\"./...\"]", nil, "readApp->readRequires.ManifestRequiresInvalid"},
		{"a required pattern below a folder", app + "requires = [\"./cmd/...\"]", nil, "readApp->readRequires.ManifestRequiresInvalid"},
		{"an empty required program", app + "requires = [\"\"]", nil, "readApp->readRequires.ManifestRequiresInvalid"},
		{"an absolute required program", app + "requires = [\"/usr/bin/tool\"]", nil, "readApp->readRequires.ManifestRequiresInvalid"},
		{"an application that requires itself", app + "requires = [\"./\"]", nil, "readApp->readRequires.ManifestRequiresItself"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{"soft.toml": tt.manifest}
			for k, v := range tt.files {
				files[k] = v
			}
			_, _, _, err := Read(context.Background(), module(t, files), mod)
			errtest.Route(t, err, tt.wantRoute)
		})
	}
	t.Run("too many icons", func(t *testing.T) {
		files := map[string]string{"soft.toml": "[[app]]\ncmd = \".\"\nname = \"A\"\nicons = \"i/a-*.png\""}
		for i := 0; i < MaxIcons+1; i++ {
			files["i/a-"+strings.Repeat("x", i+1)+".png"] = "png"
		}
		_, _, _, err := Read(context.Background(), module(t, files), mod)
		errtest.Route(t, err, "ResolveIcons.func1.ManifestTooManyIcons")
	})
	t.Run("a relative module folder", func(t *testing.T) {
		_, _, _, err := Read(context.Background(), "relative", mod)
		errtest.Route(t, err, "Read.ManifestModuleDirInvalid")
	})
	t.Run("a cancelled context", func(t *testing.T) {
		_, _, _, err := Read(errtest.Cancelled(), module(t, map[string]string{"soft.toml": ""}), mod)
		errtest.Route(t, err, "Read->ReadFile.StorageReadCancelled")
	})
}

func TestIconsThatLeaveTheModule(t *testing.T) {
	outside := module(t, map[string]string{"secret.png": "png", "icons/a-1.png": "png"})
	dir := module(t, map[string]string{"soft.toml": ""})
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(dir, "link.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(dir, "real", "a-2.png")); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		paths     []string
		wantRoute string
	}{
		{"a link to a file outside", []string{"link.png"}, "checkIconFile.ManifestIconNotFile"},
		{"a file in a linked folder", []string{"linked/secret.png"}, "checkIconFile.ManifestIconOutside"},
		{"a pattern in a linked folder", []string{"linked/icons/a-*.png"}, "matchPattern.ManifestIconPatternDirInvalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := ResolveIcons(dir, tt.paths, 1)
			errtest.Route(t, err, tt.wantRoute)
		})
	}
	t.Run("a pattern leaves links out", func(t *testing.T) {
		files, warnings, err := ResolveIcons(dir, []string{"real/a-*.png"}, 1)
		if err != nil || len(files) != 0 || len(warnings) != 1 {
			t.Errorf("ResolveIcons() = %v, %v, %v", files, warnings, err)
		}
	})
	t.Run("a module folder that does not exist", func(t *testing.T) {
		_, _, err := ResolveIcons(filepath.Join(dir, "missing"), nil, 1)
		errtest.Route(t, err, "ResolveIcons.ManifestModuleDirUnresolved")
	})
}

func TestIconFolderErrors(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read any folder")
	}
	dir := module(t, map[string]string{"locked/a-1.png": "png"})
	locked := filepath.Join(dir, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	_, _, err := ResolveIcons(dir, []string{"locked/a-*.png"}, 1)
	errtest.Route(t, err, "matchPattern.ManifestIconListFailed")
	_, _, err = ResolveIcons(dir, []string{"locked/a-1.png"}, 1)
	errtest.Route(t, err, "checkIconFile.ManifestIconStatFailed")
}

func TestWildcard(t *testing.T) {
	for _, tt := range []struct {
		pattern, name string
		want          bool
	}{
		{"app-*.png", "app-16.png", true},
		{"app-*.png", "app-.png", true},
		{"app-*.png", "app-16.svg", false},
		{"app-*.png", "xapp-16.png", false},
		{"*.png", "a.png", true},
		{"a*b*c", "abc", true},
		{"a*b*c", "aXbYc", true},
		{"a*b*c", "acb", false},
		{"[a]*.png", "[a]1.png", true},
		{"?*.png", "x1.png", false},
	} {
		if got := wildcard(tt.pattern, tt.name); got != tt.want {
			t.Errorf("wildcard(%q, %q) = %v, want %v", tt.pattern, tt.name, got, tt.want)
		}
	}
}

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{
		"app": true, "io.github.someone.app": true, "a_b-c.1": true, "1app": true,
		"": false, ".app": false, "-app": false, "a/b": false, "a b": false, "a.desktop": false, strings.Repeat("a", 101): false,
	} {
		if got := ValidID(id); got != want {
			t.Errorf("ValidID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestParse(t *testing.T) {
	data := []byte("[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\nid = \"io.example.Notes\"\nicon = \"packaging/missing.svg\"\nterminal = true\n")
	apps, warnings, err := Parse(data, "example.com/notes")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("Parse() = %v, %v", warnings, err)
	}
	if len(apps) != 1 || apps[0].Package != "example.com/notes/cmd/notes" || apps[0].ID != "io.example.Notes" || !apps[0].Terminal || apps[0].Icons != nil {
		t.Errorf("apps %+v", apps)
	}
	refusals := []struct {
		name, data, route string
	}{
		{"too large", "# " + strings.Repeat("x", MaxManifestBytes), "Parse.ManifestDataTooLarge"},
		{"a name on two lines", "[[app]]\ncmd = \".\"\nname = \"A\\nB\"", "Parse->parse->readApp->checkApp.ManifestNameInvalid"},
		{"not TOML", "[[app]\n", "Parse->parse->Parse->parser.header.TomlTableNameUnterminated"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := Parse([]byte(tt.data), "example.com/notes")
			errtest.Route(t, err, tt.route)
		})
	}
}

func TestPlatforms(t *testing.T) {
	const app = "[[app]]\ncmd = \"./cmd/app\"\nname = \"App\"\n"
	tests := []struct {
		name        string
		manifest    string
		platforms   []string
		permissions []string
		warnings    []string
	}{
		{"none said", app, []string{Computer}, nil, nil},
		{"linux and android", app + "id = \"io.github.someone.App_2\"\nplatforms = [\"linux\", \"android\"]\nandroid-permissions = [\"android.permission.INTERNET\", \"android.permission.CAMERA\"]",
			[]string{PlatformLinux, PlatformAndroid}, []string{"android.permission.INTERNET", "android.permission.CAMERA"}, nil},
		{"macos and linux", app + "platforms = [\"macos\", \"linux\"]", []string{PlatformMacOS, PlatformLinux}, nil, nil},
		{"android only", app + "id = \"io.example.app\"\nplatforms = [\"android\"]", []string{PlatformAndroid}, nil, nil},
		{"a platform of a newer Soft", app + "id = \"io.example.app\"\nplatforms = [\"linux\", \"windows\", \"android\", \"linux\"]",
			[]string{PlatformLinux, PlatformAndroid}, nil, []string{`soft.toml: the platform "windows" of an [[app]] is not known to this Soft and is left out`}},
		{"only platforms of a newer Soft", app + "platforms = [\"windows\"]", []string{},
			nil, []string{`soft.toml: the platform "windows" of an [[app]] is not known to this Soft and is left out`}},
		{"ios only", app + "id = \"io.example.my-app\"\nplatforms = [\"ios\"]", []string{PlatformIOS}, nil, nil},
		{"every platform", app + "id = \"io.example.app\"\nplatforms = [\"linux\", \"macos\", \"android\", \"ios\"]",
			[]string{PlatformLinux, PlatformMacOS, PlatformAndroid, PlatformIOS}, nil, nil},
		{"no platform", app + "platforms = []", []string{}, nil, nil},
		{"permissions without android", app + "android-permissions = [\"android.permission.INTERNET\"]", []string{Computer},
			nil, []string{`soft.toml: android-permissions is left out, since the [[app]] App is not for android`}},
		{"a hostile platform", app + "platforms = [\"linux\", \"\\u001b[2J\"]", []string{PlatformLinux},
			nil, []string{"soft.toml: the platform \"\ufffd[2J\" of an [[app]] is not known to this Soft and is left out"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			apps, warnings, err := Parse([]byte(tt.manifest), mod)
			if err != nil {
				t.Fatal(err)
			}
			if len(apps) != 1 || !reflect.DeepEqual(apps[0].Platforms, tt.platforms) || !reflect.DeepEqual(apps[0].AndroidPermissions, tt.permissions) {
				t.Fatalf("apps %+v", apps)
			}
			var texts []string
			for _, w := range warnings {
				texts = append(texts, w.Text)
			}
			if !reflect.DeepEqual(texts, tt.warnings) {
				t.Errorf("warnings %q, want %q", texts, tt.warnings)
			}
			for _, p := range []string{PlatformLinux, PlatformAndroid, PlatformIOS} {
				if apps[0].RunsOn(p) != slices.Contains(tt.platforms, p) {
					t.Errorf("RunsOn(%s) = %v", p, apps[0].RunsOn(p))
				}
			}
		})
	}
}

func TestRequires(t *testing.T) {
	const app = "[[app]]\ncmd = \"./cmd/gapp\"\nname = \"App\"\n"
	tests := []struct {
		name     string
		manifest string
		want     []string
	}{
		{"none said", app, nil},
		{"an empty list", app + "requires = []", nil},
		{"one program", app + "requires = [\"./cmd/app\"]", []string{mod + "/cmd/app"}},
		{"the module's own program", app + "requires = [\".\"]", []string{mod}},
		{"in the manifest's order, each once", app + "requires = [\"./cmd/b\", \"./cmd/a\", \"./cmd/b\"]", []string{mod + "/cmd/b", mod + "/cmd/a"}},
		{"with an application for a phone", app + "id = \"io.example.app\"\nplatforms = [\"android\"]\nrequires = [\"./cmd/app\"]", []string{mod + "/cmd/app"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			apps, warnings, err := Parse([]byte(tt.manifest), mod)
			if err != nil || len(warnings) != 0 {
				t.Fatalf("Parse() = %v, %v", warnings, err)
			}
			if len(apps) != 1 || !reflect.DeepEqual(apps[0].Requires, tt.want) {
				t.Errorf("requires %q, want %q", apps[0].Requires, tt.want)
			}
		})
	}
}
