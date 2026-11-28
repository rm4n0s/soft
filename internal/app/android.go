package app

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/android"
	"github.com/rm4n0s/soft/internal/core/keyring"
	"github.com/rm4n0s/soft/internal/core/manifest"
	"github.com/rm4n0s/soft/internal/core/pkgarg"
	"github.com/rm4n0s/soft/internal/core/storage"
	"github.com/rm4n0s/soft/internal/core/store"
)

// The Tags of the operations on a phone (docs/SPEC.md §21).
const (
	TagAndroidNoPhone           = "AndroidNoPhone"
	TagAndroidPhoneAmbiguous    = "AndroidPhoneAmbiguous"
	TagAndroidPhoneUnauthorized = "AndroidPhoneUnauthorized"
	TagAndroidPhoneOffline      = "AndroidPhoneOffline"
	TagAndroidPhoneNotConnected = "AndroidPhoneNotConnected"
	TagAndroidABIUnsupported    = "AndroidABIUnsupported"
	TagAndroidNotSupported      = "AndroidNotSupported"
	TagAndroidAppExists         = "AndroidAppExists"
	TagAndroidDeclined          = "AndroidDeclined"
	TagAndroidNotConfirmed      = "AndroidNotConfirmed"
	TagAndroidNoArguments       = "AndroidNoArguments"
	TagAndroidPatternRefused    = "AndroidPatternRefused"
	TagAndroidModuleUnknown     = "AndroidModuleUnknown"
	TagAndroidNothingToPick     = "AndroidNothingToPick"
	TagAndroidPickNeeded        = "AndroidPickNeeded"
	TagAndroidNothingPicked     = "AndroidNothingPicked"
	TagAndroidPickInvalid       = "AndroidPickInvalid"
	TagAndroidAppNotInList      = "AndroidAppNotInList"
	TagAndroidNameAmbiguous     = "AndroidNameAmbiguous"
	TagAndroidRemoveNoNames     = "AndroidRemoveNoNames"
	TagAndroidUpdateGone        = "AndroidUpdateGone"
	TagSigningKeyExists         = "SigningKeyExists"
	TagSigningKeyFileExists     = "SigningKeyFileExists"
	TagSigningKeyExportFailed   = "SigningKeyExportFailed"
	TagSigningKeyWriteFailed    = "SigningKeyWriteFailed"
	TagSigningKeyExportPath     = "SigningKeyExportPathInvalid"
	TagSigningKeyImportPath     = "SigningKeyImportPathInvalid"
)

// AndroidApp is an app that Soft installed on a phone, with what is known of it now.
type AndroidApp struct {
	store.AndroidApp
	// Missing says that the phone is connected and the app is no longer on it.
	Missing bool
}

// AndroidResult is what an install or an update did for one app of a phone.
type AndroidResult struct {
	// Name is the program's name; AppID its application ID; Label the name under its icon.
	Name, AppID, Label string
	// Before is the version installed before (empty when it was not); After the one installed
	// now (the same when nothing was built).
	Before, After string
	// Tool is the Android tool and version that built it.
	Tool string
	// Phone is the phone's model.
	Phone string
	// State is what the check of an update found; empty for an install.
	State State
	// Updated says that a new build is installed.
	Updated bool
	// Warnings say what was left out; they are safe to show.
	Warnings []string
	// Err is why the app of an update was not updated.
	Err error
}

// AndroidQuestion is what Soft says before it builds an app for a phone and installs it there
// (docs/SPEC.md §21.4 step 4).
type AndroidQuestion struct {
	// App and Version are the application's name and the version built.
	App, Version string
	// Tool, ToolModule and ToolVersion are the tool, the module it runs from and its version.
	Tool, ToolModule, ToolVersion string
	// Phone and Serial are the phone's model and serial.
	Phone, Serial string
	// Permissions are what the app asks for.
	Permissions []string
}

// AndroidConfirm asks the question and says whether the user said yes.
type AndroidConfirm func(ctx context.Context, q AndroidQuestion) (bool, error)

