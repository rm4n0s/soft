package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/gotool"
	"github.com/rm4n0s/soft/internal/core/ios"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/storage"
)

// The Tags of an iOS build (docs/SPEC.md §23.1, §23.4).
const (
	TagIOSModuleReplaces     = "IOSModuleReplaces"
	TagIOSToolTooOld         = "IOSToolTooOld"
	TagIOSToolUnknown        = "IOSToolUnknown"
	TagIOSToolVersionInvalid = "IOSToolVersionInvalid"
	TagIOSWorkFailed         = "IOSWorkFailed"
	TagIOSModuleTooLarge     = "IOSModuleTooLarge"
	TagIOSModuleLink         = "IOSModuleLink"
	TagIOSIconWriteFailed    = "IOSIconWriteFailed"
	TagIOSBuildNoApp         = "IOSBuildNoApp"
	TagIOSBuildNoTeam        = "IOSBuildNoTeam"
)

// glutterModule is Glutter's module path.
const glutterModule = "github.com/rm4n0s/glutter"

// minIOSIconSide is the smallest square PNG given to glutter-ios as the app's icon.
const minIOSIconSide = 167

// iosTool is the version of glutter-ios that an application is built with (docs/SPEC.md §23.1).
type iosTool struct {
	version string
}

// String says the tool and its version, as the device's list keeps it.
func (t iosTool) String() string { return "glutter-ios " + t.version }

// chooseIOSTool chooses an application's iOS tool from its go.mod (docs/SPEC.md §23.1): a direct
// requirement of Glutter, at minGlutter or newer, means glutter-ios at that version. Nothing else
// is built for iOS (D51). A go.mod with a replace directive is refused.
func chooseIOSTool(mf gotool.ModFile) (iosTool, error) {
	if len(mf.Replace) > 0 {
		return iosTool{}, errors.New(TagIOSModuleReplaces, "the module's go.mod replaces a module, which go install refuses too",
			"module", mf.Module.Path, "replaces", mf.Replace[0].Old.Path)
	}
	for _, r := range mf.Require {
		if r.Path != glutterModule || r.Indirect {
			continue
		}
		if !validVersion(r.Version) {
			return iosTool{}, errors.New(TagIOSToolVersionInvalid, "the version of Glutter is not one Soft gives to go run", "version", r.Version)
		}
		if compareSemver(r.Version, minGlutter) < 0 {
			return iosTool{}, errors.New(TagIOSToolTooOld, "the application requires a Glutter older than Soft builds with",
				"version", r.Version, "minimum", minGlutter)
		}
		return iosTool{version: r.Version}, nil
	}
	return iosTool{}, errors.New(TagIOSToolUnknown, "the module does not require Glutter, and only Glutter applications are built for iOS",
		"module", mf.Module.Path)
}

// iosVersion is the version an app bundle is given (docs/SPEC.md §23.4 step 5): the module
// version's major.minor.patch, "1.4.2" of "v1.4.2-0.2026…"; "0.0.0" for a version without them.
func iosVersion(v string) string {
	m := validSemver.FindStringSubmatch(v)
	if m == nil || len(v) > 100 {
		return "0.0.0"
	}
	return m[1] + "." + m[2] + "." + m[3]
}

// bundleName is the file name of the app bundle that glutter-ios writes: the application's name
// with every character other than a letter, a digit, a space, ".", "_" or "-" made a "-", and
// no leading dot.
func bundleName(name string) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == ' ', r == '.', r == '_', r == '-':
			return r
		}
		return '-'
	}, name)
	safe = strings.TrimLeft(safe, ".")
	if safe == "" {
		safe = "App"
	}
	return safe + ".app"
}

// iosBuild is one build of an application for an iOS device or Simulator (docs/SPEC.md §23.4
// step 5).
type iosBuild struct {
	// module, dir and version are the module's path, the folder of its source and its version.
	module, dir, version string
	// app is the application; tool its glutter-ios.
	app  manifest.App
	tool iosTool
	// device is the device or Simulator; team the developer team of a device.
	device ios.Device
	team   string
	// stage reports the stages of the build; it may be nil.
	stage func(StageName)
}

