package afero

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

func newTestOsRootFs(t *testing.T) (*OsRootFs, string, string) {
	t.Helper()
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rfs, err := OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rfs.Close() })
	return rfs, dir, parent
}

func TestOsRootFsCRUDAndInterfaces(t *testing.T) {
	rfs, dir, _ := newTestOsRootFs(t)

	if rfs.Name() != "OsRootFs" {
		t.Fatalf("Name() = %q, want %q", rfs.Name(), "OsRootFs")
	}
	if rfs.Root() == nil {
		t.Fatal("Root() returned nil")
	}
	if rfs.FS() == nil {
		t.Fatal("FS() returned nil")
	}
	if _, ok := rfs.FS().(fs.ReadLinkFS); !ok {
		t.Fatalf("FS() (%T) does not implement fs.ReadLinkFS", rfs.FS())
	}

	if err := rfs.Mkdir("/top", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := rfs.MkdirAll("/a/b/c", 0o755); err != nil {
		t.Fatal(err)
	}

	f, err := rfs.Create("/a/b/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("hello"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "a", "b", "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("os.ReadFile = %q, want %q", got, "hello")
	}

	got, err = ReadFile(rfs, "a/b/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("ReadFile = %q, want %q", got, "hello")
	}

	// OpenFile append + read back.
	af, err := rfs.OpenFile("a/b/file.txt", os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := af.WriteString(" world"); err != nil {
		af.Close()
		t.Fatal(err)
	}
	if err := af.Close(); err != nil {
		t.Fatal(err)
	}
	got, err = ReadFile(rfs, "/a/b/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello world" {
		t.Fatalf("ReadFile after append = %q, want %q", got, "hello world")
	}

	// Stat "/" and "".
	for _, rootPath := range []string{"/", ".", ""} {
		info, err := rfs.Stat(rootPath)
		if err != nil {
			t.Fatalf("Stat(%q): %v", rootPath, err)
		}
		if !info.IsDir() {
			t.Errorf("Stat(%q).IsDir() = false, want true", rootPath)
		}
	}

	// Chmod & Chtimes.
	if err := rfs.Chmod("a/b/file.txt", 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, err := rfs.Stat("a/b/file.txt")
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("perm = %o, want 0600", info.Mode().Perm())
		}
		if err := rfs.Chown("a/b/file.txt", -1, -1); err != nil {
			t.Errorf("Chown(-1, -1): %v", err)
		}
	}
	mtime := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := rfs.Chtimes("a/b/file.txt", mtime, mtime); err != nil {
		t.Fatal(err)
	}
	info, err := rfs.Stat("a/b/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(mtime) {
		t.Errorf("ModTime = %v, want %v", info.ModTime(), mtime)
	}

	// Symlink, Readlink, Lstat.
	if err := rfs.SymlinkIfPossible("b/file.txt", "/a/link.txt"); err != nil {
		t.Fatal(err)
	}
	target, err := rfs.ReadlinkIfPossible("a/link.txt")
	if err != nil {
		t.Fatal(err)
	}
	if target != "b/file.txt" {
		t.Errorf("ReadlinkIfPossible = %q, want %q", target, "b/file.txt")
	}
	linfo, called, err := rfs.LstatIfPossible("a/link.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("LstatIfPossible called = false, want true")
	}
	if linfo.Mode()&os.ModeSymlink == 0 {
		t.Errorf("LstatIfPossible mode = %v, want ModeSymlink", linfo.Mode())
	}

	// Rename, Remove, RemoveAll.
	if err := rfs.Rename("a/b/file.txt", "a/renamed.txt"); err != nil {
		t.Fatal(err)
	}
	if err := rfs.Remove("a/renamed.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := rfs.Stat("a/renamed.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat after Remove = %v, want ErrNotExist", err)
	}
	if err := rfs.RemoveAll("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("os.Stat after RemoveAll = %v, want ErrNotExist", err)
	}
	// RemoveAll on non-existent path returns nil per afero.Fs contract.
	if err := rfs.RemoveAll("does-not-exist"); err != nil {
		t.Errorf("RemoveAll(nonexistent) = %v, want nil", err)
	}
}

func TestOsRootFsNilFileOnError(t *testing.T) {
	rfs, _, _ := newTestOsRootFs(t)

	if err := WriteFile(rfs, "existing.txt", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	calls := []struct {
		name string
		call func() (File, error)
	}{
		{"Open", func() (File, error) { return rfs.Open("missing.txt") }},
		{"OpenFile", func() (File, error) {
			return rfs.OpenFile("existing.txt", os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
		}},
		{"Create", func() (File, error) { return rfs.Create("existing.txt/child") }},
	}

	for _, tc := range calls {
		f, err := tc.call()
		if err == nil {
			f.Close()
			t.Errorf("%s succeeded unexpectedly", tc.name)
			continue
		}
		if f != nil {
			t.Errorf("%s returned non-nil File %#v on error %v", tc.name, f, err)
		}
	}
}

func TestOsRootFsCloseOwnership(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	owned, err := OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := owned.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := owned.Stat("/"); err == nil {
		t.Error("expected error after closing owned OsRootFs")
	}

	raw, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()

	borrowed := NewOsRootFs(raw)
	if err := borrowed.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := borrowed.Stat("/"); err != nil {
		t.Errorf("NewOsRootFs should not close caller-owned *os.Root: %v", err)
	}
}

func TestOsRootFsSecurityMatrix(t *testing.T) {
	rfs, dir, parent := newTestOsRootFs(t)

	// Setup outside secret file and directory.
	secretPath := filepath.Join(parent, "secret.txt")
	secretContent := []byte("top-secret-data")
	if err := os.WriteFile(secretPath, secretContent, 0o644); err != nil {
		t.Fatal(err)
	}
	origSecretInfo, err := os.Stat(secretPath)
	if err != nil {
		t.Fatal(err)
	}

	outsideSubdir := filepath.Join(parent, "outside_dir")
	if err := os.Mkdir(outsideSubdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(outsideSubdir, "keep.txt"),
		[]byte("keep"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	// Setup inside files and escape symlinks:
	// 1. direct file symlink: direct_secret -> ../secret.txt
	// 2. parent-dir symlink: dir_escape -> ..
	// 3. chained symlinks: chain_hop -> dir_escape, chain_file -> chain_hop/secret.txt
	// 4. inside subdirectory for nested .. traversal
	if err := rfs.MkdirAll("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(rfs, "inside.txt", []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secretPath, filepath.Join(dir, "direct_abs")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../secret.txt", filepath.Join(dir, "direct_rel")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", filepath.Join(dir, "dir_escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("dir_escape", filepath.Join(dir, "chain_hop")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("chain_hop/secret.txt", filepath.Join(dir, "chain_file")); err != nil {
		t.Fatal(err)
	}

	// All escape vectors for operations that follow the final path component.
	followVectors := []string{
		"../secret.txt",
		"/../secret.txt",
		"sub/../../secret.txt",
		"direct_abs",
		"direct_rel",
		"dir_escape/secret.txt",
		"chain_hop/secret.txt",
		"chain_file",
	}

	// Escape vectors that traverse outside via parent component or "..".
	parentVectors := []string{
		"../secret.txt",
		"/../secret.txt",
		"sub/../../secret.txt",
		"dir_escape/secret.txt",
		"chain_hop/secret.txt",
	}

	newOutsideTargets := []string{
		"../created.txt",
		"/../created.txt",
		"sub/../../created.txt",
		"dir_escape/created.txt",
		"chain_hop/created.txt",
	}

	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, p := range followVectors {
		if f, err := rfs.Open(p); err == nil {
			f.Close()
			t.Errorf("Open(%q) succeeded, want error", p)
		}
		if f, err := rfs.OpenFile(p, os.O_RDONLY, 0); err == nil {
			f.Close()
			t.Errorf("OpenFile(%q, O_RDONLY) succeeded, want error", p)
		}
		if f, err := rfs.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o644); err == nil {
			f.Close()
			t.Errorf("OpenFile(%q, O_RDWR|O_CREATE) succeeded, want error", p)
		}
		if f, err := rfs.Create(p); err == nil {
			f.Close()
			t.Errorf("Create(%q) succeeded, want error", p)
		}
		if _, err := rfs.Stat(p); err == nil {
			t.Errorf("Stat(%q) succeeded, want error", p)
		}
		if err := rfs.Chmod(p, 0o600); err == nil {
			t.Errorf("Chmod(%q) succeeded, want error", p)
		}
		if err := rfs.Chtimes(p, past, past); err == nil {
			t.Errorf("Chtimes(%q) succeeded, want error", p)
		}
	}

	for _, p := range parentVectors {
		if _, _, err := rfs.LstatIfPossible(p); err == nil {
			t.Errorf("LstatIfPossible(%q) succeeded, want error", p)
		}
		if err := rfs.Remove(p); err == nil {
			t.Errorf("Remove(%q) succeeded, want error", p)
		}
		if err := rfs.RemoveAll(p); err == nil {
			t.Errorf("RemoveAll(%q) succeeded, want error", p)
		}
		if err := rfs.Rename(p, "stolen.txt"); err == nil {
			t.Errorf("Rename(%q, stolen.txt) succeeded, want error", p)
		}
		if err := rfs.Rename("inside.txt", p); err == nil {
			t.Errorf("Rename(inside.txt, %q) succeeded, want error", p)
		}
	}

	for _, p := range newOutsideTargets {
		if f, err := rfs.Create(p); err == nil {
			f.Close()
			t.Errorf("Create(%q) succeeded, want error", p)
		}
		if f, err := rfs.OpenFile(p, os.O_WRONLY|os.O_CREATE, 0o644); err == nil {
			f.Close()
			t.Errorf("OpenFile(%q) succeeded, want error", p)
		}
		if err := rfs.Mkdir(p, 0o755); err == nil {
			t.Errorf("Mkdir(%q) succeeded, want error", p)
		}
		if err := rfs.MkdirAll(p+"/nested", 0o755); err == nil {
			t.Errorf("MkdirAll(%q/nested) succeeded, want error", p)
		}
		if err := rfs.Rename("inside.txt", p); err == nil {
			t.Errorf("Rename(inside.txt, %q) succeeded, want error", p)
		}
	}

	// Removing or Lstat'ing a direct symlink inside the root must act only on the
	// symlink itself and never touch or follow to the outside target.
	info, called, err := rfs.LstatIfPossible("direct_rel")
	if err != nil || !called || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf(
			"LstatIfPossible(direct_rel) = (%v, %v, %v), want symlink FileInfo",
			info,
			called,
			err,
		)
	}
	if err := rfs.Remove("direct_rel"); err != nil {
		t.Fatalf("Remove(direct_rel): %v", err)
	}
	if err := rfs.RemoveAll("direct_abs"); err != nil {
		t.Fatalf("RemoveAll(direct_abs): %v", err)
	}

	// RemoveAll on an escape dir symlink removes the link entry only, NOT outside_dir.
	if err := os.Symlink(outsideSubdir, filepath.Join(dir, "link_outside_dir")); err != nil {
		t.Fatal(err)
	}
	if err := rfs.RemoveAll("link_outside_dir"); err != nil {
		t.Fatalf("RemoveAll(link_outside_dir): %v", err)
	}
	if _, err := os.Stat(filepath.Join(outsideSubdir, "keep.txt")); err != nil {
		t.Fatalf("outside_dir/keep.txt was affected by RemoveAll on symlink: %v", err)
	}

	// Verify outside secret.txt was completely untouched.
	gotSecret, err := os.ReadFile(secretPath)
	if err != nil {
		t.Fatalf("secret.txt unreadable: %v", err)
	}
	if string(gotSecret) != string(secretContent) {
		t.Fatalf("secret.txt modified: got %q, want %q", gotSecret, secretContent)
	}
	afterInfo, err := os.Stat(secretPath)
	if err != nil {
		t.Fatal(err)
	}
	if afterInfo.Mode() != origSecretInfo.Mode() {
		t.Errorf(
			"secret.txt mode changed: got %v, want %v",
			afterInfo.Mode(),
			origSecretInfo.Mode(),
		)
	}
	if !afterInfo.ModTime().Equal(origSecretInfo.ModTime()) {
		t.Errorf(
			"secret.txt modtime changed: got %v, want %v",
			afterInfo.ModTime(),
			origSecretInfo.ModTime(),
		)
	}
	if _, err := os.Stat(filepath.Join(parent, "created.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("created.txt escaped outside root: %v", err)
	}
}

func TestOpenRootFsFailClosed(t *testing.T) {
	parent := t.TempDir()
	rootDir := filepath.Join(parent, "root")
	subDir := filepath.Join(rootDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(parent, "secret.txt"),
		[]byte("secret"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "ok.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(parent, filepath.Join(subDir, "escape")); err != nil {
		t.Fatal(err)
	}

	// BasePathFs MUST NOT implement RootOpener.
	bp := NewBasePathFs(NewOsFs(), parent)
	if _, ok := bp.(RootOpener); ok {
		t.Fatal("BasePathFs must not implement RootOpener")
	}

	// Fail-closed sources: must return nil and ErrRootUnsupported.
	mem := NewMemMapFs()
	if err := mem.MkdirAll("/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	unsupported := []struct {
		name   string
		source Fs
		dir    string
	}{
		{"nil", nil, rootDir},
		{"MemMapFs", mem, "/sub"},
		{"BasePathFs(OsFs)", bp, "root"},
		{"ReadOnlyFs(MemMapFs)", NewReadOnlyFs(mem), "/sub"},
		{"ReadOnlyFs(BasePathFs(OsFs))", NewReadOnlyFs(bp), "root"},
		{"CacheOnReadFs", NewCacheOnReadFs(NewOsFs(), mem, 0), rootDir},
		{"RegexpFs", NewRegexpFs(NewOsFs(), nil), rootDir},
	}
	for _, tc := range unsupported {
		t.Run("reject/"+tc.name, func(t *testing.T) {
			got, err := OpenRootFs(tc.source, tc.dir)
			if !errors.Is(err, ErrRootUnsupported) {
				t.Fatalf("OpenRootFs(%s) err = %v, want ErrRootUnsupported", tc.name, err)
			}
			if got != nil {
				_ = got.Close()
				t.Fatalf("OpenRootFs(%s) returned non-nil Fs %#v on error", tc.name, got)
			}
		})
	}

	// OsFs -> *OsRootFs
	t.Run("OsFs", func(t *testing.T) {
		r, err := OpenRootFs(NewOsFs(), rootDir)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		if _, ok := r.(*OsRootFs); !ok {
			t.Fatalf("expected *OsRootFs, got %T", r)
		}
		sub, err := OpenRootFs(r, "sub")
		if err != nil {
			t.Fatal(err)
		}
		defer sub.Close()
		data, err := ReadFile(sub, "ok.txt")
		if err != nil || string(data) != "ok" {
			t.Fatalf("ReadFile(ok.txt) = (%q, %v)", data, err)
		}
		if _, err := ReadFile(sub, "escape/secret.txt"); err == nil {
			t.Error("symlink escape succeeded through nested OsRootFs")
		}
	})

	// ReadOnlyFs(OsFs) and ReadOnlyFs(OsRootFs) -> kernel-confined AND read-only
	t.Run("ReadOnlyFs", func(t *testing.T) {
		roRoot, err := OpenRootFs(NewReadOnlyFs(NewOsFs()), rootDir)
		if err != nil {
			t.Fatal(err)
		}
		defer roRoot.Close()

		// Must be read-only.
		if err := WriteFile(roRoot, "new.txt", []byte("nope"), 0o644); err == nil {
			t.Error("write to read-only root succeeded, want error")
		}
		// Must enforce kernel confinement.
		if _, err := ReadFile(roRoot, "sub/escape/secret.txt"); err == nil {
			t.Error("symlink escape succeeded through read-only root")
		}
		// Can read valid file.
		data, err := ReadFile(roRoot, "sub/ok.txt")
		if err != nil || string(data) != "ok" {
			t.Fatalf("ReadFile(sub/ok.txt) = (%q, %v)", data, err)
		}

		// Nested OpenRootFs on ReadOnlyFs(OsRootFs).
		roSub, err := OpenRootFs(roRoot, "sub")
		if err != nil {
			t.Fatal(err)
		}
		if err := WriteFile(roSub, "new.txt", []byte("nope"), 0o644); err == nil {
			t.Error("write to nested read-only root succeeded")
		}
		if _, err := ReadFile(roSub, "escape/secret.txt"); err == nil {
			t.Error("symlink escape succeeded through nested read-only root")
		}
		// Closing roSub closes its underlying *os.Root.
		if err := roSub.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := roSub.Stat("ok.txt"); err == nil {
			t.Error("expected error after closing nested read-only root")
		}
	})

	// Error cases: missing dir and regular file.
	t.Run("Errors", func(t *testing.T) {
		for _, bad := range []string{
			filepath.Join(rootDir, "missing"),
			filepath.Join(subDir, "ok.txt"),
		} {
			r, err := OpenRootFs(NewOsFs(), bad)
			if err == nil {
				_ = r.Close()
				t.Errorf("OpenRootFs(%q) succeeded, want error", bad)
			}
			if r != nil {
				t.Errorf("OpenRootFs(%q) returned non-nil %#v on error", bad, r)
			}
		}
	})
}

func TestOsRootFsConcurrentSymlinkSwapRace(t *testing.T) {
	rfs, dir, parent := newTestOsRootFs(t)

	secretPath := filepath.Join(parent, "secret.txt")
	if err := os.WriteFile(secretPath, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	safeFile := filepath.Join(dir, "safe.txt")
	if err := os.WriteFile(safeFile, []byte("safe"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("safe"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stop atomic.Bool
	var attackerWG, workersWG sync.WaitGroup

	// Attacker goroutine repeatedly swaps target.txt between safe file and
	// symlink pointing to parent/secret.txt.
	attackerWG.Add(1)
	go func() {
		defer attackerWG.Done()
		tmpLink := filepath.Join(dir, ".tmp_link")
		tmpSafe := filepath.Join(dir, ".tmp_safe")
		for i := 0; !stop.Load(); i++ {
			if i%2 == 0 {
				_ = os.Remove(tmpLink)
				if err := os.Symlink(secretPath, tmpLink); err == nil {
					_ = os.Rename(tmpLink, target)
				}
			} else {
				if err := os.WriteFile(tmpSafe, []byte("safe"), 0o644); err == nil {
					_ = os.Rename(tmpSafe, target)
				}
			}
		}
	}()

	// Concurrent readers/writers/statters hammering OsRootFs.
	const workers = 4
	const iters = 250
	for w := 0; w < workers; w++ {
		workersWG.Add(1)
		go func() {
			defer workersWG.Done()
			for i := 0; i < iters; i++ {
				data, err := ReadFile(rfs, "target.txt")
				if err == nil && string(data) != "safe" {
					t.Errorf("read leaked outside data: %q", string(data))
					return
				}
				_, _ = rfs.Stat("target.txt")
				if f, err := rfs.OpenFile(
					"target.txt",
					os.O_WRONLY|os.O_APPEND,
					0o644,
				); err == nil {
					_ = f.Close()
				}
			}
		}()
	}

	workersWG.Wait()
	stop.Store(true)
	attackerWG.Wait()

	gotSecret, err := os.ReadFile(secretPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotSecret) != "secret" {
		t.Fatalf("outside secret.txt was modified during symlink race: %q", gotSecret)
	}
}

func TestOsRootFsTestFS(t *testing.T) {
	rfs, _, _ := newTestOsRootFs(t)

	if err := rfs.MkdirAll("dir1/dir2", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(rfs, "dir1/dir2/test.txt", []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := rfs.SymlinkIfPossible("dir2/test.txt", "dir1/link.txt"); err != nil {
		t.Fatal(err)
	}

	if err := fstest.TestFS(NewIOFS(rfs), "dir1/dir2/test.txt", "dir1/link.txt"); err != nil {
		t.Errorf("fstest.TestFS(NewIOFS(rfs)): %v", err)
	}
	if err := fstest.TestFS(rfs.FS(), "dir1/dir2/test.txt", "dir1/link.txt"); err != nil {
		t.Errorf("fstest.TestFS(rfs.FS()): %v", err)
	}
}