// AndroidQuestionWords says the question in one paragraph, every value made safe.
func AndroidQuestionWords(q AndroidQuestion) string {
	asks := "It asks for no permission."
	if len(q.Permissions) > 0 {
		asks = "It asks for: " + permissionsWords(q.Permissions) + "."
	}
	return "Soft will build " + safeValue(q.App) + " " + safeValue(q.Version) + " for Android with " + safeValue(q.Tool) + " " +
		safeValue(q.ToolVersion) + " (run with go run, from " + safeValue(q.ToolModule) + " at that version), sign it with your Android key and install it on " +
		safeValue(q.Phone) + " (" + safeValue(q.Serial) + "). " + asks
}

// AndroidInstallOptions are the choices of an install on a phone.
type AndroidInstallOptions struct {
	// Pick asks which applications of a module to install; nil cannot ask.
	Pick Pick
	// Confirm asks before each build; nil cannot ask, and the install fails with
	// AndroidNotConfirmed.
	Confirm AndroidConfirm
}

// findAndroidSDK finds the Android SDK and checks that it has the parts an operation needs.
func (a *App) findAndroidSDK(parts ...android.Part) (android.Tool, error) {
	dir, err := android.SDKDir(a.androidSDK, a.env)
	if err != nil {
		return android.Tool{}, err
	}
	sdk := android.Find(dir, a.env)
	if err := sdk.Check(parts...); err != nil {
		return android.Tool{}, err
	}
	return android.Tool{SDK: sdk, Runner: a.androidRunner, WorkDir: a.dirs.WorkDir()}, nil
}

// AndroidPhones lists the phones that adb sees (docs/SPEC.md §21.2).
func (a *App) AndroidPhones(ctx context.Context) ([]android.Phone, error) {
	sdk, err := a.findAndroidSDK(android.PartADB)
	if err != nil {
		return nil, err
	}
	return sdk.Phones(ctx, nil)
}

// choosePhone returns the phone an operation works on (docs/SPEC.md §21.2): the one of the
// serial device, or, without one, the only phone in state device.
func choosePhone(phones []android.Phone, device string) (android.Phone, error) {
	var p android.Phone
	if device != "" {
		i := slices.IndexFunc(phones, func(p android.Phone) bool { return p.Serial == device })
		if i < 0 {
			return android.Phone{}, errors.New(TagAndroidPhoneNotConnected, "the phone is not connected", "serial", device)
		}
		p = phones[i]
	} else {
		var usable []string
		for _, q := range phones {
			if q.State == android.StateDevice {
				usable = append(usable, q.Serial)
				p = q
			}
		}
		switch {
		case len(usable) > 1:
			return android.Phone{}, errors.New(TagAndroidPhoneAmbiguous, "several phones are connected; name one with --device", "serials", strings.Join(usable, ", "))
		case len(usable) == 0 && len(phones) == 0:
			return android.Phone{}, errors.New(TagAndroidNoPhone, "no phone is connected")
		case len(usable) == 0:
			p = phones[0]
		}
	}
	switch p.State {
	case android.StateUnauthorized:
		return android.Phone{}, errors.New(TagAndroidPhoneUnauthorized, "the phone has not allowed this computer to debug it", "serial", p.Serial)
	case android.StateOffline:
		return android.Phone{}, errors.New(TagAndroidPhoneOffline, "the phone is offline", "serial", p.Serial)
	}
	return p, nil
}

// phoneABI returns the ABI a build for the phone is for: arm64 before amd64 (docs/SPEC.md §21.4).
func phoneABI(p android.Phone) (string, error) {
	for _, abi := range []string{android.ABIArm64, android.ABIx8664} {
		if slices.Contains(p.ABIs, abi) {
			return abi, nil
		}
	}
	return "", errors.New(TagAndroidABIUnsupported, "the phone has no 64-bit ABI that the Android tools build for", "serial", p.Serial, "abis", strings.Join(p.ABIs, ", "))
}

// connectedPhone finds the SDK with the parts given and the phone an operation works on, which
// must be connected.
func (a *App) connectedPhone(ctx context.Context, device string, parts ...android.Part) (android.Tool, android.Phone, error) {
	sdk, err := a.findAndroidSDK(parts...)
	if err != nil {
		return android.Tool{}, android.Phone{}, err
	}
	phones, err := sdk.Phones(ctx, nil)
	if err != nil {
		return android.Tool{}, android.Phone{}, err
	}
	p, err := choosePhone(phones, device)
	if err != nil {
		return android.Tool{}, android.Phone{}, err
	}
	return sdk, p, nil
}

