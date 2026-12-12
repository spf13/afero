package afero

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOpenFileAppendWrites(t *testing.T) {
	for _, backend := range []Fs{NewMemMapFs(), NewOsFs()} {
		t.Run(backend.Name(), func(t *testing.T) {
			for _, scenario := range []string{"two handles", "seek", "truncate", "writeat", "ordinary write"} {
				t.Run(scenario, func(t *testing.T) {
					name := filepath.Join(t.TempDir(), "append.txt")
					if err := WriteFile(backend, name, []byte("seed"), 0o600); err != nil {
						t.Fatal(err)
					}
					flag := os.O_RDWR | os.O_APPEND
					if scenario == "ordinary write" {
						flag = os.O_RDWR
					}
					first, err := backend.OpenFile(name, flag, 0o600)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						if err := first.Close(); err != nil {
							t.Error(err)
						}
					})
					want := "seedA"
					switch scenario {
					case "two handles":
						second, err := backend.OpenFile(name, os.O_WRONLY|os.O_APPEND, 0o600)
						if err != nil {
							t.Fatal(err)
						}
						t.Cleanup(func() {
							if err := second.Close(); err != nil {
								t.Error(err)
							}
						})
						if n, err := first.Write([]byte("A")); err != nil || n != 1 {
							t.Fatalf("first Write = %d, %v", n, err)
						}
						if n, err := second.WriteString("B"); err != nil || n != 1 {
							t.Fatalf("second WriteString = %d, %v", n, err)
						}
						if n, err := first.Write([]byte("C")); err != nil || n != 1 {
							t.Fatalf("third Write = %d, %v", n, err)
						}
						want = "seedABC"
					case "seek":
						if _, err := first.Seek(0, io.SeekStart); err != nil {
							t.Fatal(err)
						}
					case "truncate":
						// Windows denies Truncate on an append handle.
						other, err := backend.OpenFile(name, os.O_WRONLY, 0o600)
						if err != nil {
							t.Fatal(err)
						}
						err = other.Truncate(1)
						closeErr := other.Close()
						if err != nil {
							t.Fatal(err)
						}
						if closeErr != nil {
							t.Fatal(closeErr)
						}
						want = "sA"
					case "writeat":
						if n, err := first.WriteAt([]byte("X"), 0); err == nil || n != 0 {
							t.Errorf("WriteAt on append handle = %d, %v; want 0 and error", n, err)
						}
						want = "seed"
					case "ordinary write":
						if _, err := first.Seek(1, io.SeekStart); err != nil {
							t.Fatal(err)
						}
						want = "sAed"
					}
					if scenario != "two handles" && scenario != "writeat" {
						if n, err := first.WriteString("A"); err != nil || n != 1 {
							t.Fatalf("WriteString = %d, %v", n, err)
						}
					}
					data, err := ReadFile(backend, name)
					if err != nil {
						t.Fatal(err)
					}
					if string(data) != want {
						t.Errorf("content = %q; want %q", data, want)
					}
				})
			}
		})
	}
}

