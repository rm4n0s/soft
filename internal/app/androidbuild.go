package app

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/gotool"
	"github.com/rm4n0s/soft/internal/core/icons"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of an Android build (docs/SPEC.md §21.1, §21.4).
const (
	TagAndroidModuleReplaces       = "AndroidModuleReplaces"
	TagAndroidToolTooOld           = "AndroidToolTooOld"
	TagAndroidToolUnknown          = "AndroidToolUnknown"
	TagAndroidCLibraryMissing      = "AndroidCLibraryMissing"
	TagAndroidPkgConfig            = "AndroidPkgConfig"
	TagAndroidManifestNotFile      = "AndroidManifestNotFile"
	TagAndroidManifestInvalid      = "AndroidManifestInvalid"
	TagAndroidManifestPermission   = "AndroidManifestPermissionInvalid"
	TagAndroidManifestPermissions  = "AndroidManifestTooManyPermissions"
	TagAndroidArchUnknown          = "AndroidArchUnknown"
	TagAndroidWorkFailed           = "AndroidWorkFailed"
	TagAndroidModuleTooLarge       = "AndroidModuleTooLarge"
	TagAndroidModuleLink           = "AndroidModuleLink"
	TagAndroidModuleWalkFailed     = "AndroidModuleWalkFailed"
	TagAndroidModuleDirFailed      = "AndroidModuleDirFailed"
	TagAndroidModuleCopyCancelled  = "AndroidModuleCopyCancelled"
	TagAndroidCopyOpenFailed       = "AndroidCopyOpenFailed"
	TagAndroidCopyCreateFailed     = "AndroidCopyCreateFailed"
	TagAndroidCopyWriteFailed      = "AndroidCopyWriteFailed"
	TagAndroidKeyDirFailed         = "AndroidKeyDirFailed"
	TagAndroidKeyWriteFailed       = "AndroidKeyWriteFailed"
	TagAndroidKeyRemoveFailed      = "AndroidKeyRemoveFailed"
	TagAndroidIconWriteFailed      = "AndroidIconWriteFailed"
	TagAndroidSignatureWrong       = "AndroidSignatureWrong"
	TagAndroidPackageOutsideModule = "AndroidPackageOutsideModule"
	TagAndroidToolVersionInvalid   = "AndroidToolVersionInvalid"
	TagAndroidMobileVersionInvalid = "AndroidMobileVersionInvalid"
	TagAndroidModuleInfoFailed     = "AndroidModuleInfoFailed"
)

// The bounds of an Android build (docs/SPEC.md §21.4).
const (
	// maxModuleBytes is the most a module's folder may hold to be copied for a build.
	maxModuleBytes = 512 << 20
	// maxAndroidManifestBytes is the most of a gomobile application's AndroidManifest.xml read.
	maxAndroidManifestBytes = 64 << 10
	// minIconSide is the smallest square PNG given to glutter-android as the launcher's icon.
	minIconSide = 48
)

// minGlutter is the oldest Glutter whose glutter-android Soft runs (docs/SPEC.md §21.1).
const minGlutter = "v1.17.16"

// systemLibraries are the NDK's own libraries, which a program for a phone may link with
// (docs/SPEC.md §21.4, D33).
var systemLibraries = map[string]bool{
	"c": true, "m": true, "dl": true, "log": true, "android": true, "EGL": true, "GLESv2": true, "GLESv3": true,
	"vulkan": true, "aaudio": true, "OpenSLES": true, "mediandk": true, "camera2ndk": true, "jnigraphics": true, "z": true,
}

// validAndroidPermission matches the name of an Android permission.
var validAndroidPermission = regexp.MustCompile(`^[A-Za-z0-9._]{1,100}$`)

// androidTool is the Android tool of an application and the version it runs at.
type androidTool struct {
	// name is "glutter-android" or "gomobile"; command its path for go run; module its module.
	name, command, module string
	// version is the version of module that the application requires.
	version string
}

// String says the tool and its version, as the phone's list keeps it.
func (t androidTool) String() string { return t.name + " " + t.version }

