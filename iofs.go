package afero

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"syscall"
	"time"

	"github.com/spf13/afero/internal/common"
)

// IOFS adopts afero.Fs to stdlib io/fs.FS
type IOFS struct {
	Fs
}

func NewIOFS(fs Fs) IOFS {
	return IOFS{Fs: fs}
}

// Unwrap returns the underlying afero.Fs.
func (iofs IOFS) Unwrap() Fs {
	return iofs.Fs
}

var (
	_ fs.FS         = IOFS{}
	_ fs.GlobFS     = IOFS{}
	_ fs.ReadDirFS  = IOFS{}
	_ fs.ReadFileFS = IOFS{}
	_ fs.ReadLinkFS = IOFS{}
	_ fs.StatFS     = IOFS{}
	_ fs.SubFS      = IOFS{}
)

func (iofs IOFS) Open(name string) (fs.File, error) {
	const op = "open"

	// by convention for fs.FS implementations we should perform this check
	if !fs.ValidPath(name) {
		return nil, iofs.wrapError(op, name, fs.ErrInvalid)
	}

	if r, ok := iofs.Fs.(*OsRootFs); ok {
		return r.FS().Open(name)
	}

	file, err := iofs.Fs.Open(name)
	if err != nil {
		return nil, iofs.wrapError(op, name, err)
	}

	// file should implement fs.ReadDirFile
	if _, ok := file.(fs.ReadDirFile); !ok {
		if sc, ok := file.(syscall.Conn); ok {
			return readDirFileConn{readDirFile: readDirFile{file}, conn: sc}, nil
		}
		return readDirFile{file}, nil
	}

	return file, nil
}

func (iofs IOFS) Glob(pattern string) ([]string, error) {
	const op = "glob"

	// afero.Glob does not perform this check but it's required for implementations
	if _, err := path.Match(pattern, ""); err != nil {
		return nil, iofs.wrapError(op, pattern, err)
	}

	items, err := Glob(iofs.Fs, pattern)
	if err != nil {
		return nil, iofs.wrapError(op, pattern, err)
	}

	return items, nil
}

func (iofs IOFS) ReadDir(name string) ([]fs.DirEntry, error) {
	const op = "readdir"

	if !fs.ValidPath(name) {
		return nil, iofs.wrapError(op, name, fs.ErrInvalid)
	}

	if r, ok := iofs.Fs.(*OsRootFs); ok {
		return r.FS().(fs.ReadDirFS).ReadDir(name)
	}

	f, err := iofs.Fs.Open(name)
	if err != nil {
		return nil, iofs.wrapError(op, name, err)
	}

	defer f.Close()

	if rdf, ok := f.(fs.ReadDirFile); ok {
		items, err := rdf.ReadDir(-1)
		if err != nil {
			return nil, iofs.wrapError(op, name, err)
		}
		sort.Slice(items, func(i, j int) bool { return items[i].Name() < items[j].Name() })
		return items, nil
	}

	items, err := f.Readdir(-1)
	if err != nil {
		return nil, iofs.wrapError(op, name, err)
	}
	sort.Sort(byName(items))

	ret := make([]fs.DirEntry, len(items))
	for i := range items {
		ret[i] = common.FileInfoDirEntry{FileInfo: items[i]}
	}

	return ret, nil
}

func (iofs IOFS) ReadFile(name string) ([]byte, error) {
	const op = "readfile"

	if !fs.ValidPath(name) {
		return nil, iofs.wrapError(op, name, fs.ErrInvalid)
	}

	if r, ok := iofs.Fs.(*OsRootFs); ok {
		return r.FS().(fs.ReadFileFS).ReadFile(name)
	}

	bytes, err := ReadFile(iofs.Fs, name)
	if err != nil {
		return bytes, iofs.wrapError(op, name, err)
	}

	return bytes, nil
}

func (iofs IOFS) Stat(name string) (fs.FileInfo, error) {
	const op = "stat"

	if !fs.ValidPath(name) {
		return nil, iofs.wrapError(op, name, fs.ErrInvalid)
	}

	if r, ok := iofs.Fs.(*OsRootFs); ok {
		return r.FS().(fs.StatFS).Stat(name)
	}

	fi, err := iofs.Fs.Stat(name)
	if err != nil {
		return nil, iofs.wrapError(op, name, err)
	}

	return fi, nil
}

