package afero

import (
	"io"
	"os"
	"syscall"
	"time"
)

var (
	_ Lstater    = (*ReadOnlyFs)(nil)
	_ RootOpener = (*ReadOnlyFs)(nil)
)

type ReadOnlyFs struct {
	source Fs
}

func NewReadOnlyFs(source Fs) Fs {
	return &ReadOnlyFs{source: source}
}

// Unwrap returns the underlying filesystem.
func (r *ReadOnlyFs) Unwrap() Fs {
	return r.source
}

// OpenRoot opens a kernel-confined read-only root at name if the underlying
// filesystem implements RootOpener. Otherwise it fails closed with
// ErrRootUnsupported.
func (r *ReadOnlyFs) OpenRoot(name string) (FsCloser, error) {
	opener, ok := r.source.(RootOpener)
	if !ok {
		return nil, &os.PathError{Op: "openroot", Path: name, Err: ErrRootUnsupported}
	}
	sub, err := opener.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	return &readOnlyFsCloser{
		ReadOnlyFs: &ReadOnlyFs{source: sub},
		closer:     sub,
	}, nil
}

type readOnlyFsCloser struct {
	*ReadOnlyFs
	closer io.Closer
}

func (r *readOnlyFsCloser) Close() error {
	return r.closer.Close()
}

func (r *ReadOnlyFs) ReadDir(name string) ([]os.FileInfo, error) {
	return ReadDir(r.source, name)
}

func (r *ReadOnlyFs) Chtimes(n string, a, m time.Time) error {
	return syscall.EPERM
}

func (r *ReadOnlyFs) Chmod(n string, m os.FileMode) error {
	return syscall.EPERM
}

func (r *ReadOnlyFs) Chown(n string, uid, gid int) error {
	return syscall.EPERM
}

func (r *ReadOnlyFs) Name() string {
	return "ReadOnlyFilter"
}

func (r *ReadOnlyFs) Stat(name string) (os.FileInfo, error) {
	return r.source.Stat(name)
}

func (r *ReadOnlyFs) LstatIfPossible(name string) (os.FileInfo, bool, error) {
	if lsf, ok := r.source.(Lstater); ok {
		return lsf.LstatIfPossible(name)
	}
	fi, err := r.Stat(name)
	return fi, false, err
}

func (r *ReadOnlyFs) SymlinkIfPossible(oldname, newname string) error {
	return &os.LinkError{Op: "symlink", Old: oldname, New: newname, Err: ErrNoSymlink}
}

func (r *ReadOnlyFs) ReadlinkIfPossible(name string) (string, error) {
	if srdr, ok := r.source.(LinkReader); ok {
		return srdr.ReadlinkIfPossible(name)
	}

	return "", &os.PathError{Op: "readlink", Path: name, Err: ErrNoReadlink}
}

func (r *ReadOnlyFs) Rename(o, n string) error {
	return syscall.EPERM
}

func (r *ReadOnlyFs) RemoveAll(p string) error {
	return syscall.EPERM
}

func (r *ReadOnlyFs) Remove(n string) error {
	return syscall.EPERM
}

func (r *ReadOnlyFs) OpenFile(name string, flag int, perm os.FileMode) (File, error) {
	if flag&(os.O_WRONLY|syscall.O_RDWR|os.O_APPEND|os.O_CREATE|os.O_TRUNC) != 0 {
		return nil, syscall.EPERM
	}
	return r.source.OpenFile(name, flag, perm)
}

func (r *ReadOnlyFs) Open(n string) (File, error) {
	return r.source.Open(n)
}

func (r *ReadOnlyFs) Mkdir(n string, p os.FileMode) error {
	return syscall.EPERM
}

func (r *ReadOnlyFs) MkdirAll(n string, p os.FileMode) error {
	fi, err := r.source.Stat(n)
	if err == nil && fi.IsDir() {
		return nil
	}
	return syscall.EPERM
}

func (r *ReadOnlyFs) Create(n string) (File, error) {
	return nil, syscall.EPERM
}

func (r *ReadOnlyFs) ParentFS() Fs {
	return r.source
}
