package afero

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/spf13/afero/internal/common"
)

//go:embed internal/common
var testEmbedFS embed.FS

type partialReadFS struct {
	Fs
}

func (f partialReadFS) Open(name string) (File, error) {
	file, err := f.Fs.Open(name)
	if err != nil {
		return nil, err
	}
	return partialReadFile{File: file}, nil
}

type partialReadFile struct {
	File
}

func (f partialReadFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	if err != nil {
		return n, err
	}
	return n, io.ErrUnexpectedEOF
}

func TestIOFSReadFilePreservesPartialData(t *testing.T) {
	t.Parallel()

	const (
		name = "partial.txt"
		want = "file prefix"
	)
	mem := NewMemMapFs()
	if err := WriteFile(mem, name, []byte(want), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := fs.ReadFile(NewIOFS(partialReadFS{Fs: mem}), name)
	var pathErr *fs.PathError
	if !errors.Is(err, io.ErrUnexpectedEOF) || !errors.As(err, &pathErr) ||
		pathErr.Op != "readfile" || pathErr.Path != name {
		t.Errorf("ReadFile error = %v, want readfile PathError wrapping unexpected EOF", err)
	}
	if string(got) != want {
		t.Errorf("ReadFile data = %q, want %q", got, want)
	}
}

func TestIOFS(t *testing.T) {
	if runtime.GOOS == "windows" {
		// TODO(bep): some of the "bad path" tests in fstest.TestFS fail on Windows
		t.Skip("Skipping on Windows")
	}
	t.Parallel()

	t.Run("use MemMapFs", func(t *testing.T) {
		mmfs := NewMemMapFs()

		err := mmfs.MkdirAll("dir1/dir2", os.ModePerm)
		if err != nil {
			t.Fatal("MkdirAll failed:", err)
		}

		f, err := mmfs.OpenFile("dir1/dir2/test.txt", os.O_RDWR|os.O_CREATE, os.ModePerm)
		if err != nil {
			t.Fatal("OpenFile (O_CREATE) failed:", err)
		}

		_, err = f.WriteString("a")
		if err != nil {
			t.Fatal("WriteString failed:", err)
		}

		err = f.Close()
		if err != nil {
			t.Fatal("Close failed:", err)
		}

		if err := fstest.TestFS(NewIOFS(mmfs), "dir1/dir2/test.txt"); err != nil {
			t.Error(err)
		}
	})

	t.Run("use OsFs", func(t *testing.T) {
		osfs := NewBasePathFs(NewOsFs(), t.TempDir())

		err := osfs.MkdirAll("dir1/dir2", os.ModePerm)
		if err != nil {
			t.Fatal("MkdirAll failed:", err)
		}

		f, err := osfs.OpenFile("dir1/dir2/test.txt", os.O_RDWR|os.O_CREATE, os.ModePerm)
		if err != nil {
			t.Fatal("OpenFile (O_CREATE) failed:", err)
		}

		f.Close()

		if err := fstest.TestFS(NewIOFS(osfs), "dir1/dir2/test.txt"); err != nil {
			t.Error(err)
		}
	})

	t.Run("use OsRootFs", func(t *testing.T) {
		osrootfs, err := OpenRoot(t.TempDir())
		if err != nil {
			t.Fatal("OpenRoot failed:", err)
		}
		defer osrootfs.Close()

		if err := osrootfs.MkdirAll("dir1/dir2", os.ModePerm); err != nil {
			t.Fatal("MkdirAll failed:", err)
		}
		f, err := osrootfs.OpenFile("dir1/dir2/test.txt", os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			t.Fatal("OpenFile (O_CREATE) failed:", err)
		}
		if _, err := f.WriteString("hello"); err != nil {
			f.Close()
			t.Fatal("WriteString failed:", err)
		}
		if err := f.Close(); err != nil {
			t.Fatal("Close failed:", err)
		}
		if err := osrootfs.SymlinkIfPossible("dir2/test.txt", "dir1/link.txt"); err != nil {
			t.Fatal("SymlinkIfPossible failed:", err)
		}

		if err := fstest.TestFS(
			NewIOFS(osrootfs),
			"dir1/dir2/test.txt",
			"dir1/link.txt",
		); err != nil {
			t.Error(err)
		}
	})
}

func TestIOFSNativeDirEntryWhenPossible(t *testing.T) {
	t.Parallel()

	osfs := NewBasePathFs(NewOsFs(), t.TempDir())

	err := osfs.MkdirAll("dir1/dir2", os.ModePerm)
	if err != nil {
		t.Fatal(err)
	}

	const numFiles = 10

	var fileNumbers []int
	for i := 0; i < numFiles; i++ {
		fileNumbers = append(fileNumbers, i)
	}
	rand.Shuffle(len(fileNumbers), func(i, j int) {
		fileNumbers[i], fileNumbers[j] = fileNumbers[j], fileNumbers[i]
	})

	for _, i := range fileNumbers {
		f, err := osfs.Create(fmt.Sprintf("dir1/dir2/test%d.txt", i))
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
	}

	dir2, err := osfs.Open("dir1/dir2")
	if err != nil {
		t.Fatal(err)
	}
	defer dir2.Close()

	assertDirEntries := func(entries []fs.DirEntry, ordered bool) {
		if len(entries) != numFiles {
			t.Fatalf("expected %d, got %d", numFiles, len(entries))
		}
		for i, entry := range entries {
			if _, ok := entry.(common.FileInfoDirEntry); ok {
				t.Fatal("DirEntry not native")
			}
			if ordered && entry.Name() != fmt.Sprintf("test%d.txt", i) {
				t.Fatalf("expected %s, got %s", fmt.Sprintf("test%d.txt", i), entry.Name())
			}
		}
	}

	dirEntries, err := dir2.(fs.ReadDirFile).ReadDir(-1)
	if err != nil {
		t.Fatal(err)
	}
	assertDirEntries(dirEntries, false)

	iofs := NewIOFS(osfs)

	dirEntries, err = iofs.ReadDir("dir1/dir2")
	if err != nil {
		t.Fatal(err)
	}
	assertDirEntries(dirEntries, true)

	fileCount := 0
	err = fs.WalkDir(iofs, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() {
			fileCount++
		}

		if _, ok := d.(common.FileInfoDirEntry); ok {
			t.Fatal("DirEntry not native")
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if fileCount != numFiles {
		t.Fatalf("expected %d, got %d", numFiles, fileCount)
	}
}

func TestFromIOFS(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"test.txt": {
			Data:    []byte("File in root"),
			Mode:    fs.ModePerm,
			ModTime: time.Now(),
		},
		"dir1": {
			Mode:    fs.ModeDir | fs.ModePerm,
			ModTime: time.Now(),
		},
		"dir1/dir2": {
			Mode:    fs.ModeDir | fs.ModePerm,
			ModTime: time.Now(),
		},
		"dir1/dir2/hello.txt": {
			Data:    []byte("Hello world"),
			Mode:    fs.ModePerm,
			ModTime: time.Now(),
		},
	}

	fromIOFS := FromIOFS{fsys}

	t.Run("Create", func(t *testing.T) {
		_, err := fromIOFS.Create("test")
		assertPermissionError(t, err)
	})

	t.Run("Mkdir", func(t *testing.T) {
		err := fromIOFS.Mkdir("test", 0)
		assertPermissionError(t, err)
	})

	t.Run("MkdirAll", func(t *testing.T) {
		err := fromIOFS.Mkdir("test", 0)
		assertPermissionError(t, err)
	})

	t.Run("Open", func(t *testing.T) {
		t.Run("non existing file", func(t *testing.T) {
			_, err := fromIOFS.Open("nonexisting")
			if !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Expected error to be fs.ErrNotExist, got %[1]T (%[1]v)", err)
			}
		})

		t.Run("directory", func(t *testing.T) {
			dirFile, err := fromIOFS.Open("dir1")
			if err != nil {
				t.Errorf("dir1 open failed: %v", err)
				return
			}

			defer dirFile.Close()

			dirStat, err := dirFile.Stat()
			if err != nil {
				t.Errorf("dir1 stat failed: %v", err)
				return
			}

			if !dirStat.IsDir() {
				t.Errorf("dir1 stat told that it is not a directory")
				return
			}
		})

		t.Run("simple file", func(t *testing.T) {
			file, err := fromIOFS.Open("test.txt")
			if err != nil {
				t.Errorf("test.txt open failed: %v", err)
				return
			}

			defer file.Close()

			fileStat, err := file.Stat()
			if err != nil {
				t.Errorf("test.txt stat failed: %v", err)
				return
			}

			if fileStat.IsDir() {
				t.Errorf("test.txt stat told that it is a directory")
				return
			}
		})
	})

	t.Run("Remove", func(t *testing.T) {
		err := fromIOFS.Remove("test")
		assertPermissionError(t, err)
	})

	t.Run("Rename", func(t *testing.T) {
		err := fromIOFS.Rename("test", "test2")
		assertPermissionError(t, err)
	})

	t.Run("Stat", func(t *testing.T) {
		t.Run("non existing file", func(t *testing.T) {
			_, err := fromIOFS.Stat("nonexisting")
			if !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Expected error to be fs.ErrNotExist, got %[1]T (%[1]v)", err)
			}
		})

		t.Run("directory", func(t *testing.T) {
			stat, err := fromIOFS.Stat("dir1/dir2")
			if err != nil {
				t.Errorf("dir1/dir2 stat failed: %v", err)
				return
			}

			if !stat.IsDir() {
				t.Errorf("dir1/dir2 stat told that it is not a directory")
				return
			}
		})

		t.Run("file", func(t *testing.T) {
			stat, err := fromIOFS.Stat("dir1/dir2/hello.txt")
			if err != nil {
				t.Errorf("dir1/dir2 stat failed: %v", err)
				return
			}

			if stat.IsDir() {
				t.Errorf("dir1/dir2/hello.txt stat told that it is a directory")
				return
			}

			if lenFile := len(fsys["dir1/dir2/hello.txt"].Data); int64(lenFile) != stat.Size() {
				t.Errorf(
					"dir1/dir2/hello.txt stat told invalid size: expected %d, got %d",
					lenFile,
					stat.Size(),
				)
				return
			}
		})
	})

	t.Run("Chmod", func(t *testing.T) {
		err := fromIOFS.Chmod("test", os.ModePerm)
		assertPermissionError(t, err)
	})

	t.Run("Chown", func(t *testing.T) {
		err := fromIOFS.Chown("test", 0, 0)
		assertPermissionError(t, err)
	})

	t.Run("Chtimes", func(t *testing.T) {
		err := fromIOFS.Chtimes("test", time.Now(), time.Now())
		assertPermissionError(t, err)
	})
}