// listPhone returns the serial of the phone whose list an operation reads, and the apps on it
// when it is connected (nil when it is not). With a serial given no phone is needed: a phone that
// cannot be asked is taken for one that is not connected.
func (a *App) listPhone(ctx context.Context, device string) (string, map[string]bool, error) {
	sdk, p, err := a.connectedPhone(ctx, device, android.PartADB)
	if err != nil {
		if device != "" {
			a.log.Debug("the phone cannot be asked; its list is read without it", "serial", device, "err", err)
			return device, nil, nil
		}
		return "", nil, err
	}
	ids, err := sdk.Installed(ctx, p.Serial, nil)
	if err != nil {
		if device != "" {
			a.log.Warn("the apps of the phone cannot be listed", "serial", device, "err", err)
			return device, nil, nil
		}
		return "", nil, err
	}
	return p.Serial, ids, nil
}

// AndroidApps returns the list of a phone: the apps Soft installed there, by name (docs/SPEC.md
// §21.5). With the phone connected, an app that is no longer on it is Missing.
func (a *App) AndroidApps(ctx context.Context, device string) ([]AndroidApp, error) {
	serial, ids, err := a.listPhone(ctx, device)
	if err != nil {
		return nil, err
	}
	apps, err := a.store.AndroidApps(ctx, serial)
	if err != nil {
		return nil, err
	}
	out := make([]AndroidApp, len(apps))
	for i, app := range apps {
		out[i] = AndroidApp{AndroidApp: app, Missing: ids != nil && !ids[app.AppID]}
	}
	return out, nil
}

// findApps returns the apps of a phone's list with the given names (a program's name, or an
// application ID when two apps share a name), or every app when no name is given.
func findApps(apps []store.AndroidApp, names []string) ([]store.AndroidApp, error) {
	if len(names) == 0 {
		return apps, nil
	}
	var out []store.AndroidApp
	for _, name := range names {
		var byName []store.AndroidApp
		for _, app := range apps {
			if app.Name == name {
				byName = append(byName, app)
			}
		}
		switch {
		case len(byName) > 1:
			ids := make([]string, len(byName))
			for i, app := range byName {
				ids[i] = app.AppID
			}
			return nil, errors.New(TagAndroidNameAmbiguous, "two apps of the phone have that name; name one by its ID", "name", name, "ids", strings.Join(ids, ", "))
		case len(byName) == 0:
			i := slices.IndexFunc(apps, func(app store.AndroidApp) bool { return app.AppID == name })
			if i < 0 {
				return nil, errors.New(TagAndroidAppNotInList, "Soft installed no app of that name on the phone", "name", name)
			}
			byName = apps[i : i+1]
		}
		if !slices.ContainsFunc(out, func(app store.AndroidApp) bool { return app.AppID == byName[0].AppID }) {
			out = append(out, byName[0])
		}
	}
	return out, nil
}

// androidTarget is an application of a module version to build for a phone.
type androidTarget struct {
	// module, version and query are the module, its version and the query to remember.
	module, version, query string
	// dir is the module's source; app the application.
	dir string
	app manifest.App
}

// androidChoices are the applications of a module for android, as the picker lists them.
func (a *App) androidChoices(ctx context.Context, apps []manifest.App) []Choice {
	var choices []Choice
	for _, app := range apps {
		if app.RunsOn(manifest.PlatformAndroid) {
			choices = append(choices, Choice{Package: app.Package, Program: pkgarg.ProgramName(app.Package), App: app.Name,
				ID: app.ID, Comment: app.Comment, Icon: a.choiceIcon(ctx, app)})
		}
	}
	return choices
}

// resolveModule finds the module of a package and the version a query of it means now: the
// package's path when it is a module, else the longest of its parents that is.
func resolveModule(ctx context.Context, tool GoTool, pkg, query string) (string, string, error) {
	for p := pkg; strings.Contains(p, "/"); p = path.Dir(p) {
		if v, err := tool.Resolve(ctx, p, query, nil); err == nil {
			return p, v.Version, nil
		}
	}
	return "", "", errors.New(TagAndroidModuleUnknown, "the Go command knows no module of that package at that version", "package", pkg, "query", query)
}

