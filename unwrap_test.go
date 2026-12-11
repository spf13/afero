package afero

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"syscall"
	"testing"
)

func TestUnwrapFs(t *testing.T) {
	osFs := NewOsFs()
	cacheLayer := NewMemMapFs()
	re := regexp.MustCompile(`\.txt$`)

	cacheFs := NewCacheOnReadFs(osFs, cacheLayer, 0)
	reFs := NewRegexpFs(cacheFs, re)
	bpFs := NewBasePathFs(reFs, t.TempDir())
	roFs := NewReadOnlyFs(bpFs)
	ioFs := NewIOFS(roFs)

	type fsUnwrapper interface {
		Unwrap() Fs
	}

	steps := []struct {
		name string
		cur  any
		want Fs
	}{
		{"IOFS", ioFs, roFs},
		{"ReadOnlyFs", roFs, bpFs},
		{"BasePathFs", bpFs, reFs},
		{"RegexpFs", reFs, cacheFs},
		{"CacheOnReadFs", cacheFs, osFs},
	}

	for _, s := range steps {
		u, ok := s.cur.(fsUnwrapper)
		if !ok {
			t.Fatalf("%s (%T) does not implement Unwrap() Fs", s.name, s.cur)
		}
		if got := u.Unwrap(); got != s.want {
			t.Errorf("%s.Unwrap() = %#v, want %#v", s.name, got, s.want)
		}
	}

	// Walk full chain to base OsFs.
	cur := roFs
	for {
		u, ok := cur.(fsUnwrapper)
		if !ok {
			break
		}
		cur = u.Unwrap()
	}
	if cur != osFs {
		t.Fatalf("unwrapped root Fs = %#v, want %#v", cur, osFs)
	}

	// ReadOnlyFs(OsFs).OpenRoot returns a readOnlyFsCloser whose Unwrap() yields *OsRootFs.
	roRoot, err := OpenRootFs(NewReadOnlyFs(osFs), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer roRoot.Close()

	u, ok := roRoot.(fsUnwrapper)
	if !ok {
		t.Fatalf("readOnlyFsCloser (%T) does not implement Unwrap() Fs", roRoot)
	}
	if _, ok := u.Unwrap().(*OsRootFs); !ok {
		t.Errorf("readOnlyFsCloser.Unwrap() = %T, want *OsRootFs", u.Unwrap())
	}
}

func TestUnwrapFile(t *testing.T) {
	type fileUnwrapper interface {
		Unwrap() File
	}

	t.Run("BasePathFile over MemMapFs", func(t *testing.T) {
		mem := NewMemMapFs()
		if err := WriteFile(mem, "/root/a.txt", []byte("hi"), 0o644); err != nil {
			t.Fatal(err)
		}
		bp := NewBasePathFs(mem, "/root")
		f, err := bp.Open("a.txt")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()

		u, ok := f.(fileUnwrapper)
		if !ok {
			t.Fatalf("%T does not implement Unwrap() File", f)
		}
		inner := u.Unwrap()
		if inner == nil {
			t.Fatal("Unwrap() returned nil")
		}
		if inner.Name() != "/root/a.txt" {
			t.Errorf("inner.Name() = %q, want %q", inner.Name(), "/root/a.txt")
		}
	})

	t.Run("Nested BasePathFile over OsFs", func(t *testing.T) {
		dir := t.TempDir()
		sub := filepath.Join(dir, "sub")
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, "a.txt"), []byte("hi"), 0o644); err != nil {
			t.Fatal(err)
		}

		bp := NewBasePathFs(NewBasePathFs(NewOsFs(), dir), "sub")
		f, err := bp.Open("a.txt")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()

		cur := f
		for {
			u, ok := cur.(fileUnwrapper)
			if !ok {
				break
			}
			cur = u.Unwrap()
		}
		if _, ok := cur.(*os.File); !ok {
			t.Fatalf("unwrapped file = %T, want *os.File", cur)
		}
	})

	t.Run("RegexpFile over OsFs and MemMapFs", func(t *testing.T) {
		re := regexp.MustCompile(`\.txt$`)

		dir := t.TempDir()
		filePath := filepath.Join(dir, "a.txt")
		if err := os.WriteFile(filePath, []byte("hi"), 0o644); err != nil {
			t.Fatal(err)
		}
		rf, err := NewRegexpFs(NewOsFs(), re).Open(filePath)
		if err != nil {
			t.Fatal(err)
		}
		defer rf.Close()
		u, ok := rf.(fileUnwrapper)
		if !ok {
			t.Fatalf("%T does not implement Unwrap() File", rf)
		}
		if _, ok := u.Unwrap().(*os.File); !ok {
			t.Errorf("RegexpFile.Unwrap() = %T, want *os.File", u.Unwrap())
		}

		mem := NewMemMapFs()
		if err := WriteFile(mem, "a.txt", []byte("hi"), 0o644); err != nil {
			t.Fatal(err)
		}
		mrf, err := NewRegexpFs(mem, re).Open("a.txt")
		if err != nil {
			t.Fatal(err)
		}
		defer mrf.Close()
		if _, ok := mrf.(fileUnwrapper); !ok {
			t.Fatalf("%T does not implement Unwrap() File", mrf)
		}
	})
}