func TestFromIOFS_File(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"test.txt": {
			Data:    []byte("File in root"),
			Mode:    fs.ModePerm,
			ModTime: time.Now(),
		},
		"dir1": {
			Mode:    fs.ModeDir | fs.ModePerm,
			ModTime: time.Now(),
		},
		"dir2": {
			Mode:    fs.ModeDir | fs.ModePerm,
			ModTime: time.Now(),
		},
	}

	fromIOFS := FromIOFS{fsys}

	file, err := fromIOFS.Open("test.txt")
	if err != nil {
		t.Errorf("test.txt open failed: %v", err)
		return
	}

	defer file.Close()

	fileStat, err := file.Stat()
	if err != nil {
		t.Errorf("test.txt stat failed: %v", err)
		return
	}

	if fileStat.IsDir() {
		t.Errorf("test.txt stat told that it is a directory")
		return
	}

	t.Run("ReadAt", func(t *testing.T) {
		// MapFS files implements io.ReaderAt
		b := make([]byte, 2)
		_, err := file.ReadAt(b, 2)
		if err != nil {
			t.Errorf("ReadAt failed: %v", err)
			return
		}

		if expectedData := fsys["test.txt"].Data[2:4]; !bytes.Equal(b, expectedData) {
			t.Errorf("Unexpected content read: %s, expected %s", b, expectedData)
		}
	})

	t.Run("Seek", func(t *testing.T) {
		n, err := file.Seek(2, io.SeekStart)
		if err != nil {
			t.Errorf("Seek failed: %v", err)
			return
		}

		if n != 2 {
			t.Errorf("Seek returned unexpected value: %d, expected 2", n)
		}
	})

	t.Run("Write", func(t *testing.T) {
		_, err := file.Write(nil)
		assertPermissionError(t, err)
	})

	t.Run("WriteAt", func(t *testing.T) {
		_, err := file.WriteAt(nil, 0)
		assertPermissionError(t, err)
	})

	t.Run("Name", func(t *testing.T) {
		if name := file.Name(); name != "test.txt" {
			t.Errorf("expected file.Name() == test.txt, got %s", name)
		}
	})

	t.Run("Readdir", func(t *testing.T) {
		t.Run("not directory", func(t *testing.T) {
			_, err := file.Readdir(-1)
			assertPermissionError(t, err)
		})

		t.Run("root directory", func(t *testing.T) {
			root, err := fromIOFS.Open(".")
			if err != nil {
				t.Errorf("root open failed: %v", err)
				return
			}

			defer root.Close()

			items, err := root.Readdir(-1)
			if err != nil {
				t.Errorf("Readdir error: %v", err)
				return
			}

			expectedItems := []struct {
				Name  string
				IsDir bool
				Size  int64
			}{
				{Name: "dir1", IsDir: true, Size: 0},
				{Name: "dir2", IsDir: true, Size: 0},
				{Name: "test.txt", IsDir: false, Size: int64(len(fsys["test.txt"].Data))},
			}

			if len(expectedItems) != len(items) {
				t.Errorf(
					"Items count mismatch, expected %d, got %d",
					len(expectedItems),
					len(items),
				)
				return
			}

			for i, item := range items {
				if item.Name() != expectedItems[i].Name {
					t.Errorf(
						"Item %d: expected name %s, got %s",
						i,
						expectedItems[i].Name,
						item.Name(),
					)
				}

				if item.IsDir() != expectedItems[i].IsDir {
					t.Errorf(
						"Item %d: expected IsDir %t, got %t",
						i,
						expectedItems[i].IsDir,
						item.IsDir(),
					)
				}

				if item.Size() != expectedItems[i].Size {
					t.Errorf(
						"Item %d: expected IsDir %d, got %d",
						i,
						expectedItems[i].Size,
						item.Size(),
					)
				}
			}
		})
	})

	t.Run("Readdirnames", func(t *testing.T) {
		t.Run("not directory", func(t *testing.T) {
			_, err := file.Readdirnames(-1)
			assertPermissionError(t, err)
		})

		t.Run("root directory", func(t *testing.T) {
			root, err := fromIOFS.Open(".")
			if err != nil {
				t.Errorf("root open failed: %v", err)
				return
			}

			defer root.Close()

			items, err := root.Readdirnames(-1)
			if err != nil {
				t.Errorf("Readdirnames error: %v", err)
				return
			}

			expectedItems := []string{"dir1", "dir2", "test.txt"}

			if len(expectedItems) != len(items) {
				t.Errorf(
					"Items count mismatch, expected %d, got %d",
					len(expectedItems),
					len(items),
				)
				return
			}

			for i, item := range items {
				if item != expectedItems[i] {
					t.Errorf("Item %d: expected name %s, got %s", i, expectedItems[i], item)
				}
			}
		})
	})

	t.Run("Truncate", func(t *testing.T) {
		err := file.Truncate(1)
		assertPermissionError(t, err)
	})

	t.Run("WriteString", func(t *testing.T) {
		_, err := file.WriteString("a")
		assertPermissionError(t, err)
	})
}