func (iofs IOFS) ReadLink(name string) (string, error) {
	const op = "readlink"

	if !fs.ValidPath(name) {
		return "", iofs.wrapError(op, name, fs.ErrInvalid)
	}

	if r, ok := iofs.Fs.(*OsRootFs); ok {
		return r.FS().(fs.ReadLinkFS).ReadLink(name)
	}

	if lr, ok := iofs.Fs.(LinkReader); ok {
		target, err := lr.ReadlinkIfPossible(name)
		if err != nil {
			if errors.Is(err, ErrNoReadlink) {
				return "", iofs.wrapError(op, name, fs.ErrInvalid)
			}
			return "", iofs.wrapError(op, name, err)
		}
		return target, nil
	}

	return "", iofs.wrapError(op, name, fs.ErrInvalid)
}

func (iofs IOFS) Lstat(name string) (fs.FileInfo, error) {
	const op = "lstat"

	if !fs.ValidPath(name) {
		return nil, iofs.wrapError(op, name, fs.ErrInvalid)
	}

	if r, ok := iofs.Fs.(*OsRootFs); ok {
		return r.FS().(fs.ReadLinkFS).Lstat(name)
	}

	if lstater, ok := iofs.Fs.(Lstater); ok {
		fi, _, err := lstater.LstatIfPossible(name)
		if err != nil {
			return nil, iofs.wrapError(op, name, err)
		}
		return fi, nil
	}

	fi, err := iofs.Fs.Stat(name)
	if err != nil {
		return nil, iofs.wrapError(op, name, err)
	}

	return fi, nil
}

func (iofs IOFS) Sub(dir string) (fs.FS, error) {
	if !fs.ValidPath(dir) {
		return nil, iofs.wrapError("sub", dir, fs.ErrInvalid)
	}
	if dir == "." {
		return iofs, nil
	}
	return IOFS{NewBasePathFs(iofs.Fs, dir)}, nil
}

func (IOFS) wrapError(op, path string, err error) error {
	if _, ok := err.(*fs.PathError); ok {
		return err // don't need to wrap again
	}

	return &fs.PathError{
		Op:   op,
		Path: path,
		Err:  err,
	}
}

// readDirFile provides adapter from afero.File to fs.ReadDirFile needed for correct Open
type readDirFile struct {
	File
}

var (
	_ fs.ReadDirFile = readDirFile{}
	_ syscall.Conn   = readDirFileConn{}
)

func (r readDirFile) Unwrap() File {
	return r.File
}

func (r readDirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	items, err := r.Readdir(n)
	if err != nil && len(items) == 0 {
		return nil, err
	}

	ret := make([]fs.DirEntry, len(items))
	for i := range items {
		ret[i] = common.FileInfoDirEntry{FileInfo: items[i]}
	}

	return ret, err
}

type readDirFileConn struct {
	readDirFile
	conn syscall.Conn
}

func (r readDirFileConn) SyscallConn() (syscall.RawConn, error) {
	return r.conn.SyscallConn()
}

// FromIOFS adopts io/fs.FS to use it as afero.Fs
// Note that io/fs.FS is read-only so all mutating methods will return fs.PathError with fs.ErrPermission
// To store modifications you may use afero.CopyOnWriteFs
type FromIOFS struct {
	fs.FS
}

var (
	_ Fs         = FromIOFS{}
	_ Lstater    = FromIOFS{}
	_ LinkReader = FromIOFS{}
)

func (f FromIOFS) Create(name string) (File, error) { return nil, notImplemented("create", name) }

func (f FromIOFS) Mkdir(
	name string,
	perm os.FileMode,
) error {
	return notImplemented("mkdir", name)
}

func (f FromIOFS) MkdirAll(path string, perm os.FileMode) error {
	return notImplemented("mkdirall", path)
}

func (f FromIOFS) Open(name string) (File, error) {
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}

	return fromIOFSFile{File: file, name: name}, nil
}