func TestSyscallConnPreservation(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	assertHasSyscallConn := func(t *testing.T, label string, f interface{}) {
		t.Helper()
		sc, ok := f.(syscall.Conn)
		if !ok {
			t.Fatalf("%s (%T) does not implement syscall.Conn", label, f)
		}
		raw, err := sc.SyscallConn()
		if err != nil {
			t.Fatalf("%s SyscallConn() error: %v", label, err)
		}
		if raw == nil {
			t.Fatalf("%s SyscallConn() returned nil RawConn", label)
		}
	}

	assertNoSyscallConn := func(t *testing.T, label string, f interface{}) {
		t.Helper()
		if _, ok := f.(syscall.Conn); ok {
			t.Fatalf("%s (%T) unexpectedly implements syscall.Conn", label, f)
		}
	}

	t.Run("OsFs backed wrappers expose syscall.Conn", func(t *testing.T) {
		bp := NewBasePathFs(NewOsFs(), dir)

		f, err := bp.Open("sub/hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertHasSyscallConn(t, "BasePathFs.Open", f)
		f.Close()

		cf, err := bp.Create("sub/created.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertHasSyscallConn(t, "BasePathFs.Create", cf)
		cf.Close()

		of, err := bp.OpenFile("sub/created.txt", os.O_RDWR, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		assertHasSyscallConn(t, "BasePathFs.OpenFile", of)
		of.Close()

		nested := NewBasePathFs(bp, "sub")
		nf, err := nested.Open("hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertHasSyscallConn(t, "nested BasePathFs.Open", nf)
		nf.Close()

		rfs, err := OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer rfs.Close()
		rf, err := NewBasePathFs(rfs, "sub").Open("hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertHasSyscallConn(t, "BasePathFs(OsRootFs).Open", rf)
		rf.Close()

		regFs := NewRegexpFs(bp, regexp.MustCompile(`\.txt$`))
		rgf, err := regFs.Open("sub/hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertHasSyscallConn(t, "RegexpFs(BasePathFs(OsFs)).Open", rgf)
		rgf.Close()

		iof, err := NewIOFS(bp).Open("sub/hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertHasSyscallConn(t, "IOFS(BasePathFs(OsFs)).Open", iof)
		iof.Close()

		iorgf, err := NewIOFS(regFs).Open("sub/hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertHasSyscallConn(t, "IOFS(RegexpFs(OsFs)).Open", iorgf)
		iorgf.Close()
	})

	t.Run("MemMapFs backed wrappers do not expose syscall.Conn", func(t *testing.T) {
		mem := NewMemMapFs()
		if err := WriteFile(mem, "/root/hello.txt", []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
		bp := NewBasePathFs(mem, "/root")

		f, err := bp.Open("hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertNoSyscallConn(t, "BasePathFs(MemMapFs).Open", f)
		f.Close()

		cf, err := bp.Create("created.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertNoSyscallConn(t, "BasePathFs(MemMapFs).Create", cf)
		cf.Close()

		of, err := bp.OpenFile("created.txt", os.O_RDWR, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		assertNoSyscallConn(t, "BasePathFs(MemMapFs).OpenFile", of)
		of.Close()

		regFs := NewRegexpFs(bp, regexp.MustCompile(`\.txt$`))
		rgf, err := regFs.Open("hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertNoSyscallConn(t, "RegexpFs(MemMapFs).Open", rgf)
		rgf.Close()

		iof, err := NewIOFS(bp).Open("hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertNoSyscallConn(t, "IOFS(BasePathFs(MemMapFs)).Open", iof)
		iof.Close()

		iorgf, err := NewIOFS(regFs).Open("hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		assertNoSyscallConn(t, "IOFS(RegexpFs(MemMapFs)).Open", iorgf)
		iorgf.Close()
	})
}

type trackingSyscallConnFile struct {
	*os.File
	calls *atomic.Int64
}

func (f *trackingSyscallConnFile) SyscallConn() (syscall.RawConn, error) {
	f.calls.Add(1)
	return f.File.SyscallConn()
}

func TestBasePathFileNetHTTPSendfile(t *testing.T) {
	dir := t.TempDir()
	// Payload must exceed net/http's 512-byte sniffLen so response.ReadFrom
	// hands the remaining bytes to TCPConn.ReadFrom / net.sendFile.
	payload := make([]byte, 4096)
	for i := range payload {
		payload[i] = byte('a' + (i % 26))
	}
	if err := os.WriteFile(filepath.Join(dir, "asset.txt"), payload, 0o644); err != nil {
		t.Fatal(err)
	}

	var calls atomic.Int64
	trackedOsFs := optionalIfaceFs{
		Fs: NewOsFs(),
		openWrap: func(file File) File {
			if osf, ok := file.(*os.File); ok {
				return &trackingSyscallConnFile{File: osf, calls: &calls}
			}
			return file
		},
	}

	bp := NewBasePathFs(trackedOsFs, dir)
	reg := NewRegexpFs(bp, regexp.MustCompile(`\.txt$`))

	serveContentHandler := func(fsys Fs) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			f, err := fsys.Open("asset.txt")
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			defer f.Close()
			info, err := f.Stat()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			http.ServeContent(w, r, "asset.txt", info.ModTime(), f)
		})
	}

	for _, tc := range []struct {
		name    string
		handler http.Handler
	}{
		{"HttpFs/BasePathFs", http.FileServer(NewHttpFs(bp).Dir("."))},
		{"ServeContent/BasePathFs", serveContentHandler(bp)},
		{"ServeContent/RegexpFs(BasePathFs)", serveContentHandler(reg)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls.Store(0)
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()

			resp, err := srv.Client().Get(srv.URL + "/asset.txt")
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", resp.StatusCode)
			}
			if string(body) != string(payload) {
				t.Fatalf("body length = %d, want %d", len(body), len(payload))
			}
			if calls.Load() == 0 {
				t.Fatalf(
					"%s: expected net/http to invoke SyscallConn() for sendfile(2), got 0 calls",
					tc.name,
				)
			}
		})
	}
}