// glutter says whether the tool is glutter-android.
func (t androidTool) glutter() bool { return t.command == gotool.ToolGlutterAndroid }

// chooseTool chooses an application's Android tool from its go.mod (docs/SPEC.md §21.1): a direct
// requirement of Glutter means glutter-android, else one of golang.org/x/mobile gomobile. A
// go.mod with a replace directive is refused.
func chooseTool(mf gotool.ModFile) (androidTool, error) {
	if len(mf.Replace) > 0 {
		return androidTool{}, errors.New(TagAndroidModuleReplaces, "the module's go.mod replaces a module, which go install refuses too",
			"module", mf.Module.Path, "replaces", mf.Replace[0].Old.Path)
	}
	direct := func(path string) (string, bool) {
		for _, r := range mf.Require {
			if r.Path == path && !r.Indirect {
				return r.Version, true
			}
		}
		return "", false
	}
	if v, ok := direct("github.com/rm4n0s/glutter"); ok {
		if !validVersion(v) {
			return androidTool{}, errors.New(TagAndroidToolVersionInvalid, "the version of the Android tool is not one Soft gives to go run", "version", v)
		}
		if compareSemver(v, minGlutter) < 0 {
			return androidTool{}, errors.New(TagAndroidToolTooOld, "the application requires a Glutter older than Soft builds with",
				"version", v, "minimum", minGlutter)
		}
		return androidTool{name: "glutter-android", command: gotool.ToolGlutterAndroid, module: "github.com/rm4n0s/glutter", version: v}, nil
	}
	if v, ok := direct("golang.org/x/mobile"); ok {
		if !validVersion(v) {
			return androidTool{}, errors.New(TagAndroidMobileVersionInvalid, "the version of golang.org/x/mobile is not one Soft gives to go run", "version", v)
		}
		return androidTool{name: "gomobile", command: gotool.ToolGomobile, module: "golang.org/x/mobile", version: v}, nil
	}
	return androidTool{}, errors.New(TagAndroidToolUnknown, "the module requires neither Glutter nor golang.org/x/mobile, so Soft does not know how to build it for Android",
		"module", mf.Module.Path)
}

// validSemver matches a semantic version as go.mod writes one.
var validSemver = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

// validVersion says whether v is a semantic version Soft gives to go run.
func validVersion(v string) bool { return len(v) <= 100 && validSemver.MatchString(v) }

// compareSemver orders two valid semantic versions: by their numbers, then a pre-release before
// its release, then pre-releases by their text.
func compareSemver(a, b string) int {
	ma, mb := validSemver.FindStringSubmatch(a), validSemver.FindStringSubmatch(b)
	for i := 1; i <= 3; i++ {
		na, _ := strconv.Atoi(ma[i])
		nb, _ := strconv.Atoi(mb[i])
		if na != nb {
			if na < nb {
				return -1
			}
			return 1
		}
	}
	switch pa, pb := ma[4], mb[4]; {
	case pa == pb:
		return 0
	case pa == "":
		return 1
	case pb == "":
		return -1
	default:
		return strings.Compare(pa, pb)
	}
}

// cgoCheck refuses a build that links a C library Android does not have, or that asks
// pkg-config, by the cgo directives of the packages it compiles (docs/SPEC.md §21.4, D33). The
// standard library's own are Go's. C files are compiled by the NDK and are no reason to refuse.
func cgoCheck(deps []gotool.DepPackage) error {
	for _, p := range deps {
		if p.Standard {
			continue
		}
		if len(p.CgoPkgConfig) > 0 {
			return errors.New(TagAndroidPkgConfig, "a package asks pkg-config, which does not know Android's libraries",
				"package", p.ImportPath, "names", strings.Join(p.CgoPkgConfig, " "))
		}
		for _, flag := range p.CgoLDFLAGS {
			if lib, ok := strings.CutPrefix(flag, "-l"); ok && !systemLibraries[lib] {
				return errors.New(TagAndroidCLibraryMissing, "a package links a C library that Android does not have",
					"package", p.ImportPath, "library", lib)
			}
		}
	}
	return nil
}