func TestOpenFileConcurrentAppend(t *testing.T) {
	for _, backend := range []Fs{NewMemMapFs(), NewOsFs()} {
		t.Run(backend.Name(), func(t *testing.T) {
			name := filepath.Join(t.TempDir(), "append.txt")
			if err := WriteFile(backend, name, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			const writers, records = 8, 25
			files := make([]File, writers)
			for i := range files {
				file, err := backend.OpenFile(name, os.O_WRONLY|os.O_APPEND, 0o600)
				if err != nil {
					t.Fatal(err)
				}
				files[i] = file
				t.Cleanup(func() {
					if err := file.Close(); err != nil {
						t.Error(err)
					}
				})
			}
			var wg sync.WaitGroup
			for i, file := range files {
				wg.Add(1)
				go func(id int, file File) {
					defer wg.Done()
					line := fmt.Sprintf("%d\n", id)
					for j := 0; j < records; j++ {
						if n, err := file.WriteString(line); err != nil || n != len(line) {
							t.Errorf("WriteString = %d, %v; want %d, nil", n, err, len(line))
							return
						}
					}
				}(i, file)
			}
			wg.Wait()
			data, err := ReadFile(backend, name)
			if err != nil {
				t.Fatal(err)
			}
			if len(data) != writers*records*2 {
				t.Errorf("content length = %d; want %d", len(data), writers*records*2)
			}
			for i := 0; i < writers; i++ {
				if got := strings.Count(string(data), fmt.Sprintf("%d\n", i)); got != records {
					t.Errorf("writer %d records = %d; want %d", i, got, records)
				}
			}
		})
	}
}

func TestNormalizePath(t *testing.T) {
	type test struct {
		input    string
		expected string
	}

	data := []test{
		{".", FilePathSeparator},
		{"./", FilePathSeparator},
		{"..", FilePathSeparator},
		{"../", FilePathSeparator},
		{"./..", FilePathSeparator},
		{"./../", FilePathSeparator},
	}

	for i, d := range data {
		cpath := normalizePath(d.input)
		if d.expected != cpath {
			t.Errorf("Test %d failed. Expected %q got %q", i, d.expected, cpath)
		}
	}
}

func TestPathErrors(t *testing.T) {
	path := filepath.Join(".", "some", "path")
	path2 := filepath.Join(".", "different", "path")
	fs := NewMemMapFs()
	perm := os.FileMode(0o755)
	uid := 1000
	gid := 1000

	// relevant functions:
	// func (m *MemMapFs) Chmod(name string, mode os.FileMode) error
	// func (m *MemMapFs) Chtimes(name string, atime time.Time, mtime time.Time) error
	// func (m *MemMapFs) Create(name string) (File, error)
	// func (m *MemMapFs) Mkdir(name string, perm os.FileMode) error
	// func (m *MemMapFs) MkdirAll(path string, perm os.FileMode) error
	// func (m *MemMapFs) Open(name string) (File, error)
	// func (m *MemMapFs) OpenFile(name string, flag int, perm os.FileMode) (File, error)
	// func (m *MemMapFs) Remove(name string) error
	// func (m *MemMapFs) Rename(oldname, newname string) error
	// func (m *MemMapFs) Stat(name string) (os.FileInfo, error)

	err := fs.Chmod(path, perm)
	checkPathError(t, err, "Chmod")

	err = fs.Chown(path, uid, gid)
	checkPathError(t, err, "Chown")

	err = fs.Chtimes(path, time.Now(), time.Now())
	checkPathError(t, err, "Chtimes")

	// fs.Create doesn't return an error

	err = fs.Mkdir(path2, perm)
	if err != nil {
		t.Error(err)
	}
	err = fs.Mkdir(path2, perm)
	checkPathError(t, err, "Mkdir")

	err = fs.MkdirAll(path2, perm)
	if err != nil {
		t.Error("MkdirAll:", err)
	}

	_, err = fs.Open(path)
	checkPathError(t, err, "Open")

	_, err = fs.OpenFile(path, os.O_RDWR, perm)
	checkPathError(t, err, "OpenFile")

	err = fs.Remove(path)
	checkPathError(t, err, "Remove")

	err = fs.RemoveAll(path)
	if err != nil {
		t.Error("RemoveAll:", err)
	}

	err = fs.Rename(path, path2)
	checkPathError(t, err, "Rename")

	_, err = fs.Stat(path)
	checkPathError(t, err, "Stat")
}

func checkPathError(t *testing.T, err error, op string) {
	pathErr, ok := err.(*os.PathError)
	if !ok {
		t.Error(op+":", err, "is not a os.PathError")
		return
	}
	_, ok = pathErr.Err.(*os.PathError)
	if ok {
		t.Error(op+":", err, "contains another os.PathError")
	}
}

// Ensure os.O_EXCL is correctly handled.
func TestOpenFileExcl(t *testing.T) {
	const fileName = "/myFileTest"
	const fileMode = os.FileMode(0o765)

	fs := NewMemMapFs()

	// First creation should succeed.
	f, err := fs.OpenFile(fileName, os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		t.Errorf("OpenFile Create Excl failed: %s", err)
		return
	}
	f.Close()

	// Second creation should fail.
	_, err = fs.OpenFile(fileName, os.O_CREATE|os.O_EXCL, fileMode)
	if err == nil {
		t.Errorf("OpenFile Create Excl should have failed, but it didn't")
	}
	checkPathError(t, err, "Open")
}

// Ensure Permissions are set on OpenFile/Mkdir/MkdirAll
func TestPermSet(t *testing.T) {
	const fileName = "/myFileTest"
	const dirPath = "/myDirTest"
	const dirPathAll = "/my/path/to/dir"

	const fileMode = os.FileMode(0o765)
	// directories will also have the directory bit set
	const dirMode = fileMode | os.ModeDir

	fs := NewMemMapFs()

	// Test Openfile
	f, err := fs.OpenFile(fileName, os.O_CREATE, fileMode)
	if err != nil {
		t.Errorf("OpenFile Create failed: %s", err)
		return
	}
	f.Close()

	s, err := fs.Stat(fileName)
	if err != nil {
		t.Errorf("Stat failed: %s", err)
		return
	}
	if s.Mode().String() != fileMode.String() {
		t.Errorf("Permissions Incorrect: %s != %s", s.Mode().String(), fileMode.String())
		return
	}

	// Test Mkdir
	err = fs.Mkdir(dirPath, dirMode)
	if err != nil {
		t.Errorf("MkDir Create failed: %s", err)
		return
	}
	s, err = fs.Stat(dirPath)
	if err != nil {
		t.Errorf("Stat failed: %s", err)
		return
	}
	// sets File
	if s.Mode().String() != dirMode.String() {
		t.Errorf("Permissions Incorrect: %s != %s", s.Mode().String(), dirMode.String())
		return
	}

	// Test MkdirAll
	err = fs.MkdirAll(dirPathAll, dirMode)
	if err != nil {
		t.Errorf("MkDir Create failed: %s", err)
		return
	}
	s, err = fs.Stat(dirPathAll)
	if err != nil {
		t.Errorf("Stat failed: %s", err)
		return
	}
	if s.Mode().String() != dirMode.String() {
		t.Errorf("Permissions Incorrect: %s != %s", s.Mode().String(), dirMode.String())
		return
	}
}

// Fails if multiple file objects use the same file.at counter in MemMapFs
func TestMultipleOpenFiles(t *testing.T) {
	defer removeAllTestFiles(t)
	const fileName = "afero-demo2.txt"

	data := make([][]byte, len(Fss))

	for i, fs := range Fss {
		dir := testDir(fs)
		path := filepath.Join(dir, fileName)
		fh1, err := fs.Create(path)
		if err != nil {
			t.Error("fs.Create failed: " + err.Error())
		}
		_, err = fh1.Write([]byte("test"))
		if err != nil {
			t.Error("fh.Write failed: " + err.Error())
		}
		_, err = fh1.Seek(0, io.SeekStart)
		if err != nil {
			t.Error(err)
		}

		fh2, err := fs.OpenFile(path, os.O_RDWR, 0o777)
		if err != nil {
			t.Error("fs.OpenFile failed: " + err.Error())
		}
		_, err = fh2.Seek(0, io.SeekEnd)
		if err != nil {
			t.Error(err)
		}
		_, err = fh2.Write([]byte("data"))
		if err != nil {
			t.Error(err)
		}
		err = fh2.Close()
		if err != nil {
			t.Error(err)
		}

		_, err = fh1.Write([]byte("data"))
		if err != nil {
			t.Error(err)
		}
		err = fh1.Close()
		if err != nil {
			t.Error(err)
		}
		// the file now should contain "datadata"
		data[i], err = ReadFile(fs, path)
		if err != nil {
			t.Error(err)
		}
	}

	for i, fs := range Fss {
		if i == 0 {
			continue
		}
		if string(data[0]) != string(data[i]) {
			t.Errorf("%s and %s don't behave the same\n"+
				"%s: \"%s\"\n%s: \"%s\"\n",
				Fss[0].Name(), fs.Name(), Fss[0].Name(), data[0], fs.Name(), data[i])
		}
	}
}

// Test if file.Write() fails when opened as read only
func TestReadOnly(t *testing.T) {
	defer removeAllTestFiles(t)
	const fileName = "afero-demo.txt"

	for _, fs := range Fss {
		dir := testDir(fs)
		path := filepath.Join(dir, fileName)

		f, err := fs.Create(path)
		if err != nil {
			t.Error(fs.Name()+":", "fs.Create failed: "+err.Error())
		}
		_, err = f.Write([]byte("test"))
		if err != nil {
			t.Error(fs.Name()+":", "Write failed: "+err.Error())
		}
		f.Close()

		f, err = fs.Open(path)
		if err != nil {
			t.Error("fs.Open failed: " + err.Error())
		}
		_, err = f.Write([]byte("data"))
		if err == nil {
			t.Error(fs.Name()+":", "No write error")
		}
		f.Close()

		f, err = fs.OpenFile(path, os.O_RDONLY, 0o644)
		if err != nil {
			t.Error("fs.Open failed: " + err.Error())
		}
		_, err = f.Write([]byte("data"))
		if err == nil {
			t.Error(fs.Name()+":", "No write error")
		}
		f.Close()
	}
}

func TestWriteCloseTime(t *testing.T) {
	defer removeAllTestFiles(t)
	const fileName = "afero-demo.txt"

	for _, fs := range Fss {
		dir := testDir(fs)
		path := filepath.Join(dir, fileName)

		f, err := fs.Create(path)
		if err != nil {
			t.Error(fs.Name()+":", "fs.Create failed: "+err.Error())
		}
		f.Close()

		f, err = fs.Create(path)
		if err != nil {
			t.Error(fs.Name()+":", "fs.Create failed: "+err.Error())
		}
		fi, err := f.Stat()
		if err != nil {
			t.Error(fs.Name()+":", "Stat failed: "+err.Error())
		}
		timeBefore := fi.ModTime()

		// sorry for the delay, but we have to make sure time advances,
		// also on non Un*x systems...
		switch runtime.GOOS {
		case "windows":
			time.Sleep(2 * time.Second)
		case "darwin":
			time.Sleep(1 * time.Second)
		default: // depending on the FS, this may work with < 1 second, on my old ext3 it does not
			time.Sleep(1 * time.Second)
		}

		_, err = f.Write([]byte("test"))
		if err != nil {
			t.Error(fs.Name()+":", "Write failed: "+err.Error())
		}
		f.Close()
		fi, err = fs.Stat(path)
		if err != nil {
			t.Error(fs.Name()+":", "fs.Stat failed: "+err.Error())
		}
		if fi.ModTime().Equal(timeBefore) {
			t.Error(fs.Name()+":", "ModTime was not set on Close()")
		}
	}
}

// This test should be run with the race detector on:
// go test -race -v -timeout 10s -run TestRacingDeleteAndClose
func TestRacingDeleteAndClose(t *testing.T) {
	fs := NewMemMapFs()
	pathname := "testfile"
	f, err := fs.Create(pathname)
	if err != nil {
		t.Fatal(err)
	}

	in := make(chan bool)

	go func() {
		<-in
		f.Close()
	}()
	go func() {
		<-in
		fs.Remove(pathname)
	}()
	close(in)
}

// This test should be run with the race detector on:
// go test -run TestMemFsDataRace -race
func TestMemFsDataRace(t *testing.T) {
	const dir = "test_dir"
	fs := NewMemMapFs()

	if err := fs.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}

	const n = 1000
	done := make(chan struct{})

	go func() {
		defer close(done)
		for i := 0; i < n; i++ {
			fname := filepath.Join(dir, fmt.Sprintf("%d.txt", i))
			if err := WriteFile(fs, fname, []byte(""), 0o777); err != nil {
				panic(err)
			}
			if err := fs.Remove(fname); err != nil {
				panic(err)
			}
		}
	}()

loop:
	for {
		select {
		case <-done:
			break loop
		default:
			_, err := ReadDir(fs, dir)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

// root is a directory
func TestMemFsRootDirMode(t *testing.T) {
	t.Parallel()

	fs := NewMemMapFs()
	info, err := fs.Stat("/")
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Error("should be a directory")
	}
	if !info.Mode().IsDir() {
		t.Errorf("FileMode is not directory, is %s", info.Mode().String())
	}
}

// MkdirAll creates intermediate directories with correct mode
func TestMemFsMkdirAllMode(t *testing.T) {
	t.Parallel()

	fs := NewMemMapFs()
	err := fs.MkdirAll("/a/b/c", 0o755)
	if err != nil {
		t.Fatal(err)
	}
	info, err := fs.Stat("/a")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsDir() {
		t.Error("/a: mode is not directory")
	}
	if !info.ModTime().After(time.Now().Add(-1 * time.Hour)) {
		t.Errorf("/a: mod time not set, got %s", info.ModTime())
	}
	if info.Mode() != os.FileMode(os.ModeDir|0o755) {
		t.Errorf("/a: wrong permissions, expected drwxr-xr-x, got %s", info.Mode())
	}
	info, err = fs.Stat("/a/b")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsDir() {
		t.Error("/a/b: mode is not directory")
	}
	if info.Mode() != os.FileMode(os.ModeDir|0o755) {
		t.Errorf("/a/b: wrong permissions, expected drwxr-xr-x, got %s", info.Mode())
	}
	if !info.ModTime().After(time.Now().Add(-1 * time.Hour)) {
		t.Errorf("/a/b: mod time not set, got %s", info.ModTime())
	}
	info, err = fs.Stat("/a/b/c")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsDir() {
		t.Error("/a/b/c: mode is not directory")
	}
	if info.Mode() != os.FileMode(os.ModeDir|0o755) {
		t.Errorf("/a/b/c: wrong permissions, expected drwxr-xr-x, got %s", info.Mode())
	}
	if !info.ModTime().After(time.Now().Add(-1 * time.Hour)) {
		t.Errorf("/a/b/c: mod time not set, got %s", info.ModTime())
	}
}

// MkdirAll does not change permissions of already-existing directories
func TestMemFsMkdirAllNoClobber(t *testing.T) {
	t.Parallel()

	fs := NewMemMapFs()
	err := fs.MkdirAll("/a/b/c", 0o755)
	if err != nil {
		t.Fatal(err)
	}
	info, err := fs.Stat("/a/b")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != os.FileMode(os.ModeDir|0o755) {
		t.Errorf("/a/b: wrong permissions, expected drwxr-xr-x, got %s", info.Mode())
	}
	err = fs.MkdirAll("/a/b/c/d/e/f", 0o710)
	// '/a/b' is unchanged
	if err != nil {
		t.Fatal(err)
	}
	info, err = fs.Stat("/a/b")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != os.FileMode(os.ModeDir|0o755) {
		t.Errorf("/a/b: wrong permissions, expected drwxr-xr-x, got %s", info.Mode())
	}
	// new directories created with proper permissions
	info, err = fs.Stat("/a/b/c/d")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != os.FileMode(os.ModeDir|0o710) {
		t.Errorf("/a/b/c/d: wrong permissions, expected drwx--x---, got %s", info.Mode())
	}
	info, err = fs.Stat("/a/b/c/d/e")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != os.FileMode(os.ModeDir|0o710) {
		t.Errorf("/a/b/c/d/e: wrong permissions, expected drwx--x---, got %s", info.Mode())
	}
	info, err = fs.Stat("/a/b/c/d/e/f")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != os.FileMode(os.ModeDir|0o710) {
		t.Errorf("/a/b/c/d/e/f: wrong permissions, expected drwx--x---, got %s", info.Mode())
	}
}

func TestMemFsDirMode(t *testing.T) {
	fs := NewMemMapFs()
	err := fs.Mkdir("/testDir1", 0o644)
	if err != nil {
		t.Error(err)
	}
	err = fs.MkdirAll("/sub/testDir2", 0o644)
	if err != nil {
		t.Error(err)
	}
	info, err := fs.Stat("/testDir1")
	if err != nil {
		t.Error(err)
	}
	if !info.IsDir() {
		t.Error("should be a directory")
	}
	if !info.Mode().IsDir() {
		t.Error("FileMode is not directory")
	}
	info, err = fs.Stat("/sub/testDir2")
	if err != nil {
		t.Error(err)
	}
	if !info.IsDir() {
		t.Error("should be a directory")
	}
	if !info.Mode().IsDir() {
		t.Error("FileMode is not directory")
	}
}

func TestMemFsUnexpectedEOF(t *testing.T) {
	t.Parallel()

	fs := NewMemMapFs()

	if err := WriteFile(fs, "file.txt", []byte("abc"), 0o777); err != nil {
		t.Fatal(err)
	}

	f, err := fs.Open("file.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Seek beyond the end.
	_, err = f.Seek(512, 0)
	if err != nil {
		t.Fatal(err)
	}

	buff := make([]byte, 256)
	_, err = io.ReadAtLeast(f, buff, 256)

	if err != io.ErrUnexpectedEOF {
		t.Fatal("Expected ErrUnexpectedEOF")
	}
}

func TestMemFsChmod(t *testing.T) {
	t.Parallel()

	fs := NewMemMapFs()
	const file = "hello"
	if err := fs.Mkdir(file, 0o700); err != nil {
		t.Fatal(err)
	}

	info, err := fs.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().String() != "drwx------" {
		t.Fatal("mkdir failed to create a directory: mode =", info.Mode())
	}

	err = fs.Chmod(file, 0)
	if err != nil {
		t.Error("Failed to run chmod:", err)
	}

	info, err = fs.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().String() != "d---------" {
		t.Error("chmod should not change file type. New mode =", info.Mode())
	}
}

// can't use Mkdir to get around which permissions we're allowed to set
func TestMemFsMkdirModeIllegal(t *testing.T) {
	t.Parallel()

	fs := NewMemMapFs()
	err := fs.Mkdir("/a", os.ModeSocket|0o755)
	if err != nil {
		t.Fatal(err)
	}
	info, err := fs.Stat("/a")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != os.FileMode(os.ModeDir|0o755) {
		t.Fatalf("should not be able to use Mkdir to set illegal mode: %s", info.Mode().String())
	}
}

// can't use OpenFile to get around which permissions we're allowed to set
func TestMemFsOpenFileModeIllegal(t *testing.T) {
	t.Parallel()

	fs := NewMemMapFs()
	file, err := fs.OpenFile("/a", os.O_CREATE, os.ModeSymlink|0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	info, err := fs.Stat("/a")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode() != os.FileMode(0o644) {
		t.Fatalf("should not be able to use OpenFile to set illegal mode: %s", info.Mode().String())
	}
}

// LstatIfPossible should always return false, since MemMapFs does not
// support symlinks.
func TestMemFsLstatIfPossible(t *testing.T) {
	t.Parallel()

	fs := NewMemMapFs()

	// We assert that fs implements Lstater
	fsAsserted, ok := fs.(Lstater)
	if !ok {
		t.Fatalf("The filesytem does not implement Lstater")
	}

	file, err := fs.OpenFile("/a.txt", os.O_CREATE, 0o644)
	if err != nil {
		t.Fatalf("Error when opening file: %v", err)
	}
	defer file.Close()

	_, lstatCalled, err := fsAsserted.LstatIfPossible("/a.txt")
	if err != nil {
		t.Fatalf("Function returned err: %v", err)
	}
	if lstatCalled {
		t.Fatalf("Function indicated lstat was called. This should never be true.")
	}
}

func TestMemMapFsConfurrentMkdir(t *testing.T) {
	const dir = "test_dir"
	const n = 1000
	mfs := NewMemMapFs().(*MemMapFs)

	allFilePaths := make([]string, 0, n)

	// run concurrency test
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		fp := filepath.Join(
			dir,
			fmt.Sprintf("%02d", n%10),
			fmt.Sprintf("%d.txt", i),
		)
		allFilePaths = append(allFilePaths, fp)

		wg.Add(1)
		go func() {
			defer wg.Done()

			if err := mfs.MkdirAll(filepath.Dir(fp), 0o755); err != nil {
				t.Error(err)
			}

			wt, err := mfs.Create(fp)
			if err != nil {
				t.Error(err)
			}
			defer func() {
				if err := wt.Close(); err != nil {
					t.Error(err)
				}
			}()

			// write 30 bytes
			for j := 0; j < 10; j++ {
				_, err := wt.Write([]byte("000"))
				if err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()

	// Test1: find all files by full path access
	for _, fp := range allFilePaths {
		info, err := mfs.Stat(fp)
		if err != nil {
			t.Error(err)
		}

		if info.Size() != 30 {
			t.Errorf("file size should be 30, but got %d", info.Size())
		}

	}

	// Test2: find all files by walk
	foundFiles := make([]string, 0, n)
	wErr := Walk(mfs, dir, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			t.Error(err)
		}
		if info.IsDir() {
			return nil // skip dir
		}
		if strings.HasSuffix(info.Name(), ".txt") {
			foundFiles = append(foundFiles, path)
		}
		return nil
	})
	if wErr != nil {
		t.Error(wErr)
	}
	if len(foundFiles) != n {
		t.Errorf("found %d files, but expect %d", len(foundFiles), n)
	}
}

func TestMemFsRenameDir(t *testing.T) {
	const srcPath = "/src"
	const dstPath = "/dst"
	const subDir = "dir"
	const subFile = "file.txt"

	fs := NewMemMapFs()

	err := fs.MkdirAll(srcPath+FilePathSeparator+subDir, 0o777)
	if err != nil {
		t.Fatalf("MkDirAll failed: %s", err)
	}

	f, err := fs.Create(srcPath + FilePathSeparator + subFile)
	if err != nil {
		t.Fatalf("Create failed: %s", err)
	}
	if err = f.Close(); err != nil {
		t.Fatalf("Close failed: %s", err)
	}

	err = fs.Rename(srcPath, dstPath)
	if err != nil {
		t.Fatalf("Rename failed: %s", err)
	}

	_, err = fs.Stat(srcPath + FilePathSeparator + subDir)
	if err == nil {
		t.Fatalf("SubDir still exists in the source dir")
	}

	_, err = fs.Stat(srcPath + FilePathSeparator + subFile)
	if err == nil {
		t.Fatalf("SubFile still exists in the source dir")
	}

	_, err = fs.Stat(dstPath + FilePathSeparator + subDir)
	if err != nil {
		t.Fatalf("SubDir stat in the destination dir: %s", err)
	}

	_, err = fs.Stat(dstPath + FilePathSeparator + subFile)
	if err != nil {
		t.Fatalf("SubFile stat in the destination dir: %s", err)
	}

	err = fs.Mkdir(srcPath, 0o777)
	if err != nil {
		t.Fatalf("Cannot recreate the source dir: %s", err)
	}

	err = fs.Mkdir(srcPath+FilePathSeparator+subDir, 0o777)
	if err != nil {
		t.Errorf("Cannot recreate the subdir in the source dir: %s", err)
	}
}

func TestMemMapFsRename(t *testing.T) {
	t.Parallel()

	fs := &MemMapFs{}
	tDir := testDir(fs)
	rFrom := "/renamefrom"
	rTo := "/renameto"
	rExists := "/renameexists"

	type test struct {
		dirs   []string
		from   string
		to     string
		exists string
	}

	parts := strings.Split(tDir, "/")
	root := "/"
	if len(parts) > 1 {
		root = filepath.Join("/", parts[1])
	}

	testData := make([]test, 0, len(parts))

	i := len(parts)
	for i > 0 {
		prefix := strings.Join(parts[:i], "/")
		suffix := strings.Join(parts[i:], "/")
		testData = append(testData, test{
			dirs: []string{
				filepath.Join(prefix, rFrom, suffix),
				filepath.Join(prefix, rExists, suffix),
			},
			from:   filepath.Join(prefix, rFrom),
			to:     filepath.Join(prefix, rTo),
			exists: filepath.Join(prefix, rExists),
		})
		i--
	}

	for _, data := range testData {
		err := fs.RemoveAll(root)
		if err != nil {
			t.Fatalf("%s: RemoveAll %q failed: %v", fs.Name(), root, err)
		}

		for _, dir := range data.dirs {
			err = fs.MkdirAll(dir, os.FileMode(0o775))
			if err != nil {
				t.Fatalf("%s: MkdirAll %q failed: %v", fs.Name(), dir, err)
			}
		}

		dataCnt := len(fs.getData())
		err = fs.Rename(data.from, data.to)
		if err != nil {
			t.Fatalf("%s: rename %q, %q failed: %v", fs.Name(), data.from, data.to, err)
		}
		err = fs.Mkdir(data.from, os.FileMode(0o775))
		if err != nil {
			t.Fatalf("%s: Mkdir %q failed: %v", fs.Name(), data.from, err)
		}

		err = fs.Rename(data.from, data.exists)
		if err != nil {
			t.Errorf("%s: rename %q, %q failed: %v", fs.Name(), data.from, data.exists, err)
		}

		for p := range fs.getData() {
			if strings.Contains(p, data.from) {
				t.Errorf("File was not renamed to renameto: %v", p)
			}
		}

		_, err = fs.Stat(data.to)
		if err != nil {
			t.Errorf("%s: stat %q failed: %v", fs.Name(), data.to, err)
		}

		if dataCnt != len(fs.getData()) {
			t.Errorf("invalid data len: expected %v, get %v", dataCnt, len(fs.getData()))
		}
	}
}

func TestMemMapFsDoubleClose(t *testing.T) {
	fs := NewMemMapFs()
	f, err := fs.Create("double-close-test.txt")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := f.Close(); err == nil {
		t.Fatal("second Close: expected error, got nil")
	}
}

func TestMemFsMkDir(t *testing.T) {
	t.Parallel()

	fs := NewMemMapFs()

	// Creating a folder at "dir" or "/dir" or "./dir" should create the 'dir' directory at root
	err := fs.Mkdir("a", 0o777)
	if err != nil {
		t.Fatalf("MkDir failed: %s", err)
	}

	err = fs.Mkdir("/b", 0o777)
	if err != nil {
		t.Fatalf("MkDir failed: %s", err)
	}

	err = fs.Mkdir("./c", 0o777)
	if err != nil {
		t.Fatalf("MkDir failed: %s", err)
	}

	// Listing root should return all folders
	files, err := ReadDir(fs, "/")
	if err != nil {
		t.Fatalf("ReadDir failed: %s", err)
	}

	if len(files) != 3 {
		t.Fatalf("Expected 3 files, got %d", len(files))
	}

	var foundA, foundB, foundC bool
	for _, file := range files {
		if !file.IsDir() {
			t.Fatalf("Expected to find a directory not a file: %s", file.Name())
		}
		if file.Name() == "a" {
			foundA = true
		} else if file.Name() == "b" {
			foundB = true
		} else if file.Name() == "c" {
			foundC = true
		}
	}

	if !foundA || !foundB || !foundC {
		t.Fatalf("Expected to find all files, but didn't")
	}
}

func TestMemFsCreateFileNested(t *testing.T) {
	t.Parallel()

	fs := NewMemMapFs()

	err := fs.Mkdir("dir", 0o777)
	if err != nil {
		t.Fatalf("MkDir failed: %s", err)
	}

	// Creating a file at "dir/a.txt" or "/dir/a.txt" or "./dir/a.txt" should create in the dir directory
	err = WriteFile(fs, "dir/a.txt", []byte("test"), 0o777)
	if err != nil {
		t.Fatalf("WriteFile failed: %s", err)
	}

	err = WriteFile(fs, "/dir/b.txt", []byte("test"), 0o777)
	if err != nil {
		t.Fatalf("WriteFile failed: %s", err)
	}

	err = WriteFile(fs, "./dir/c.txt", []byte("test"), 0o777)
	if err != nil {
		t.Fatalf("WriteFile failed: %s", err)
	}

	// Listing dir should return all the files
	files, err := ReadDir(fs, "/dir")
	if err != nil {
		t.Fatalf("ReadDir failed: %s", err)
	}

	if len(files) != 3 {
		t.Fatalf("Expected 3 files, got %d", len(files))
	}

	var foundA, foundB, foundC bool
	for _, file := range files {
		if file.Name() == "a.txt" {
			foundA = true
		} else if file.Name() == "b.txt" {
			foundB = true
		} else if file.Name() == "c.txt" {
			foundC = true
		}
	}

	if !foundA || !foundB || !foundC {
		t.Fatalf("Expected to find all files, but didn't")
	}
}

func TestMemMapFsPermissionChecks(t *testing.T) {
	// Verify that MemMapFs.Open checks file permissions, matching
	// real filesystem behavior.
	// See https://github.com/spf13/afero/issues/150
	fs := &MemMapFs{}

	// Create a file (should get default 0666 permission).
	f, err := fs.Create("/test.txt")
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("hello")
	f.Close()

	info, err := fs.Stat("/test.txt")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o666 {
		t.Fatalf("expected default permission 0666, got %o", info.Mode().Perm())
	}

	// File should be readable.
	f, err = fs.Open("/test.txt")
	if err != nil {
		t.Fatalf("Open should succeed with 0666 permissions: %v", err)
	}
	f.Close()

	// Chmod to 0 (no permissions).
	err = fs.Chmod("/test.txt", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Open for reading should fail.
	_, err = fs.Open("/test.txt")
	if err == nil {
		t.Fatal("Open should fail with 0 permissions")
	}
	if !os.IsPermission(err) {
		t.Fatalf("expected permission error, got: %v", err)
	}

	// OpenFile for writing should also fail.
	_, err = fs.OpenFile("/test.txt", os.O_WRONLY, 0)
	if err == nil {
		t.Fatal("OpenFile (write) should fail with 0 permissions")
	}
	if !os.IsPermission(err) {
		t.Fatalf("expected permission error, got: %v", err)
	}

	// Chmod to 0444 (read-only).
	err = fs.Chmod("/test.txt", 0o444)
	if err != nil {
		t.Fatal(err)
	}

	// Open for reading should succeed.
	f, err = fs.Open("/test.txt")
	if err != nil {
		t.Fatalf("Open should succeed with 0444 permissions: %v", err)
	}
	f.Close()

	// OpenFile for writing should fail.
	_, err = fs.OpenFile("/test.txt", os.O_WRONLY, 0)
	if err == nil {
		t.Fatal("OpenFile (write) should fail with 0444 permissions")
	}
	if !os.IsPermission(err) {
		t.Fatalf("expected permission error, got: %v", err)
	}

	// Chmod to 0222 (write-only).
	err = fs.Chmod("/test.txt", 0o222)
	if err != nil {
		t.Fatal(err)
	}

	// Open for reading should fail.
	_, err = fs.Open("/test.txt")
	if err == nil {
		t.Fatal("Open (read) should fail with 0222 permissions")
	}
	if !os.IsPermission(err) {
		t.Fatalf("expected permission error, got: %v", err)
	}
}

func TestEmptyWritePastEnd(t *testing.T) {
	for _, fs := range []Fs{NewMemMapFs(), NewOsFs()} {
		t.Run(fs.Name(), func(t *testing.T) {
			for _, at := range []bool{false, true} {
				t.Run(fmt.Sprintf("WriteAt=%t", at), func(t *testing.T) {
					name := filepath.Join(t.TempDir(), "file")
					if err := WriteFile(fs, name, []byte("original"), 0o600); err != nil {
						t.Fatal(err)
					}
					f, err := fs.OpenFile(name, os.O_RDWR, 0o600)
					if err != nil {
						t.Fatal(err)
					}
					defer f.Close()
					if _, err := f.Seek(100, io.SeekStart); err != nil {
						t.Fatal(err)
					}
					var n int
					if at {
						n, err = f.WriteAt(nil, 100)
					} else {
						n, err = f.Write([]byte{})
					}
					if n != 0 || err != nil {
						t.Fatalf("empty write = %d, %v", n, err)
					}
					info, err := f.Stat()
					if err != nil {
						t.Fatal(err)
					}
					if info.Size() != 8 {
						t.Errorf("size = %d; want 8", info.Size())
					}
					pos, err := f.Seek(0, io.SeekCurrent)
					if err != nil || pos != 100 {
						t.Errorf("position = %d, %v; want 100", pos, err)
					}
					content, err := ReadFile(fs, name)
					if err != nil || string(content) != "original" {
						t.Errorf("content = %q, %v; want original", content, err)
					}
				})
			}
		})
	}
}

func TestMemMapFsFileNameKeepsRelativeName(t *testing.T) {
	fs := NewMemMapFs()
	f, err := fs.Create("foo/bar.txt")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if f.Name() != filepath.Join("foo", "bar.txt") {
		t.Fatalf("got %q", f.Name())
	}
	for _, name := range []string{"foo/bar.txt", "/foo/bar.txt"} {
		f, err := fs.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		if f.Name() != filepath.Clean(name) {
			t.Fatalf("got %q, want %q", f.Name(), filepath.Clean(name))
		}
	}
}

func TestMemMapFsRenameConcurrentSameSource(t *testing.T) {
	t.Parallel()

	const (
		iterations = 50
		workers    = 32
	)

	for iter := range iterations {
		fs := NewMemMapFs()
		if err := fs.MkdirAll("/src/nested", 0o755); err != nil {
			t.Fatalf("iter %d: MkdirAll src: %v", iter, err)
		}
		if err := WriteFile(fs, "/src/nested/file.txt", []byte("payload"), 0o644); err != nil {
			t.Fatalf("iter %d: WriteFile: %v", iter, err)
		}
		for w := range workers {
			if err := fs.MkdirAll(fmt.Sprintf("/dst-%d", w), 0o755); err != nil {
				t.Fatalf("iter %d: MkdirAll dst-%d: %v", iter, w, err)
			}
		}

		start := make(chan struct{})
		errs := make([]error, workers)
		var wg sync.WaitGroup
		for w := range workers {
			wg.Go(func() {
				<-start
				errs[w] = fs.Rename("/src", fmt.Sprintf("/dst-%d/moved", w))
			})
		}
		close(start)
		wg.Wait()

		winner := -1
		for w, err := range errs {
			if err == nil {
				if winner != -1 {
					t.Fatalf(
						"iter %d: multiple concurrent renames succeeded: %d and %d",
						iter,
						winner,
						w,
					)
				}
				winner = w
				continue
			}
			if !os.IsNotExist(err) {
				t.Fatalf("iter %d: worker %d unexpected error: %v", iter, w, err)
			}
		}
		if winner == -1 {
			t.Fatalf("iter %d: expected exactly one winning rename, got none", iter)
		}

		if _, err := fs.Stat("/src"); !os.IsNotExist(err) {
			t.Fatalf("iter %d: source /src still exists after rename: %v", iter, err)
		}
		got, err := ReadFile(fs, fmt.Sprintf("/dst-%d/moved/nested/file.txt", winner))
		if err != nil {
			t.Fatalf("iter %d: ReadFile winner descendant: %v", iter, err)
		}
		if string(got) != "payload" {
			t.Fatalf("iter %d: winner payload = %q, want %q", iter, got, "payload")
		}

		// Verify parent directory listings are consistent.
		winnerEntries, err := ReadDir(fs, fmt.Sprintf("/dst-%d", winner))
		if err != nil {
			t.Fatalf("iter %d: ReadDir winner parent: %v", iter, err)
		}
		if len(winnerEntries) != 1 || winnerEntries[0].Name() != "moved" {
			t.Fatalf("iter %d: winner parent entries = %v, want [moved]", iter, winnerEntries)
		}
		for w := range workers {
			if w == winner {
				continue
			}
			entries, err := ReadDir(fs, fmt.Sprintf("/dst-%d", w))
			if err != nil {
				t.Fatalf("iter %d: ReadDir loser parent dst-%d: %v", iter, w, err)
			}
			if len(entries) != 0 {
				t.Fatalf(
					"iter %d: loser parent dst-%d unexpectedly has %d entries",
					iter,
					w,
					len(entries),
				)
			}
		}
	}
}