// androidTargets turns the arguments into the applications to build: a module's applications
// for android are picked from, a package must be one of them (docs/SPEC.md §21.4 steps 1 and 2).
func (a *App) androidTargets(ctx context.Context, tool GoTool, args []pkgarg.Arg, pick Pick, progress Progress) ([]androidTarget, error) {
	var out []androidTarget
	for _, arg := range args {
		if arg.IsPattern() {
			return nil, errors.New(TagAndroidPatternRefused, "a pattern names no application; name a module or an application's package", "arg", arg.String())
		}
		progress.emit(Stage{Subject: arg.String(), Stage: Resolving})
		module, version, err := resolveModule(ctx, tool, arg.Package, arg.Query)
		if err != nil {
			return nil, err
		}
		dir, err := tool.Download(ctx, module, version, progress.output(arg.String()))
		if err != nil {
			return nil, err
		}
		apps, _, _, err := manifest.Read(ctx, dir, module)
		if err != nil {
			return nil, err
		}
		packages := []string{arg.Package}
		if arg.Package == module {
			if packages, err = a.pickAndroid(ctx, module, version, a.androidChoices(ctx, apps), pick); err != nil {
				return nil, err
			}
		}
		for _, pkg := range packages {
			i := slices.IndexFunc(apps, func(app manifest.App) bool { return app.Package == pkg && app.RunsOn(manifest.PlatformAndroid) })
			if i < 0 {
				return nil, errors.New(TagAndroidNotSupported, "the module's soft.toml has no application for android of that package", "package", pkg)
			}
			out = append(out, androidTarget{module: module, version: version, query: arg.Query, dir: dir, app: apps[i]})
		}
	}
	return out, nil
}

// pickAndroid returns the packages of a module's applications for android to install: the only
// one, or those pick chose.
func (a *App) pickAndroid(ctx context.Context, module, version string, choices []Choice, pick Pick) ([]string, error) {
	switch {
	case len(choices) == 0:
		return nil, errors.New(TagAndroidNothingToPick, "the module has no application for android", "module", module, "version", version)
	case len(choices) == 1:
		return []string{choices[0].Package}, nil
	case pick == nil:
		names := make([]string, len(choices))
		for i, c := range choices {
			names[i] = c.Program
		}
		return nil, errors.New(TagAndroidPickNeeded, "the module has several applications for android and nothing can ask which", "module", module, "choices", strings.Join(names, ", "))
	}
	packages, err := pick(ctx, PickQuestion{Module: module, Version: version, Choices: choices})
	if err != nil {
		return nil, err
	}
	if len(packages) == 0 {
		return nil, errors.New(TagAndroidNothingPicked, "no application was picked", "module", module)
	}
	for _, p := range packages {
		if !slices.ContainsFunc(choices, func(c Choice) bool { return c.Package == p }) {
			return nil, errors.New(TagAndroidPickInvalid, "an application was picked that the module does not have for android", "module", module, "package", p)
		}
	}
	return packages, nil
}

// signingKey returns the Android signing key from the keyring, making it the first time; made
// says that it was just made (docs/SPEC.md §21.3).
func (a *App) signingKey(ctx context.Context) (key android.SigningKey, made bool, err error) {
	stored, err := a.signingKeyring.Status(ctx)
	if err != nil {
		return android.SigningKey{}, false, err
	}
	if stored {
		text, err := a.signingKeyring.Get(ctx)
		if err != nil {
			return android.SigningKey{}, false, err
		}
		key, err := android.ParseSigningKey(text)
		return key, false, err
	}
	if key, err = android.NewSigningKey(a.now()); err != nil {
		return android.SigningKey{}, false, err
	}
	if err := a.signingKeyring.Set(ctx, key.PEM()); err != nil {
		return android.SigningKey{}, false, err
	}
	a.log.Info("an Android signing key was made and stored in the keyring")
	return key, true, nil
}

// keyMadeWarning is the warning of an install that made the signing key.
const keyMadeWarning = "Soft made your Android signing key and stored it in the keyring. Back it up with: soft android key export <file>. Without it, the apps cannot be updated."

// androidRun is what the installs of one operation on a phone share.
type androidRun struct {
	tool    GoTool
	sdk     android.Tool
	phone   android.Phone
	abi     string
	confirm AndroidConfirm
	// installed are the application IDs on the phone.
	installed map[string]bool
	// key is the signing key once an install needed it.
	key     *android.SigningKey
	keyMade bool
}

