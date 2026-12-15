package afero

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrRootUnsupported is returned by OpenRootFs or RootOpener implementations
// when the source filesystem cannot guarantee kernel-enforced os.Root
// confinement.
var ErrRootUnsupported = errors.New("os.Root confinement not supported")

var (
	_ Fs         = (*OsRootFs)(nil)
	_ Lstater    = (*OsRootFs)(nil)
	_ Linker     = (*OsRootFs)(nil)
	_ LinkReader = (*OsRootFs)(nil)
	_ Symlinker  = (*OsRootFs)(nil)
	_ FsCloser   = (*OsRootFs)(nil)
	_ RootOpener = (*OsRootFs)(nil)
)

// FsCloser is a Fs that holds resources (such as an *os.Root directory handle).
// Call Close when done.
type FsCloser interface {
	Fs
	io.Closer
}

// RootOpener is an optional interface implemented by filesystems that can open
// a subdirectory with kernel-enforced os.Root confinement.
type RootOpener interface {
	OpenRoot(name string) (FsCloser, error)
}

// OpenRoot opens the named directory using os.OpenRoot and returns a
// kernel-confined OsRootFs. The caller must call Close when done.
func OpenRoot(dir string) (*OsRootFs, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &OsRootFs{root: root, owned: true}, nil
}

// OpenRootFs opens a kernel-confined root at dir within source.
//
// It fails closed with ErrRootUnsupported whenever source does not implement
// RootOpener, and never silently falls back to lexical BasePathFs confinement.
// The caller must call Close on the returned FsCloser when done.
func OpenRootFs(source Fs, dir string) (FsCloser, error) {
	if opener, ok := source.(RootOpener); ok {
		return opener.OpenRoot(dir)
	}
	return nil, &os.PathError{Op: "openroot", Path: dir, Err: ErrRootUnsupported}
}

// OsRootFs is a Fs implementation backed by an *os.Root. All operations are
// confined to the root directory tree by the operating system.
//
// Names are relative to the root. A leading path separator is treated as
// root-relative so "/a" and "a" refer to the same file, and "/" refers to the
// root directory itself. Traversal outside the root via ".." or symbolic links
// is rejected by *os.Root.
type OsRootFs struct {
	root *os.Root
	// owned reports whether OpenRoot opened root so Close should close it.
	owned bool
}

// NewOsRootFs returns an OsRootFs backed by root.
// The caller remains responsible for closing root; calling Close on the
// returned OsRootFs is a no-op.
func NewOsRootFs(root *os.Root) *OsRootFs {
	return &OsRootFs{root: root}
}

// Root returns the underlying *os.Root.
func (r *OsRootFs) Root() *os.Root {
	return r.root
}

// FS returns an io/fs.FS rooted at this OsRootFs by delegating to root.FS().
// The returned fs.FS implements fs.StatFS, fs.ReadFileFS, fs.ReadDirFS, and
// fs.ReadLinkFS.
func (r *OsRootFs) FS() fs.FS {
	return r.root.FS()
}

// OpenRoot opens a nested kernel-confined root at name inside this root.
// The caller must call Close on the returned FsCloser when done.
func (r *OsRootFs) OpenRoot(name string) (FsCloser, error) {
	root, err := r.root.OpenRoot(rootRelPath(name))
	if err != nil {
		return nil, err
	}
	return &OsRootFs{root: root, owned: true}, nil
}

// Close closes the underlying *os.Root if this OsRootFs opened it (via OpenRoot
// or OpenRootFs). A root passed to NewOsRootFs is not closed.
func (r *OsRootFs) Close() error {
	if !r.owned || r.root == nil {
		return nil
	}
	return r.root.Close()
}

// rootRelPath converts an afero path to the root-relative form expected by
// os.Root while preserving volume names and ".." segments so os.Root rejects
// any escape attempt.
func rootRelPath(name string) string {
	if filepath.VolumeName(name) != "" {
		return name
	}
	trimmed := strings.TrimLeft(filepath.ToSlash(name), "/")
	if trimmed == "" {
		return "."
	}
	return trimmed
}

func (*OsRootFs) Name() string { return "OsRootFs" }

func (r *OsRootFs) Create(name string) (File, error) {
	f, err := r.root.Create(rootRelPath(name))
	if f == nil {
		return nil, err
	}
	return f, err
}

func (r *OsRootFs) Mkdir(name string, perm os.FileMode) error {
	return r.root.Mkdir(rootRelPath(name), perm)
}

func (r *OsRootFs) MkdirAll(path string, perm os.FileMode) error {
	return r.root.MkdirAll(rootRelPath(path), perm)
}

func (r *OsRootFs) Open(name string) (File, error) {
	f, err := r.root.Open(rootRelPath(name))
	if f == nil {
		return nil, err
	}
	return f, err
}

func (r *OsRootFs) OpenFile(name string, flag int, perm os.FileMode) (File, error) {
	f, err := r.root.OpenFile(rootRelPath(name), flag, perm)
	if f == nil {
		return nil, err
	}
	return f, err
}

func (r *OsRootFs) Remove(name string) error {
	return r.root.Remove(rootRelPath(name))
}

func (r *OsRootFs) RemoveAll(path string) error {
	return r.root.RemoveAll(rootRelPath(path))
}

func (r *OsRootFs) Rename(oldname, newname string) error {
	return r.root.Rename(rootRelPath(oldname), rootRelPath(newname))
}

func (r *OsRootFs) Stat(name string) (os.FileInfo, error) {
	return r.root.Stat(rootRelPath(name))
}

func (r *OsRootFs) Chmod(name string, mode os.FileMode) error {
	return r.root.Chmod(rootRelPath(name), mode)
}

func (r *OsRootFs) Chown(name string, uid, gid int) error {
	return r.root.Chown(rootRelPath(name), uid, gid)
}

func (r *OsRootFs) Chtimes(name string, atime, mtime time.Time) error {
	return r.root.Chtimes(rootRelPath(name), atime, mtime)
}

func (r *OsRootFs) LstatIfPossible(name string) (os.FileInfo, bool, error) {
	fi, err := r.root.Lstat(rootRelPath(name))
	return fi, true, err
}

// SymlinkIfPossible creates newname as a symbolic link to oldname.
// Following os.Root.Symlink, oldname is not validated on creation, but *os.Root
// refuses to follow any symlink pointing outside the root.
func (r *OsRootFs) SymlinkIfPossible(oldname, newname string) error {
	return r.root.Symlink(oldname, rootRelPath(newname))
}

func (r *OsRootFs) ReadlinkIfPossible(name string) (string, error) {
	return r.root.Readlink(rootRelPath(name))
}