// goArch is the Go architecture of a phone's ABI, and the name the tools' flags take.
func goArch(abi string) (string, error) {
	switch abi {
	case android.ABIArm64:
		return "arm64", nil
	case android.ABIx8664:
		return "amd64", nil
	}
	return "", errors.New(TagAndroidArchUnknown, "Soft knows no Go architecture for the ABI", "abi", abi)
}

// packageDir returns the folder of the application's package relative to the module's root, as a
// tool takes it: "." or "./cmd/app".
func packageDir(module, pkg string) (string, error) {
	if pkg == module {
		return ".", nil
	}
	rel, ok := strings.CutPrefix(pkg, module+"/")
	if !ok || rel == "" {
		return "", errors.New(TagAndroidPackageOutsideModule, "the application's package is not in its module", "module", module, "package", pkg)
	}
	return "./" + rel, nil
}

// androidPrep is what Soft learned of an application before it asks (docs/SPEC.md §21.4 steps 2
// and 3): its tool, the permissions it asks for, and the warnings.
type androidPrep struct {
	tool        androidTool
	permissions []string
	warnings    []string
}

// prepareAndroid chooses the application's tool, reads the permissions it asks for, and makes
// the cgo check for the phone's ABI, running nothing of the module (docs/SPEC.md §21.4 step 2).
// dir is the module's source.
func (a *App) prepareAndroid(ctx context.Context, tool GoTool, dir, module string, app manifest.App, abi string, out gotool.Output) (androidPrep, error) {
	arch, err := goArch(abi)
	if err != nil {
		return androidPrep{}, err
	}
	rel, err := packageDir(module, app.Package)
	if err != nil {
		return androidPrep{}, err
	}
	mf, err := tool.ModFile(ctx, dir, out)
	if err != nil {
		return androidPrep{}, err
	}
	t, err := chooseTool(mf)
	if err != nil {
		return androidPrep{}, err
	}
	prep := androidPrep{tool: t, permissions: app.AndroidPermissions}
	if !t.glutter() {
		if len(app.AndroidPermissions) > 0 {
			prep.warnings = append(prep.warnings, "soft.toml: android-permissions is left out: gomobile takes the permissions of the AndroidManifest.xml")
		}
		if prep.permissions, err = gomobilePermissions(ctx, filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			return androidPrep{}, err
		}
	}
	deps, err := tool.Deps(ctx, dir, rel, storage.Env{"GOOS": "android", "GOARCH": arch, "CGO_ENABLED": "1"}, out)
	if err != nil {
		return androidPrep{}, err
	}
	if err := cgoCheck(deps); err != nil {
		return androidPrep{}, err
	}
	return prep, nil
}

// gomobilePermissions reads the names of the <uses-permission> of the AndroidManifest.xml in a
// gomobile application's folder (docs/SPEC.md §21.4 step 2): none without one.
func gomobilePermissions(ctx context.Context, pkgDir string) ([]string, error) {
	path := filepath.Join(pkgDir, "AndroidManifest.xml")
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New(TagAndroidManifestNotFile, "the AndroidManifest.xml of the application is not a file", "path", path)
	}
	data, err := storage.ReadFile(ctx, path, maxAndroidManifestBytes)
	if err != nil {
		return nil, err
	}
	var m struct {
		XMLName xml.Name `xml:"manifest"`
		Uses    []struct {
			Name string `xml:"http://schemas.android.com/apk/res/android name,attr"`
		} `xml:"uses-permission"`
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	if err := dec.Decode(&m); err != nil {
		return nil, errors.NewErr(TagAndroidManifestInvalid, err).SetMetadata("path", path)
	}
	if len(m.Uses) > manifest.MaxPermissions {
		return nil, errors.New(TagAndroidManifestPermissions, "the AndroidManifest.xml asks for more than 32 permissions", "path", path, "count", len(m.Uses))
	}
	var names []string
	for _, u := range m.Uses {
		if !validAndroidPermission.MatchString(u.Name) {
			return nil, errors.New(TagAndroidManifestPermission, "the AndroidManifest.xml names a permission that is no permission's name", "path", path, "permission", u.Name)
		}
		names = append(names, u.Name)
	}
	return names, nil
}