// installTarget builds an application for the phone and installs it there, in the order of
// docs/SPEC.md §21.4 steps 2 to 7. old is its row of the phone's list when it has one.
func (a *App) installTarget(ctx context.Context, r *androidRun, t androidTarget, old *store.AndroidApp, progress Progress) (AndroidResult, error) {
	subject := pkgarg.ProgramName(t.app.Package)
	out := progress.output(subject)
	res := AndroidResult{Name: subject, AppID: t.app.ID, Label: t.app.Name, After: t.version, Phone: r.phone.Model}
	if old != nil {
		res.Before = old.Version
	}
	progress.emit(Stage{Subject: subject, Stage: Reading})
	prep, err := a.prepareAndroid(ctx, r.tool, t.dir, t.module, t.app, r.abi, out)
	if err != nil {
		return res, err
	}
	res.Tool, res.Warnings = prep.tool.String(), prep.warnings
	if r.installed[t.app.ID] && old == nil {
		return res, errors.New(TagAndroidAppExists, "an app of that ID that Soft did not install is on the phone", "id", t.app.ID, "serial", r.phone.Serial)
	}
	if r.confirm == nil {
		return res, errors.New(TagAndroidNotConfirmed, "nothing can ask before the build; answer with --yes", "app", t.app.Name)
	}
	ok, err := r.confirm(ctx, AndroidQuestion{App: t.app.Name, Version: t.version, Tool: prep.tool.name, ToolModule: prep.tool.module,
		ToolVersion: prep.tool.version, Phone: r.phone.Model, Serial: r.phone.Serial, Permissions: prep.permissions})
	if err != nil {
		return res, err
	}
	if !ok {
		return res, errors.New(TagAndroidDeclined, "the user said no; nothing was built", "app", t.app.Name)
	}
	l, err := a.lock(ctx)
	if err != nil {
		return res, err
	}
	defer a.unlock(l)
	if r.key == nil {
		key, made, err := a.signingKey(ctx)
		if err != nil {
			return res, err
		}
		r.key, r.keyMade = &key, made
		if made {
			res.Warnings = append(res.Warnings, keyMadeWarning)
		}
	}
	progress.emit(Stage{Subject: subject, Stage: Building})
	b := androidBuild{module: t.module, dir: t.dir, app: t.app, tool: prep.tool, abi: r.abi,
		stage: func(s StageName) { progress.emit(Stage{Subject: subject, Stage: s}) }}
	warnings, err := a.buildAPK(ctx, r.tool, r.sdk, b, *r.key, out, func(apk string) error {
		progress.emit(Stage{Subject: subject, Stage: Installing})
		return r.sdk.Install(ctx, r.phone.Serial, apk, android.Output(out))
	})
	res.Warnings = append(res.Warnings, warnings...)
	if err != nil {
		return res, err
	}
	now := a.now().UTC()
	row := store.AndroidApp{Device: r.phone.Serial, AppID: t.app.ID, Name: subject, Label: t.app.Name, Model: r.phone.Model,
		Package: t.app.Package, Module: t.module, Version: t.version, Query: t.query, Toolchain: "", Tool: prep.tool.String(),
		InstalledAt: now, UpdatedAt: now, CheckedAt: now}
	if old != nil {
		row.InstalledAt = old.InstalledAt
	}
	if env, err := r.tool.Env(ctx); err == nil {
		row.Toolchain = env.GOVERSION
	}
	if err := a.store.PutAndroidApp(ctx, row); err != nil {
		return res, err
	}
	r.installed[t.app.ID] = true
	res.Updated = true
	a.log.Info("installed on a phone", "app", t.app.ID, "version", t.version, "serial", r.phone.Serial, "tool", prep.tool.String())
	return res, nil
}

