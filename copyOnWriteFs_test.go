package afero

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCopyOnWrite(t *testing.T) {
	osFs := NewOsFs()
	writeDir, err := TempDir(osFs, "", "copy-on-write-test")
	if err != nil {
		t.Fatal("error creating tempDir", err)
	}
	defer osFs.RemoveAll(writeDir)

	compositeFs := NewCopyOnWriteFs(NewReadOnlyFs(NewOsFs()), osFs)

	dir := filepath.Join(writeDir, "some/path")

	err = compositeFs.MkdirAll(dir, 0o744)
	if err != nil {
		t.Fatal(err)
	}
	_, err = compositeFs.Create(filepath.Join(dir, "newfile"))
	if err != nil {
		t.Fatal(err)
	}

	// https://github.com/spf13/afero/issues/189
	// We want the composite file system to behave like the OS file system
	// on Mkdir and MkdirAll
	for _, fs := range []Fs{osFs, compositeFs} {
		err = fs.Mkdir(dir, 0o744)
		if err == nil || !os.IsExist(err) {
			t.Errorf("Mkdir: Got %q for %T", err, fs)
		}

		// MkdirAll does not return an error when the directory already exists
		err = fs.MkdirAll(dir, 0o744)
		if err != nil {
			t.Errorf("MkdirAll:  Got %q for %T", err, fs)
		}

	}
}

func TestCopyOnWriteFileInMemMapBase(t *testing.T) {
	base := &MemMapFs{}
	layer := &MemMapFs{}

	if err := WriteFile(base, "base.txt", []byte("base"), 0o755); err != nil {
		t.Fatalf("Failed to write file: %s", err)
	}

	ufs := NewCopyOnWriteFs(base, layer)

	_, err := ufs.Stat("base.txt")
	if err != nil {
		t.Fatal(err)
	}
}

