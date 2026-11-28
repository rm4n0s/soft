// Package storage is where Soft keeps its files: it resolves the state, data and programs
// folders, writes files atomically, reads them with a size limit, and holds the lock that keeps
// two operations from changing the same folders at once (docs/SPEC.md §5).
package storage

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rm4n0s/errors"
)

// The Tags of this package's errors.
const (
	TagDirNotAbsolute     = "StorageDirNotAbsolute"
	TagHomeUnknown        = "StorageHomeUnknown"
	TagEnsureCancelled    = "StorageEnsureCancelled"
	TagDirCreateFailed    = "StorageDirCreateFailed"
	TagWriteCancelled     = "StorageWriteCancelled"
	TagWriteCreateFailed  = "StorageWriteCreateFailed"
	TagWriteFailed        = "StorageWriteFailed"
	TagWriteChmodFailed   = "StorageWriteChmodFailed"
	TagWriteSyncFailed    = "StorageWriteSyncFailed"
	TagWriteCloseFailed   = "StorageWriteCloseFailed"
	TagWriteRenameFailed  = "StorageWriteRenameFailed"
	TagWriteDirSyncFailed = "StorageWriteDirSyncFailed"
	TagReadCancelled      = "StorageReadCancelled"
	TagFileNotExist       = "StorageFileNotExist"
	TagFileOpenFailed     = "StorageFileOpenFailed"
	TagFileReadFailed     = "StorageFileReadFailed"
	TagFileTooLarge       = "FileTooLarge"
	TagLockCancelled      = "StorageLockCancelled"
	TagLockOpenFailed     = "StorageLockOpenFailed"
	TagLockFailed         = "StorageLockFailed"
	TagLockWriteFailed    = "StorageLockWriteFailed"
	TagLockReleaseFailed  = "StorageLockReleaseFailed"
	TagLockCloseFailed    = "StorageLockCloseFailed"
	TagLocked             = "Locked"
)

// ErrNotExist matches, with errors.Is, the error ReadFile returns for a file that does not exist.
var ErrNotExist = &errors.Error{Tag: TagFileNotExist}

// ErrLocked matches, with errors.Is, the error Acquire returns when another operation of Soft
// holds the lock.
var ErrLocked = &errors.Error{Tag: TagLocked}

// The names of the environment variables that replace the folders and the Go command
// (docs/SPEC.md §5.1).
const (
	EnvStateDir = "SOFT_STATE_DIR"
	EnvDataDir  = "SOFT_DATA_DIR"
	EnvBinDir   = "SOFT_BIN_DIR"
	EnvGo       = "SOFT_GO"
	// EnvAndroidSDK is the folder of the Android SDK (docs/SPEC.md §5.1).
	EnvAndroidSDK = "SOFT_ANDROID_SDK"
)

// Env is an environment: the value of each variable by its name. Soft's packages read the
// environment they are given, never the process's own, so that tests give their own.
type Env map[string]string

// EnvFromList makes an Env from "NAME=value" entries, as os.Environ gives them. A later entry
// of a name replaces an earlier one; an entry without "=" is left out.
func EnvFromList(entries []string) Env {
	env := make(Env, len(entries))
	for _, entry := range entries {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || name == "" {
			continue
		}
		env[name] = value
	}
	return env
}

// List returns the environment as sorted "NAME=value" entries, for a process to start with.
func (e Env) List() []string {
	entries := make([]string, 0, len(e))
	for name, value := range e {
		entries = append(entries, name+"="+value)
	}
	sort.Strings(entries)
	return entries
}

// With returns a copy of the environment with the given variables set.
func (e Env) With(vars Env) Env {
	out := make(Env, len(e)+len(vars))
	for name, value := range e {
		out[name] = value
	}
	for name, value := range vars {
		out[name] = value
	}
	return out
}