// startRun finds the SDK, the phone and its ABI, the Go command and the apps on the phone, for
// an install or an update.
func (a *App) startRun(ctx context.Context, device string, confirm AndroidConfirm) (*androidRun, error) {
	sdk, phone, err := a.connectedPhone(ctx, device, android.PartADB, android.PartBuildTools, android.PartNDK, android.PartJava)
	if err != nil {
		return nil, err
	}
	abi, err := phoneABI(phone)
	if err != nil {
		return nil, err
	}
	tool, err := a.goTool(ctx)
	if err != nil {
		return nil, err
	}
	installed, err := sdk.Installed(ctx, phone.Serial, nil)
	if err != nil {
		return nil, err
	}
	return &androidRun{tool: tool, sdk: sdk, phone: phone, abi: abi, confirm: confirm, installed: installed}, nil
}

// AndroidInstall builds applications for a phone and installs them there (docs/SPEC.md §21.4).
// Every argument is checked first; a failing application does not stop the others.
func (a *App) AndroidInstall(ctx context.Context, device string, args []string, opts AndroidInstallOptions, progress Progress) ([]AndroidResult, error) {
	if len(args) == 0 {
		return nil, errors.New(TagAndroidNoArguments, "name at least one application to install on the phone")
	}
	parsed := make([]pkgarg.Arg, 0, len(args))
	for _, s := range args {
		arg, err := pkgarg.Parse(s)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, arg)
	}
	r, err := a.startRun(ctx, device, opts.Confirm)
	if err != nil {
		return nil, err
	}
	targets, err := a.androidTargets(ctx, r.tool, parsed, opts.Pick, progress)
	if err != nil {
		return nil, err
	}
	list, err := a.store.AndroidApps(ctx, r.phone.Serial)
	if err != nil {
		return nil, err
	}
	var results []AndroidResult
	var errs []error
	for _, t := range targets {
		var old *store.AndroidApp
		if i := slices.IndexFunc(list, func(app store.AndroidApp) bool { return app.AppID == t.app.ID }); i >= 0 {
			old = &list[i]
		}
		res, err := a.installTarget(ctx, r, t, old, progress)
		results = append(results, res)
		if err != nil {
			a.failed(progress, res.Name, "an install on a phone failed", err)
			errs = append(errs, err)
			continue
		}
		progress.emit(Stage{Subject: res.Name, Stage: Done})
	}
	return results, joinErrors(errs)
}

// failed reports and logs the failure of a subject of an operation.
func (a *App) failed(progress Progress, subject, what string, err error) {
	progress.emit(Stage{Subject: subject, Stage: Failed})
	a.log.Error(what, "subject", subject, "err", err)
}

// AndroidCheck looks for updates of the apps of a phone's list with the given names, or of every
// app (docs/SPEC.md §21.5), asking the Go command as Check does; no phone is needed. It records
// what it found for that phone.
func (a *App) AndroidCheck(ctx context.Context, device string, names []string, progress Progress) ([]CheckResult, error) {
	serial, ids, err := a.listPhone(ctx, device)
	if err != nil {
		return nil, err
	}
	list, err := a.store.AndroidApps(ctx, serial)
	if err != nil {
		return nil, err
	}
	apps, err := findApps(list, names)
	if err != nil {
		return nil, err
	}
	return a.androidCheck(ctx, serial, apps, ids, progress)
}

// androidCheck is AndroidCheck over apps already chosen; ids are the apps on the phone, nil when
// it is not connected.
func (a *App) androidCheck(ctx context.Context, serial string, apps []store.AndroidApp, ids map[string]bool, progress Progress) ([]CheckResult, error) {
	results := make([]CheckResult, len(apps))
	asks := map[string]*question{}
	var order []*question
	for i, app := range apps {
		results[i] = CheckResult{Name: app.Name, Installed: app.Version}
		if pkgarg.IsPinned(app.Query) {
			continue
		}
		key := app.Module + "@" + app.Query
		if asks[key] == nil {
			asks[key] = &question{module: app.Module, query: app.Query, subject: app.Name}
			order = append(order, asks[key])
		}
	}
	if len(order) > 0 {
		tool, err := a.goTool(ctx)
		if err != nil {
			return nil, err
		}
		a.ask(ctx, tool, order, progress)
	}
	now := a.now().UTC()
	var errs []error
	for i, app := range apps {
		r := &results[i]
		missing := ids != nil && !ids[app.AppID]
		if pkgarg.IsPinned(app.Query) {
			r.Available, r.State = app.Version, Pinned
			if missing {
				r.State = Missing
			}
			continue
		}
		q := asks[app.Module+"@"+app.Query]
		if q.err != nil {
			r.State, r.Err = CheckFailed, q.err
			errs = append(errs, q.err)
			continue
		}
		r.Available = q.answer.Version
		switch {
		case missing:
			r.State = Missing
		case r.Available == app.Version:
			r.State = UpToDate
		default:
			r.State = Outdated
		}
		found := ""
		if r.Available != app.Version {
			found = r.Available
		}
		if err := a.store.SetAndroidChecked(ctx, serial, app.AppID, found, now); err != nil {
			r.State, r.Err = CheckFailed, err
			errs = append(errs, err)
		}
	}
	return results, joinErrors(errs)
}