func (f FromIOFS) OpenFile(name string, flag int, perm os.FileMode) (File, error) {
	if flag&(os.O_WRONLY|os.O_RDWR|os.O_CREATE|os.O_TRUNC|os.O_APPEND) != 0 {
		return nil, notImplemented("openfile", name)
	}
	return f.Open(name)
}

func (f FromIOFS) Remove(name string) error {
	return notImplemented("remove", name)
}

func (f FromIOFS) RemoveAll(path string) error {
	return notImplemented("removeall", path)
}

func (f FromIOFS) Rename(oldname, newname string) error {
	return notImplemented("rename", oldname)
}

func (f FromIOFS) Stat(name string) (os.FileInfo, error) { return fs.Stat(f.FS, name) }

func (f FromIOFS) LstatIfPossible(name string) (os.FileInfo, bool, error) {
	if rl, ok := f.FS.(fs.ReadLinkFS); ok {
		fi, err := rl.Lstat(name)
		return fi, true, err
	}
	fi, err := f.Stat(name)
	return fi, false, err
}

func (f FromIOFS) ReadlinkIfPossible(name string) (string, error) {
	if rl, ok := f.FS.(fs.ReadLinkFS); ok {
		return rl.ReadLink(name)
	}
	return "", &os.PathError{Op: "readlink", Path: name, Err: ErrNoReadlink}
}

func (f FromIOFS) Name() string { return "fromiofs" }

func (f FromIOFS) Chmod(name string, mode os.FileMode) error {
	return notImplemented("chmod", name)
}

func (f FromIOFS) Chown(name string, uid, gid int) error {
	return notImplemented("chown", name)
}

func (f FromIOFS) Chtimes(name string, atime time.Time, mtime time.Time) error {
	return notImplemented("chtimes", name)
}

type fromIOFSFile struct {
	fs.File
	name string
}

func (f fromIOFSFile) ReadAt(p []byte, off int64) (n int, err error) {
	readerAt, ok := f.File.(io.ReaderAt)
	if !ok {
		return 0, notImplemented("readat", f.name)
	}

	return readerAt.ReadAt(p, off)
}

func (f fromIOFSFile) Seek(offset int64, whence int) (int64, error) {
	seeker, ok := f.File.(io.Seeker)
	if !ok {
		return 0, notImplemented("seek", f.name)
	}

	return seeker.Seek(offset, whence)
}

func (f fromIOFSFile) Write(p []byte) (n int, err error) {
	return 0, notImplemented("write", f.name)
}

func (f fromIOFSFile) WriteAt(p []byte, off int64) (n int, err error) {
	return 0, notImplemented("writeat", f.name)
}

func (f fromIOFSFile) Name() string { return f.name }

func (f fromIOFSFile) Readdir(count int) ([]os.FileInfo, error) {
	rdfile, ok := f.File.(fs.ReadDirFile)
	if !ok {
		return nil, notImplemented("readdir", f.name)
	}

	entries, err := rdfile.ReadDir(count)
	if err != nil && len(entries) == 0 {
		return nil, err
	}

	ret := make([]os.FileInfo, len(entries))
	for i := range entries {
		info, infoErr := entries[i].Info()
		if infoErr != nil {
			return nil, infoErr
		}
		ret[i] = info
	}

	return ret, err
}

func (f fromIOFSFile) Readdirnames(n int) ([]string, error) {
	rdfile, ok := f.File.(fs.ReadDirFile)
	if !ok {
		return nil, notImplemented("readdir", f.name)
	}

	entries, err := rdfile.ReadDir(n)
	if err != nil && len(entries) == 0 {
		return nil, err
	}

	ret := make([]string, len(entries))
	for i := range entries {
		ret[i] = entries[i].Name()
	}

	return ret, err
}

func (f fromIOFSFile) Sync() error { return nil }

func (f fromIOFSFile) Truncate(size int64) error {
	return notImplemented("truncate", f.name)
}

func (f fromIOFSFile) WriteString(s string) (ret int, err error) {
	return 0, notImplemented("writestring", f.name)
}

func notImplemented(op, path string) error {
	return &fs.PathError{Op: op, Path: path, Err: fs.ErrPermission}
}