// Dirs are the folders Soft uses.
type Dirs struct {
	// State holds the database, the log and the lock.
	State string
	// Data is the user's data folder: menu entries and icons go below it.
	Data string
	// Bin is the programs folder. It is empty when neither a flag nor SOFT_BIN_DIR gave it:
	// the Go command then says where it is (docs/SPEC.md §5.1).
	Bin string
	// Autostart is the folder of the entries the desktop starts at login.
	Autostart string
	// Runtime holds the socket of a running gsoft.
	Runtime string
	// Applications is the folder of the app bundles on macOS (~/Applications); empty on Linux,
	// where the menu entries are in the data folder. ApplicationsDir says which folder is used.
	Applications string
}

// Options are the folders given on the command line; an empty one is not given.
type Options struct {
	// StateDir is --state-dir. It must be an absolute path.
	StateDir string
	// DataDir is --data-dir. It must be an absolute path.
	DataDir string
	// BinDir is --bin-dir. It must be an absolute path.
	BinDir string
}

// Resolve decides the folders by docs/SPEC.md §5.1: a folder of the options wins over its SOFT_
// variable, which wins over the platform's own place. It creates nothing.
func Resolve(opts Options, env Env) (Dirs, error) {
	state, data, bin := opts.StateDir, opts.DataDir, opts.BinDir
	if state == "" {
		state = env[EnvStateDir]
	}
	if data == "" {
		data = env[EnvDataDir]
	}
	if bin == "" {
		bin = env[EnvBinDir]
	}
	for _, dir := range []string{state, data, bin} {
		if dir != "" && !filepath.IsAbs(dir) {
			return Dirs{}, errors.New(TagDirNotAbsolute, "a folder given by a flag or a SOFT_ variable must be an absolute path", "dir", dir)
		}
	}
	state, data = platformDirs(state, data, env)
	if state == "" || data == "" {
		return Dirs{}, errors.New(TagHomeUnknown, "HOME is not set, so Soft does not know where to keep its files; use --state-dir and --data-dir")
	}
	state = filepath.Clean(state)
	autostart, runtime, applications := otherDirs(state, env)
	return Dirs{State: state, Data: filepath.Clean(data), Bin: cleanOrEmpty(bin), Autostart: autostart, Runtime: runtime,
		Applications: applications}, nil
}

// cleanOrEmpty cleans a path, keeping an empty one empty.
func cleanOrEmpty(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Clean(path)
}

// DatabaseFile is the database: the installed programs and the settings (docs/SPEC.md §11).
func (d Dirs) DatabaseFile() string { return filepath.Join(d.State, "soft.db") }

// LogFile is the log.
func (d Dirs) LogFile() string { return filepath.Join(d.State, "soft.log") }

// LockFile is the file of the lock.
func (d Dirs) LockFile() string { return filepath.Join(d.State, "lock") }

// WorkDir is the empty folder in which the Go command is run.
func (d Dirs) WorkDir() string { return filepath.Join(d.State, "work") }

// ApplicationsDir is the folder of the menu entries: <data>/applications on Linux, the
// applications' folder (~/Applications) on macOS.
func (d Dirs) ApplicationsDir() string { return applicationsDir(d) }

// IconThemeDir is the folder of the hicolor icon theme.
func (d Dirs) IconThemeDir() string { return filepath.Join(d.Data, "icons", "hicolor") }

// OwnIconsDir is the folder of the icons that the icon theme has no folder for.
func (d Dirs) OwnIconsDir() string { return filepath.Join(d.Data, "soft", "icons") }

// InstanceSocket is the socket of the one gsoft of these folders (docs/SPEC.md §16.3).
func (d Dirs) InstanceSocket() string { return filepath.Join(d.Runtime, "gsoft.sock") }

// Ensure creates the state folder and the work folder in it when they do not exist, with mode
// 0700. The other folders are made when something is written into them.
func (d Dirs) Ensure(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return errors.NewErr(TagEnsureCancelled, err)
	}
	for _, dir := range []string{d.State, d.WorkDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return errors.NewErr(TagDirCreateFailed, err).SetMetadata("dir", dir)
		}
	}
	return nil
}