func TestCopyOnWriteRemoveAllBaseOnly(t *testing.T) {
	t.Parallel()

	base := NewMemMapFs()
	layer := NewMemMapFs()
	if err := base.MkdirAll("base-only/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(base, "base-only/sub/file.txt", []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(layer, "layer-only/tmp.txt", []byte("temp"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Shared directory present in both base and overlay.
	if err := WriteFile(base, "shared/base.txt", []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(layer, "shared/overlay.txt", []byte("overlay"), 0o644); err != nil {
		t.Fatal(err)
	}

	ufs := NewCopyOnWriteFs(base, layer)

	// Base-only directory cannot be removed; must return EPERM and remain intact.
	err := ufs.RemoveAll("base-only")
	if !errors.Is(err, syscall.EPERM) {
		t.Fatalf("RemoveAll(base-only) = %v, want syscall.EPERM", err)
	}
	exists, err := Exists(ufs, "base-only/sub/file.txt")
	if err != nil || !exists {
		t.Fatalf("base-only/sub/file.txt should remain visible: exists=%v, err=%v", exists, err)
	}

	// Base-only file cannot be removed either.
	err = ufs.RemoveAll("base-only/sub/file.txt")
	if !errors.Is(err, syscall.EPERM) {
		t.Fatalf("RemoveAll(base-only/sub/file.txt) = %v, want syscall.EPERM", err)
	}

	// Non-existent path returns nil (matching os.RemoveAll).
	if err := ufs.RemoveAll("does-not-exist"); err != nil {
		t.Fatalf("RemoveAll(does-not-exist) = %v, want nil", err)
	}

	// Overlay-only directory is removed cleanly.
	if err := ufs.RemoveAll("layer-only"); err != nil {
		t.Fatalf("RemoveAll(layer-only) = %v, want nil", err)
	}
	if exists, err := Exists(ufs, "layer-only"); err != nil || exists {
		t.Fatalf("layer-only should be removed: exists=%v, err=%v", exists, err)
	}

	// Shared directory removes the overlay copy while preserving base; a second call returns EPERM.
	if err := ufs.RemoveAll("shared"); err != nil {
		t.Fatalf("first RemoveAll(shared) = %v, want nil", err)
	}
	if _, err := layer.Stat("shared"); !os.IsNotExist(err) {
		t.Fatalf("shared should be removed from overlay, got err=%v", err)
	}
	if exists, err := Exists(ufs, "shared/base.txt"); err != nil || !exists {
		t.Fatalf("shared/base.txt should still exist in base: exists=%v, err=%v", exists, err)
	}
	if err := ufs.RemoveAll("shared"); !errors.Is(err, syscall.EPERM) {
		t.Fatalf("second RemoveAll(shared) = %v, want syscall.EPERM", err)
	}
}

func TestCopyOnWriteRemoveBaseOnly(t *testing.T) {
	t.Parallel()

	base := NewMemMapFs()
	layer := NewMemMapFs()
	if err := WriteFile(base, "base.txt", []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(base, "shared.txt", []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(layer, "shared.txt", []byte("overlay"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(layer, "overlay.txt", []byte("overlay"), 0o644); err != nil {
		t.Fatal(err)
	}

	ufs := NewCopyOnWriteFs(base, layer)

	if err := ufs.Remove("base.txt"); !errors.Is(err, syscall.EPERM) {
		t.Fatalf("Remove(base.txt) = %v, want syscall.EPERM", err)
	}
	if err := ufs.Remove("missing.txt"); !os.IsNotExist(err) {
		t.Fatalf("Remove(missing.txt) = %v, want not-exist error", err)
	}
	if err := ufs.Remove("overlay.txt"); err != nil {
		t.Fatalf("Remove(overlay.txt) = %v, want nil", err)
	}
	if err := ufs.Remove("shared.txt"); err != nil {
		t.Fatalf("first Remove(shared.txt) = %v, want nil", err)
	}
	if err := ufs.Remove("shared.txt"); !errors.Is(err, syscall.EPERM) {
		t.Fatalf("second Remove(shared.txt) = %v, want syscall.EPERM", err)
	}
}

func TestCopyOnWriteOpenFileExclusiveDoesNotCopyBase(t *testing.T) {
	t.Parallel()

	base := NewMemMapFs()
	layer := NewMemMapFs()
	if err := WriteFile(base, "config.txt", []byte("initial"), 0o644); err != nil {
		t.Fatal(err)
	}

	ufs := NewCopyOnWriteFs(base, layer)

	f, openErr := ufs.OpenFile("config.txt", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if f != nil {
		_ = f.Close()
	}
	if openErr == nil || !errors.Is(openErr, os.ErrExist) {
		t.Fatalf("OpenFile(O_CREATE|O_EXCL) = %v, want os.ErrExist", openErr)
	}

	// Overlay must remain untouched (no stale copy created).
	if _, err := layer.Stat("config.txt"); !os.IsNotExist(err) {
		t.Fatalf("overlay unexpectedly contains config.txt after failed O_EXCL: err=%v", err)
	}

	// Nested base-only file must also fail O_EXCL without creating parent dirs in overlay.
	if err := WriteFile(base, "nested/sub.txt", []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, openErr = ufs.OpenFile("nested/sub.txt", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if f != nil {
		_ = f.Close()
	}
	if openErr == nil || !errors.Is(openErr, os.ErrExist) {
		t.Fatalf("OpenFile(nested/sub.txt, O_CREATE|O_EXCL) = %v, want os.ErrExist", openErr)
	}
	if _, err := layer.Stat("nested"); !os.IsNotExist(err) {
		t.Fatalf("overlay unexpectedly contains nested dir after failed O_EXCL: err=%v", err)
	}

	// Subsequent base updates must remain visible through the union.
	if err := WriteFile(base, "config.txt", []byte("updated"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(ufs, "config.txt")
	if err != nil {
		t.Fatalf("ReadFile(config.txt) = %v", err)
	}
	if string(got) != "updated" {
		t.Fatalf("ReadFile(config.txt) = %q, want %q", got, "updated")
	}

	// Exclusive create of a brand-new file in a base-only directory still succeeds.
	if err := base.MkdirAll("dir", 0o755); err != nil {
		t.Fatal(err)
	}
	nf, err := ufs.OpenFile("dir/new.txt", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("OpenFile(dir/new.txt, O_CREATE|O_EXCL) = %v", err)
	}
	if _, err := nf.WriteString("fresh"); err != nil {
		_ = nf.Close()
		t.Fatal(err)
	}
	if err := nf.Close(); err != nil {
		t.Fatal(err)
	}
	got, err = ReadFile(ufs, "dir/new.txt")
	if err != nil || string(got) != "fresh" {
		t.Fatalf("ReadFile(dir/new.txt) = %q, %v; want fresh, nil", got, err)
	}
}

type closeTrackingFile struct {
	File
	onClose func()
}

func (f *closeTrackingFile) Close() error {
	err := f.File.Close()
	f.onClose()
	return err
}

type closeTrackingFs struct {
	Fs
	opened int
	closed int
}

func (f *closeTrackingFs) Open(name string) (File, error) {
	file, err := f.Fs.Open(name)
	if err != nil {
		return nil, err
	}
	f.opened++
	return &closeTrackingFile{
		File:    file,
		onClose: func() { f.closed++ },
	}, nil
}

type openErrorFs struct {
	Fs
	err error
}

func (f openErrorFs) Open(string) (File, error) {
	return nil, f.err
}

func TestCopyOnWriteOpenClosesPeerOnError(t *testing.T) {
	for _, tc := range []struct {
		name     string
		failBase bool
	}{
		{name: "base open fails", failBase: true},
		{name: "layer open fails"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := &closeTrackingFs{Fs: NewMemMapFs()}
			layer := &closeTrackingFs{Fs: NewMemMapFs()}
			if err := base.Mkdir("dir", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := layer.Mkdir("dir", 0o755); err != nil {
				t.Fatal(err)
			}

			var baseFS Fs = base
			var layerFS Fs = layer
			if tc.failBase {
				baseFS = openErrorFs{Fs: base, err: errors.New("base open failed")}
			} else {
				layerFS = openErrorFs{Fs: layer, err: errors.New("layer open failed")}
			}

			file, err := NewCopyOnWriteFs(baseFS, layerFS).Open("dir")
			if file != nil {
				_ = file.Close()
				t.Fatal("Open returned a file despite a layer failure")
			}
			if err == nil {
				t.Fatal("Open returned no error despite a layer failure")
			}

			wantBaseOpened, wantBaseClosed := 1, 1
			wantLayerOpened, wantLayerClosed := 1, 1
			if tc.failBase {
				wantBaseOpened, wantBaseClosed = 0, 0
			} else {
				wantLayerOpened, wantLayerClosed = 0, 0
			}
			if base.opened != wantBaseOpened || base.closed != wantBaseClosed {
				t.Errorf("base opened/closed = %d/%d, want %d/%d", base.opened, base.closed, wantBaseOpened, wantBaseClosed)
			}
			if layer.opened != wantLayerOpened || layer.closed != wantLayerClosed {
				t.Errorf("layer opened/closed = %d/%d, want %d/%d", layer.opened, layer.closed, wantLayerOpened, wantLayerClosed)
			}
		})
	}
}