// AndroidUpdate checks the apps of a phone's list with the given names, or every app, and
// installs on the phone what the check found outdated or missing, as AndroidInstall does with
// the query kept; the question is asked again (docs/SPEC.md §21.5). An app that fails does not
// stop the others.
func (a *App) AndroidUpdate(ctx context.Context, device string, names []string, confirm AndroidConfirm, progress Progress) ([]AndroidResult, error) {
	r, err := a.startRun(ctx, device, confirm)
	if err != nil {
		return nil, err
	}
	list, err := a.store.AndroidApps(ctx, r.phone.Serial)
	if err != nil {
		return nil, err
	}
	apps, err := findApps(list, names)
	if err != nil {
		return nil, err
	}
	checks, err := a.androidCheck(ctx, r.phone.Serial, apps, r.installed, progress)
	if err != nil && checks == nil {
		return nil, err
	}
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	results := make([]AndroidResult, 0, len(apps))
	for i, app := range apps {
		c := checks[i]
		res := AndroidResult{Name: app.Name, AppID: app.AppID, Label: app.Label, Before: app.Version, After: app.Version, Tool: app.Tool,
			Phone: r.phone.Model, State: c.State, Err: c.Err}
		if c.State != Outdated && c.State != Missing {
			results = append(results, res)
			continue
		}
		res, updateErr := a.updateApp(ctx, r, app, c, progress)
		if updateErr != nil {
			a.failed(progress, app.Name, "an update on a phone failed", updateErr)
			res.Err = updateErr
			errs = append(errs, updateErr)
		} else {
			progress.emit(Stage{Subject: app.Name, Stage: Done})
		}
		results = append(results, res)
	}
	return results, joinErrors(errs)
}

// updateApp installs the version a check found of an app of the phone's list.
func (a *App) updateApp(ctx context.Context, r *androidRun, app store.AndroidApp, c CheckResult, progress Progress) (AndroidResult, error) {
	res := AndroidResult{Name: app.Name, AppID: app.AppID, Label: app.Label, Before: app.Version, After: app.Version, Tool: app.Tool,
		Phone: r.phone.Model, State: c.State}
	dir, err := r.tool.Download(ctx, app.Module, c.Available, progress.output(app.Name))
	if err != nil {
		return res, err
	}
	apps, _, _, err := manifest.Read(ctx, dir, app.Module)
	if err != nil {
		return res, err
	}
	i := slices.IndexFunc(apps, func(m manifest.App) bool { return m.Package == app.Package && m.RunsOn(manifest.PlatformAndroid) })
	if i < 0 || apps[i].ID != app.AppID {
		return res, errors.New(TagAndroidUpdateGone, "the new version has no application for android of that package and ID", "package", app.Package, "id", app.AppID, "version", c.Available)
	}
	done, err := a.installTarget(ctx, r, androidTarget{module: app.Module, version: c.Available, query: app.Query, dir: dir, app: apps[i]}, &app, progress)
	done.State, done.Before = c.State, app.Version
	return done, err
}