// androidBuild is one build of an application for a phone (docs/SPEC.md §21.4 step 5).
type androidBuild struct {
	// module and dir are the module's path and the folder of its source.
	module, dir string
	// app is the application; tool its Android tool; abi the phone's ABI.
	app  manifest.App
	tool androidTool
	abi  string
	// stage reports the stages of the build; it may be nil.
	stage func(StageName)
}

// buildAPK builds the application into an APK signed with key, in a work folder of its own
// (mode 0700) that holds a copy of the module, and gives the APK to use (which installs it). The
// key's files are in the work folder only until the APK is signed; the work folder is removed
// when buildAPK ends, whatever happened. It returns the build's warnings.
func (a *App) buildAPK(ctx context.Context, tool GoTool, sdk android.Tool, b androidBuild, key android.SigningKey,
	out gotool.Output, use func(apk string) error) ([]string, error) {
	arch, err := goArch(b.abi)
	if err != nil {
		return nil, err
	}
	rel, err := packageDir(b.module, b.app.Package)
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp(a.dirs.State, "android-build-")
	if err != nil {
		return nil, errors.NewErr(TagAndroidWorkFailed, err).SetMetadata("dir", a.dirs.State)
	}
	defer func() {
		if err := os.RemoveAll(work); err != nil {
			a.log.Warn("the work folder of an Android build could not be removed", "dir", work, "err", err)
		}
	}()
	moduleCopy := filepath.Join(work, "module")
	if err := copyModule(ctx, b.dir, moduleCopy, maxModuleBytes); err != nil {
		return nil, err
	}
	keyDir := filepath.Join(work, "key")
	keyFile, certFile, err := writeKeyFiles(keyDir, key)
	defer func() { _ = os.RemoveAll(keyDir) }() // also when the build fails: removed below on success, and checked
	if err != nil {
		return nil, err
	}
	env := storage.Env{"ANDROID_HOME": sdk.SDK.Dir, "ANDROID_NDK_HOME": sdk.SDK.NDK}
	apk := filepath.Join(work, "app.apk")
	var warnings []string
	if b.tool.glutter() {
		args := []string{"build", "-o=" + apk, "-abi=" + arch, "-app-id=" + b.app.ID, "-label=" + b.app.Name}
		icon, ok, err := launcherIcon(ctx, b.app, minIconSide)
		switch {
		case err != nil:
			a.log.Warn("the icons of an Android application cannot be read", "app", b.app.ID, "err", err)
			warnings = append(warnings, "The icons of "+safeValue(b.app.Name)+" cannot be read; the app gets glutter-android's own icon.")
		case !ok:
			warnings = append(warnings, safeValue(b.app.Name)+" has no square PNG icon of 48 pixels or more; the app gets glutter-android's own icon.")
		default:
			iconFile := filepath.Join(work, "icon.png")
			if err := os.WriteFile(iconFile, icon, 0o600); err != nil {
				return nil, errors.NewErr(TagAndroidIconWriteFailed, err).SetMetadata("path", iconFile)
			}
			args = append(args, "-icon="+iconFile)
		}
		args = append(args, "-key="+keyFile, "-cert="+certFile)
		for _, p := range b.app.AndroidPermissions {
			args = append(args, "-permission="+p)
		}
		if err := tool.RunTool(ctx, moduleCopy, b.tool.command, b.tool.version, env, append(args, rel), out); err != nil {
			return nil, err
		}
	} else {
		unsigned := filepath.Join(work, "unsigned.apk")
		args := []string{"build", "-target=android/" + arch, "-o=" + unsigned, rel}
		if err := tool.RunTool(ctx, moduleCopy, b.tool.command, b.tool.version, env, args, out); err != nil {
			return nil, err
		}
		if b.stage != nil {
			b.stage(Signing)
		}
		if err := sdk.Align(ctx, unsigned, apk, android.Output(out)); err != nil {
			return nil, err
		}
		if err := sdk.Sign(ctx, apk, keyFile, certFile, android.Output(out)); err != nil {
			return nil, err
		}
	}
	if err := os.RemoveAll(keyDir); err != nil {
		return nil, errors.NewErr(TagAndroidKeyRemoveFailed, err).SetMetadata("dir", keyDir)
	}
	if b.stage != nil && b.tool.glutter() {
		b.stage(Signing) // glutter-android signed it; Soft checks the signature
	}
	signer, err := sdk.Signer(ctx, apk, android.Output(out))
	if err != nil {
		return nil, err
	}
	if signer != key.Digest() {
		return nil, errors.New(TagAndroidSignatureWrong, "the APK is not signed with Soft's Android key", "signer", signer, "key", key.Digest())
	}
	return warnings, use(apk)
}