// atomicFS is the part of the file system WriteFileAtomic uses, so that tests can make each step
// fail.
type atomicFS interface {
	// CreateTemp creates a new file in dir with mode 0600, as os.CreateTemp does.
	CreateTemp(dir, pattern string) (tempFile, error)
	// Rename moves a file over another, as os.Rename does.
	Rename(from, to string) error
	// Remove deletes a file.
	Remove(name string) error
	// SyncDir makes a folder's entries durable.
	SyncDir(dir string) error
}

// tempFile is the part of *os.File WriteFileAtomic uses.
type tempFile interface {
	io.Writer
	Chmod(mode os.FileMode) error
	Sync() error
	Close() error
	Name() string
}

// osFS is the real file system.
type osFS struct{}

func (osFS) CreateTemp(dir, pattern string) (tempFile, error) { return os.CreateTemp(dir, pattern) }
func (osFS) Rename(from, to string) error                     { return os.Rename(from, to) }
func (osFS) Remove(name string) error                         { return os.Remove(name) }
func (osFS) SyncDir(dir string) error                         { return syncDir(dir) }

// WriteFileAtomic replaces the file at path with data so that a reader, or a crash, sees the old
// content or the new, never a part: it writes a temporary file in the same folder, gives it the
// mode, makes it durable, and renames it over path (docs/SPEC.md §5.3). When it fails, the old
// file is untouched and the temporary file is removed.
func WriteFileAtomic(ctx context.Context, path string, data []byte, mode os.FileMode) error {
	return writeFileAtomic(ctx, osFS{}, path, data, mode)
}

// writeFileAtomic is WriteFileAtomic over a given file system.
func writeFileAtomic(ctx context.Context, fsys atomicFS, path string, data []byte, mode os.FileMode) error {
	if err := ctx.Err(); err != nil {
		return errors.NewErr(TagWriteCancelled, err).SetMetadata("path", path)
	}
	dir := filepath.Dir(path)
	tmp, err := fsys.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return errors.NewErr(TagWriteCreateFailed, err).SetMetadata("path", path)
	}
	// From here on, a failure removes the temporary file. The removal is best effort: its own
	// failure would hide the error that matters, and leaves only a hidden temporary file.
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = fsys.Remove(tmp.Name())
		return errors.NewErr(TagWriteFailed, err).SetMetadata("path", path)
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		_ = fsys.Remove(tmp.Name())
		return errors.NewErr(TagWriteChmodFailed, err).SetMetadata("path", path)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = fsys.Remove(tmp.Name())
		return errors.NewErr(TagWriteSyncFailed, err).SetMetadata("path", path)
	}
	if err := tmp.Close(); err != nil {
		_ = fsys.Remove(tmp.Name())
		return errors.NewErr(TagWriteCloseFailed, err).SetMetadata("path", path)
	}
	if err := fsys.Rename(tmp.Name(), path); err != nil {
		_ = fsys.Remove(tmp.Name())
		return errors.NewErr(TagWriteRenameFailed, err).SetMetadata("path", path)
	}
	if err := fsys.SyncDir(dir); err != nil {
		return errors.NewErr(TagWriteDirSyncFailed, err).SetMetadata("path", path)
	}
	return nil
}

// ReadFile reads the file at path when it is at most maxBytes long. A file that does not exist
// is reported with an error that errors.Is matches with ErrNotExist; a longer file with the Tag
// FileTooLarge.
func ReadFile(ctx context.Context, path string, maxBytes int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, errors.NewErr(TagReadCancelled, err).SetMetadata("path", path)
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, errors.NewErr(TagFileNotExist, err).SetMetadata("path", path)
	}
	if err != nil {
		return nil, errors.NewErr(TagFileOpenFailed, err).SetMetadata("path", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		_ = f.Close() // the read's error is the one that matters
		return nil, errors.NewErr(TagFileReadFailed, err).SetMetadata("path", path)
	}
	_ = f.Close() // a file that was only read loses nothing when its close fails
	if int64(len(data)) > maxBytes {
		return nil, errors.New(TagFileTooLarge, "the file is larger than the limit", "path", path, "maxBytes", maxBytes)
	}
	return data, nil
}