// AndroidRemove uninstalls apps of the phone's list from the phone and takes them off the list
// (docs/SPEC.md §21.5). Every name must be in the list before anything is removed; an app that is
// already gone from the phone is only taken off the list.
func (a *App) AndroidRemove(ctx context.Context, device string, names []string, progress Progress) ([]string, error) {
	if len(names) == 0 {
		return nil, errors.New(TagAndroidRemoveNoNames, "name at least one app to remove from the phone")
	}
	sdk, phone, err := a.connectedPhone(ctx, device, android.PartADB)
	if err != nil {
		return nil, err
	}
	list, err := a.store.AndroidApps(ctx, phone.Serial)
	if err != nil {
		return nil, err
	}
	apps, err := findApps(list, names)
	if err != nil {
		return nil, err
	}
	l, err := a.lock(ctx)
	if err != nil {
		return nil, err
	}
	defer a.unlock(l)
	installed, err := sdk.Installed(ctx, phone.Serial, nil)
	if err != nil {
		return nil, err
	}
	var removed []string
	var errs []error
	for _, app := range apps {
		progress.emit(Stage{Subject: app.Name, Stage: Removing})
		err := error(nil)
		if installed[app.AppID] {
			err = sdk.Uninstall(ctx, phone.Serial, app.AppID, android.Output(progress.output(app.Name)))
		}
		if err == nil {
			err = a.store.RemoveAndroidApp(ctx, phone.Serial, app.AppID)
		}
		if err != nil {
			a.failed(progress, app.Name, "a remove from a phone failed", err)
			errs = append(errs, err)
			continue
		}
		progress.emit(Stage{Subject: app.Name, Stage: Done})
		a.log.Info("removed from a phone", "app", app.AppID, "serial", phone.Serial)
		removed = append(removed, app.Name)
	}
	return removed, joinErrors(errs)
}

// AndroidOpen starts an app of the phone's list on the phone, as its icon does (docs/SPEC.md
// §12.7, §21.5).
func (a *App) AndroidOpen(ctx context.Context, device, name string) error {
	sdk, phone, err := a.connectedPhone(ctx, device, android.PartADB)
	if err != nil {
		return err
	}
	list, err := a.store.AndroidApps(ctx, phone.Serial)
	if err != nil {
		return err
	}
	apps, err := findApps(list, []string{name})
	if err != nil {
		return err
	}
	if err := sdk.Launch(ctx, phone.Serial, apps[0].AppID, nil); err != nil {
		return err
	}
	a.log.Info("opened on a phone", "app", apps[0].AppID, "serial", phone.Serial)
	return nil
}

// SigningKeyStatus says whether the Android signing key is in the keyring, without reading it.
func (a *App) SigningKeyStatus(ctx context.Context) (bool, error) {
	return a.signingKeyring.Status(ctx)
}

// ExportSigningKey writes the Android signing key, as PEM, to a new file at path (mode 0600); a
// file that is there is not written over (docs/SPEC.md §21.3).
func (a *App) ExportSigningKey(ctx context.Context, path string) error {
	if !filepath.IsAbs(path) {
		return errors.New(TagSigningKeyExportPath, "the file of the key must be an absolute path", "path", path)
	}
	text, err := a.signingKeyring.Get(ctx)
	if err != nil {
		return err
	}
	key, err := android.ParseSigningKey(text)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return errors.New(TagSigningKeyFileExists, "a file is there already; Soft does not write over it", "path", path)
	}
	if err != nil {
		return errors.NewErr(TagSigningKeyExportFailed, err).SetMetadata("path", path)
	}
	_, err = f.WriteString(key.PEM())
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return errors.NewErr(TagSigningKeyWriteFailed, err).SetMetadata("path", path)
	}
	a.log.Info("the Android signing key was exported", "path", path)
	return nil
}

// ImportSigningKey stores the signing key of the PEM file at path in the keyring. A stored key is
// replaced only with replace: the apps signed with it can then only be removed and installed
// again (docs/SPEC.md §21.3).
func (a *App) ImportSigningKey(ctx context.Context, path string, replace bool) error {
	if !filepath.IsAbs(path) {
		return errors.New(TagSigningKeyImportPath, "the file of the key must be an absolute path", "path", path)
	}
	data, err := storage.ReadFile(ctx, path, keyring.MaxPEMBytes)
	if err != nil {
		return err
	}
	key, err := android.ParseSigningKey(string(data))
	if err != nil {
		return err
	}
	stored, err := a.signingKeyring.Status(ctx)
	if err != nil {
		return err
	}
	if stored && !replace {
		return errors.New(TagSigningKeyExists, "a signing key is stored; replacing it needs --replace")
	}
	if err := a.signingKeyring.Set(ctx, key.PEM()); err != nil {
		return err
	}
	a.log.Info("an Android signing key was imported", "path", path, "replaced", stored)
	return nil
}