// writeKeyFiles writes the key (PKCS#8 DER) and its certificate (PEM) into dir, made with mode
// 0700, each file with mode 0600, and returns their paths.
func writeKeyFiles(dir string, key android.SigningKey) (keyFile, certFile string, err error) {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", "", errors.NewErr(TagAndroidKeyDirFailed, err).SetMetadata("dir", dir)
	}
	keyFile, certFile = filepath.Join(dir, "key.pk8"), filepath.Join(dir, "cert.pem")
	for path, data := range map[string][]byte{keyFile: key.KeyDER(), certFile: key.CertPEM()} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return "", "", errors.NewErr(TagAndroidKeyWriteFailed, err).SetMetadata("path", path)
		}
	}
	return keyFile, certFile, nil
}

// launcherIcon returns the application's largest square PNG of at least min pixels, checked; ok
// is false when it has none (docs/SPEC.md §21.4 step 5, §23.4 step 5).
func launcherIcon(ctx context.Context, app manifest.App, min int) (data []byte, ok bool, err error) {
	if len(app.Icons) == 0 {
		return nil, false, nil
	}
	set, err := icons.Load(ctx, app.Icons)
	if err != nil {
		return nil, false, err
	}
	var best *icons.File
	for i, f := range set.Files {
		if f.Kind == icons.PNG && f.Width == f.Height && f.Width >= min && (best == nil || f.Width > best.Width) {
			best = &set.Files[i]
		}
	}
	if best == nil {
		return nil, false, nil
	}
	return best.Data, true, nil
}

// copyModule copies the module's folder src into dst, for a build: folders and regular files
// only (a link is refused), max bytes at most, writable. The module cache's files are read-only.
func copyModule(ctx context.Context, src, dst string, max int64) error {
	var total int64
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.NewErr(TagAndroidModuleWalkFailed, err).SetMetadata("path", path)
		}
		if err := ctx.Err(); err != nil {
			return errors.NewErr(TagAndroidModuleCopyCancelled, err)
		}
		rel, _ := filepath.Rel(src, path) // path is under src: WalkDir gives no other
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		switch {
		case err != nil:
			return errors.NewErr(TagAndroidModuleInfoFailed, err).SetMetadata("path", path)
		case d.IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return errors.NewErr(TagAndroidModuleDirFailed, err).SetMetadata("dir", target)
			}
			return nil
		case !info.Mode().IsRegular():
			return errors.New(TagAndroidModuleLink, "the module holds a link or a special file, which a build does not copy", "path", rel)
		}
		total += info.Size()
		if total > max {
			return errors.New(TagAndroidModuleTooLarge, "the module is too large to be copied for a build", "max", max)
		}
		return copyFile(path, target, info.Mode().Perm()&0o111 != 0)
	})
}

// copyFile copies a regular file, writable, executable when it was.
func copyFile(src, dst string, executable bool) error {
	in, err := os.Open(src)
	if err != nil {
		return errors.NewErr(TagAndroidCopyOpenFailed, err).SetMetadata("path", src)
	}
	defer func() { _ = in.Close() }()
	mode := os.FileMode(0o644)
	if executable {
		mode = 0o755
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return errors.NewErr(TagAndroidCopyCreateFailed, err).SetMetadata("path", dst)
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return errors.NewErr(TagAndroidCopyWriteFailed, err).SetMetadata("path", dst)
	}
	return nil
}