// buildIOS builds the application into an app bundle for the device, in a work folder of its
// own (mode 0700) that holds a copy of the module and, for a device, the stub project and the
// profile (docs/SPEC.md §23.3), and gives the bundle and the profile (none for a Simulator) to
// use, which installs it. The work folder is removed when buildIOS ends, whatever happened. It
// returns the build's warnings.
func (a *App) buildIOS(ctx context.Context, tool GoTool, xc ios.Tool, b iosBuild, now time.Time,
	out gotool.Output, use func(app string, profile ios.Profile) error) ([]string, error) {
	rel, err := packageDir(b.module, b.app.Package)
	if err != nil {
		return nil, err
	}
	if !b.device.Simulator && !ios.ValidTeam(b.team) {
		return nil, errors.New(TagIOSBuildNoTeam, "a build for a device needs a developer team", "team", b.team)
	}
	work, err := os.MkdirTemp(a.dirs.State, "ios-build-")
	if err != nil {
		return nil, errors.NewErr(TagIOSWorkFailed, err).SetMetadata("dir", a.dirs.State)
	}
	defer func() {
		if err := os.RemoveAll(work); err != nil {
			a.log.Warn("the work folder of an iOS build could not be removed", "dir", work, "err", err)
		}
	}()
	moduleCopy := filepath.Join(work, "module")
	if err := iosCopyModule(ctx, b.dir, moduleCopy, maxModuleBytes); err != nil {
		return nil, err
	}
	var profile ios.Profile
	signing := []string{"-sim"}
	if !b.device.Simulator {
		if b.stage != nil {
			b.stage(Signing)
		}
		xc.WorkDir = work
		p, file, err := xc.Provision(ctx, work, b.team, b.app.ID, b.device.UDID, now, ios.Output(out))
		if err != nil {
			return nil, err
		}
		profile, signing = p, []string{"-team=" + b.team, "-profile=" + file}
	}
	if b.stage != nil {
		b.stage(Building)
	}
	bundle := filepath.Join(work, "app", bundleName(b.app.Name))
	// Each value comes after "=", so that none is read as a flag (docs/SPEC.md §17).
	args := []string{"build", "-o=" + bundle, "-id=" + b.app.ID, "-name=" + b.app.Name, "-version=" + iosVersion(b.version)}
	var warnings []string
	icon, ok, err := launcherIcon(ctx, b.app, minIOSIconSide)
	switch {
	case err != nil:
		a.log.Warn("the icons of an iOS application cannot be read", "app", b.app.ID, "err", err)
		warnings = append(warnings, "The icons of "+safeValue(b.app.Name)+" cannot be read; the app gets Glutter's own icon.")
	case !ok:
		warnings = append(warnings, safeValue(b.app.Name)+" has no square PNG icon of 167 pixels or more; the app gets Glutter's own icon.")
	default:
		iconFile := filepath.Join(work, "icon.png")
		if err := os.WriteFile(iconFile, icon, 0o600); err != nil {
			return nil, errors.NewErr(TagIOSIconWriteFailed, err).SetMetadata("path", iconFile)
		}
		args = append(args, "-icon="+iconFile)
	}
	args = append(append(args, signing...), rel)
	if err := tool.RunTool(ctx, moduleCopy, gotool.ToolGlutterIOS, b.tool.version, storage.Env{}, args, out); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(bundle); err != nil || !info.IsDir() {
		return nil, errors.New(TagIOSBuildNoApp, "glutter-ios ended without writing the app bundle", "app", bundle)
	}
	return warnings, use(bundle, profile)
}

// iosCopyModule copies the module's folder for an iOS build (copyModule), max bytes at most,
// with the iOS sentences of a module too large and of one with a link.
func iosCopyModule(ctx context.Context, src, dst string, max int64) error {
	err := copyModule(ctx, src, dst, max)
	if e, ok := errors.FromError(err); ok {
		switch e.Tag {
		case TagAndroidModuleTooLarge:
			return errors.New(TagIOSModuleTooLarge, "the module is too large to be copied for a build", "max", max)
		case TagAndroidModuleLink:
			return errors.New(TagIOSModuleLink, "the module holds a link or a special file, which a build does not copy", "path", e.Metadata["path"])
		}
	}
	return err
}