func TestIOFSValidPath(t *testing.T) {
	t.Parallel()

	base := NewMemMapFs()
	if err := base.MkdirAll("public", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(base, "public/file.txt", []byte("public"), 0o644); err != nil {
		t.Fatal(err)
	}
	iofs := NewIOFS(base)

	badPaths := []string{
		"",
		"/public",
		"public/",
		"public/..",
		"../public",
		"public//nested",
	}

	for _, p := range badPaths {
		t.Run("Sub/"+p, func(t *testing.T) {
			sub, err := iofs.Sub(p)
			if sub != nil || !errors.Is(err, fs.ErrInvalid) {
				t.Fatalf("Sub(%q) = (%v, %v), want (nil, fs.ErrInvalid)", p, sub, err)
			}
		})
		t.Run("Stat/"+p, func(t *testing.T) {
			info, err := iofs.Stat(p)
			if info != nil || !errors.Is(err, fs.ErrInvalid) {
				t.Fatalf("Stat(%q) = (%v, %v), want (nil, fs.ErrInvalid)", p, info, err)
			}
		})
		t.Run("ReadDir/"+p, func(t *testing.T) {
			entries, err := iofs.ReadDir(p)
			if entries != nil || !errors.Is(err, fs.ErrInvalid) {
				t.Fatalf("ReadDir(%q) = (%v, %v), want (nil, fs.ErrInvalid)", p, entries, err)
			}
		})
		t.Run("Lstat/"+p, func(t *testing.T) {
			info, err := iofs.Lstat(p)
			if info != nil || !errors.Is(err, fs.ErrInvalid) {
				t.Fatalf("Lstat(%q) = (%v, %v), want (nil, fs.ErrInvalid)", p, info, err)
			}
		})
		t.Run("ReadLink/"+p, func(t *testing.T) {
			target, err := iofs.ReadLink(p)
			if target != "" || !errors.Is(err, fs.ErrInvalid) {
				t.Fatalf("ReadLink(%q) = (%q, %v), want (\"\", fs.ErrInvalid)", p, target, err)
			}
		})
	}

	t.Run("Sub valid", func(t *testing.T) {
		same, err := iofs.Sub(".")
		if err != nil {
			t.Fatal(err)
		}
		if same != iofs {
			t.Fatalf("Sub(\".\") = %#v, want unchanged %#v", same, iofs)
		}

		sub, err := iofs.Sub("public")
		if err != nil {
			t.Fatal(err)
		}
		got, err := fs.ReadFile(sub, "file.txt")
		if err != nil || string(got) != "public" {
			t.Fatalf("ReadFile = (%q, %v), want (\"public\", nil)", got, err)
		}
	})
}

func TestIOFSReadLinkFS(t *testing.T) {
	t.Parallel()

	t.Run("OsRootFs", func(t *testing.T) {
		rfs, err := OpenRoot(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer rfs.Close()

		if err := WriteFile(rfs, "target.txt", []byte("body"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := rfs.SymlinkIfPossible("target.txt", "link.txt"); err != nil {
			t.Fatal(err)
		}

		iofs := NewIOFS(rfs)
		target, err := fs.ReadLink(iofs, "link.txt")
		if err != nil || target != "target.txt" {
			t.Fatalf("fs.ReadLink = (%q, %v), want (\"target.txt\", nil)", target, err)
		}
		linfo, err := fs.Lstat(iofs, "link.txt")
		if err != nil {
			t.Fatal(err)
		}
		if linfo.Mode()&fs.ModeSymlink == 0 {
			t.Fatalf("fs.Lstat mode = %v, want ModeSymlink", linfo.Mode())
		}
		sinfo, err := fs.Stat(iofs, "link.txt")
		if err != nil {
			t.Fatal(err)
		}
		if sinfo.Mode()&fs.ModeSymlink != 0 || sinfo.Size() != 4 {
			t.Fatalf(
				"fs.Stat = (mode=%v size=%d), want regular file size 4",
				sinfo.Mode(),
				sinfo.Size(),
			)
		}
	})

	t.Run("BasePathFs(OsFs)", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(
			filepath.Join(dir, "target.txt"),
			[]byte("body"),
			0o644,
		); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("target.txt", filepath.Join(dir, "link.txt")); err != nil {
			t.Fatal(err)
		}

		iofs := NewIOFS(NewBasePathFs(NewOsFs(), dir))
		target, err := fs.ReadLink(iofs, "link.txt")
		if err != nil || target != "target.txt" {
			t.Fatalf("fs.ReadLink = (%q, %v), want (\"target.txt\", nil)", target, err)
		}
		linfo, err := fs.Lstat(iofs, "link.txt")
		if err != nil {
			t.Fatal(err)
		}
		if linfo.Mode()&fs.ModeSymlink == 0 {
			t.Fatalf("fs.Lstat mode = %v, want ModeSymlink", linfo.Mode())
		}
	})

	t.Run("MemMapFs and BasePathFs(MemMapFs)", func(t *testing.T) {
		mem := NewMemMapFs()
		if err := WriteFile(mem, "dir/file.txt", []byte("body"), 0o644); err != nil {
			t.Fatal(err)
		}

		for _, tc := range []struct {
			name string
			fsys IOFS
			path string
		}{
			{"MemMapFs", NewIOFS(mem), "dir/file.txt"},
			{"BasePathFs(MemMapFs)", NewIOFS(NewBasePathFs(mem, "dir")), "file.txt"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				info, err := tc.fsys.Lstat(tc.path)
				if err != nil || info.Name() != "file.txt" {
					t.Fatalf("Lstat = (%v, %v), want file.txt", info, err)
				}
				target, err := tc.fsys.ReadLink(tc.path)
				var perr *fs.PathError
				if target != "" || !errors.As(err, &perr) || !errors.Is(err, fs.ErrInvalid) {
					t.Fatalf(
						"ReadLink = (%q, %v), want (\"\", *fs.PathError wrapping fs.ErrInvalid)",
						target,
						err,
					)
				}
			})
		}
	})
}

func TestFromIOFSOpenFileWriteFlags(t *testing.T) {
	t.Parallel()

	fromIOFS := FromIOFS{fstest.MapFS{
		"file.txt": {Data: []byte("readonly"), Mode: 0o644},
	}}

	f, err := fromIOFS.OpenFile("file.txt", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("OpenFile(O_RDONLY) failed: %v", err)
	}
	got, err := io.ReadAll(f)
	f.Close()
	if err != nil || string(got) != "readonly" {
		t.Fatalf("read = (%q, %v), want (\"readonly\", nil)", got, err)
	}

	writeFlags := []struct {
		name string
		flag int
	}{
		{"O_WRONLY", os.O_WRONLY},
		{"O_RDWR", os.O_RDWR},
		{"O_CREATE", os.O_CREATE},
		{"O_TRUNC", os.O_TRUNC},
		{"O_APPEND", os.O_APPEND},
		{"O_RDONLY|O_CREATE", os.O_RDONLY | os.O_CREATE},
		{"O_WRONLY|O_CREATE|O_TRUNC", os.O_WRONLY | os.O_CREATE | os.O_TRUNC},
	}

	for _, tc := range writeFlags {
		t.Run(tc.name, func(t *testing.T) {
			f, err := fromIOFS.OpenFile("file.txt", tc.flag, 0o644)
			if f != nil {
				f.Close()
				t.Errorf("OpenFile(%s) returned non-nil file", tc.name)
			}
			assertPermissionError(t, err)
		})
	}
}

func TestFromIOFSFailedIOCounts(t *testing.T) {
	t.Parallel()

	file, err := (FromIOFS{fstest.MapFS{"file": {Data: []byte("original")}}}).Open("file")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	for _, tc := range []struct {
		name string
		call func() (int, error)
	}{
		{"Write", func() (int, error) { return file.Write([]byte("new")) }},
		{"WriteAt", func() (int, error) { return file.WriteAt([]byte("new"), 0) }},
		{"WriteString", func() (int, error) { return file.WriteString("new") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, err := tc.call()
			if n != 0 {
				t.Errorf("failed %s returned %d bytes, want 0", tc.name, n)
			}
			assertPermissionError(t, err)
		})
	}

	t.Run("Copy", func(t *testing.T) {
		source := strings.NewReader("payload")
		n, err := io.Copy(file, source)
		if n != 0 || source.Len() != len("payload") {
			t.Errorf("io.Copy returned %d bytes and left %d unread, want 0 and 7", n, source.Len())
		}
		assertPermissionError(t, err)
	})

	t.Run("UnsupportedReadAtAndSeek", func(t *testing.T) {
		base, err := (fstest.MapFS{"file": {Data: []byte("original")}}).Open("file")
		if err != nil {
			t.Fatal(err)
		}
		defer base.Close()

		// Hide optional io.ReaderAt and io.Seeker interfaces.
		bare := fromIOFSFile{File: struct{ fs.File }{base}, name: "file"}
		buf := []byte("unchanged")
		n, err := bare.ReadAt(buf, 0)
		if n != 0 || string(buf) != "unchanged" {
			t.Errorf("ReadAt = (%d, %q), want (0, \"unchanged\")", n, buf)
		}
		assertPermissionError(t, err)

		off, err := bare.Seek(0, io.SeekStart)
		if off != 0 {
			t.Errorf("Seek = %d, want 0", off)
		}
		assertPermissionError(t, err)
	})
}

func TestFromIOFSRoundTripAndEmbedFS(t *testing.T) {
	t.Parallel()

	t.Run("MapFS round-trip with symlink", func(t *testing.T) {
		mapFS := fstest.MapFS{
			"dir1/hello.txt": {Data: []byte("hello"), Mode: 0o644},
			"dir1/link.txt":  {Data: []byte("hello.txt"), Mode: fs.ModeSymlink | 0o777},
		}
		af := FromIOFS{mapFS}
		rt := NewIOFS(af)
		if err := fstest.TestFS(rt, "dir1/hello.txt", "dir1/link.txt"); err != nil {
			t.Fatalf("fstest.TestFS(NewIOFS(FromIOFS{MapFS})): %v", err)
		}
		target, err := fs.ReadLink(rt, "dir1/link.txt")
		if err != nil || target != "hello.txt" {
			t.Fatalf("round-trip ReadLink = (%q, %v), want (\"hello.txt\", nil)", target, err)
		}
	})

	t.Run("embed.FS round-trip", func(t *testing.T) {
		af := FromIOFS{testEmbedFS}

		data, err := ReadFile(af, "internal/common/adapters.go")
		if err != nil {
			t.Fatalf("ReadFile(embed.FS): %v", err)
		}
		if !bytes.Contains(data, []byte("package common")) {
			t.Fatalf("unexpected embedded content")
		}

		// Writes must be rejected with fs.ErrPermission.
		if _, err := af.OpenFile("internal/common/adapters.go", os.O_WRONLY, 0); err == nil {
			t.Fatal("OpenFile(O_WRONLY) on embed.FS succeeded, want error")
		} else {
			assertPermissionError(t, err)
		}

		// Full fstest.TestFS round-trip over NewIOFS(FromIOFS{embed.FS}).
		if err := fstest.TestFS(NewIOFS(af), "internal/common/adapters.go"); err != nil {
			t.Fatalf("fstest.TestFS(NewIOFS(FromIOFS{embed.FS})): %v", err)
		}
	})
}

func assertPermissionError(t *testing.T, err error) {
	t.Helper()

	var perr *fs.PathError
	if !errors.As(err, &perr) {
		t.Errorf("Expected *fs.PathError, got %[1]T (%[1]v)", err)
		return
	}

	if perr.Err != fs.ErrPermission {
		t.Errorf("Expected (*fs.PathError).Err == fs.ErrPermisson, got %[1]T (%[1]v)", err)
	}
}

func BenchmarkWalkDir(b *testing.B) {
	osfs := NewBasePathFs(NewOsFs(), b.TempDir())

	createSomeFiles := func(dirname string) {
		for i := 0; i < 10; i++ {
			f, err := osfs.Create(filepath.Join(dirname, fmt.Sprintf("test%d.txt", i)))
			if err != nil {
				b.Fatal(err)
			}
			f.Close()
		}
	}

	depth := 10
	for level := depth; level > 0; level-- {
		dirname := ""
		for i := 0; i < level; i++ {
			dirname = filepath.Join(dirname, fmt.Sprintf("dir%d", i))
			err := osfs.MkdirAll(dirname, 0o755)
			if err != nil && !os.IsExist(err) {
				b.Fatal(err)
			}
		}
		createSomeFiles(dirname)
	}

	iofs := NewIOFS(osfs)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		err := fs.WalkDir(iofs, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}
