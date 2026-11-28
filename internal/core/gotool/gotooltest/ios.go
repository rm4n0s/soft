package gotooltest

import "maps"

// fakeGlutterIOS is the main package of the fake glutter-ios (docs/SPEC.md §23.4): build writes
// an app bundle, a folder whose Info.plist names the identifier, the name and the version, and
// whose file "signed" says how it was signed: "ad hoc" for the Simulator, else the team and the
// profile's size, after checking that the package, the icon and the profile are there.
const fakeGlutterIOS = `package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	record("glutter-ios")
	if len(os.Args) < 2 || os.Args[1] != "build" {
		fail("usage: glutter-ios build ...")
	}
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	sim := fs.Bool("sim", false, "")
	out, id, name, version := fs.String("o", "", ""), fs.String("id", "", ""), fs.String("name", "", ""), fs.String("version", "", "")
	icon, team, profile := fs.String("icon", "", ""), fs.String("team", "", ""), fs.String("profile", "", "")
	_ = fs.Parse(os.Args[2:])
	if fs.NArg() != 1 {
		fail("one package is needed")
	}
	if _, err := os.Stat(fs.Arg(0)); err != nil {
		fail("no package " + fs.Arg(0))
	}
	if *icon != "" {
		if _, err := os.Stat(*icon); err != nil {
			fail("the icon: " + err.Error())
		}
	}
	signed := "ad hoc"
	if !*sim {
		data, err := os.ReadFile(*profile)
		if err != nil || *team == "" {
			fail("a build for a device needs -team and -profile")
		}
		signed = fmt.Sprintf("team %s, a profile of %d bytes", *team, len(data))
	} else if *team != "" || *profile != "" {
		fail("-sim takes no team and no profile")
	}
	if os.Getenv("SOFT_FAKE_TOOL_NO_APP") == "1" {
		return
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err.Error())
	}
	plist := "<plist><dict><key>CFBundleIdentifier</key><string>" + *id + "</string><key>CFBundleName</key><string>" + *name +
		"</string><key>CFBundleShortVersionString</key><string>" + *version + "</string></dict></plist>\n"
	files := map[string]string{"Info.plist": plist, "signed": signed + "\n", "main": "fake-ios-binary\n"}
	for file, text := range files {
		if err := os.WriteFile(filepath.Join(*out, file), []byte(text), 0o644); err != nil {
			fail(err.Error())
		}
	}
	fmt.Println("built", fs.Arg(0), "into", *out)
}
` + fakeToolCommon

// GlutterIOSApp returns the files of GlutterApp for iOS too, with a 180-pixel PNG icon beside
// the 64-pixel one; and any extra files given, which replace those of the same name.
func GlutterIOSApp(module, glutterVersion string, extra map[string]string) map[string]string {
	files := GlutterApp(module, glutterVersion, map[string]string{
		"soft.toml": "[[app]]\ncmd = \"./cmd/notes\"\nname = \"Notes\"\nid = \"io.example.notes\"\n" +
			"icons = [\"packaging/notes-64.png\", \"packaging/notes-180.png\"]\nplatforms = [\"linux\", \"android\", \"ios\"]\n",
		"packaging/notes-180.png": PNG(180),
	})
	maps.Copy(files, extra)
	return files
}
