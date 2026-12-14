package afero

import (
	"errors"
	"syscall"
	"testing"
)

func TestMemMapFsCreateTruncatesInPlace(t *testing.T) {
	fs := NewMemMapFs()
	h1, err := fs.Create("f")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h1.Write([]byte("1111")); err != nil {
		t.Fatal(err)
	}
	h2, err := fs.Create("f")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h2.Write([]byte("22")); err != nil {
		t.Fatal(err)
	}
	if _, err := h1.Write([]byte("X")); err != nil {
		t.Fatal(err)
	}
	if err := h1.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h2.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(fs, "f")
	if err != nil {
		t.Fatal(err)
	}
	// Matches OsFs: the second Create truncates the file, but the first handle
	// keeps its old offset, so its write lands at offset 4 with a zero-filled gap.
	if string(got) != "22\x00\x00X" {
		t.Fatalf("content = %q, want %q (old handle's write was lost)", got, "22\x00\x00X")
	}
}

// Create on an existing directory must fail the way os.Create does (EISDIR)
// instead of handing back a file handle whose first write replaces the
// directory entry and orphans its children.
func TestMemMapFsCreateOnDirectory(t *testing.T) {
	fs := NewMemMapFs()
	if err := fs.Mkdir("d", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(fs, "d/child", []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	fh, err := fs.Create("d")
	if err == nil {
		fh.Close()
		t.Fatal("Create on existing directory returned a file handle, want error")
	}
	if !errors.Is(err, syscall.EISDIR) {
		t.Fatalf("Create error = %v, want %v", err, syscall.EISDIR)
	}

	fi, err := fs.Stat("d")
	if err != nil {
		t.Fatalf("stat d: %v", err)
	}
	if !fi.IsDir() {
		t.Fatalf("d is no longer a directory after failed Create")
	}
	got, err := ReadFile(fs, "d/child")
	if err != nil {
		t.Fatalf("read d/child: %v", err)
	}
	if string(got) != "keep" {
		t.Fatalf("d/child = %q, want %q", got, "keep")
	}

	// Creating a file below the directory is still allowed.
	fh, err = fs.Create("d/new")
	if err != nil {
		t.Fatalf("Create d/new: %v", err)
	}
	if _, err := fh.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	if err := fh.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadFile(fs, "d/new"); err != nil || string(got) != "ok" {
		t.Fatalf("d/new = (%q, %v), want (%q, nil)", got, err, "ok")
	}
}

// The in-place truncation must not turn a directory into a file on the first
// write, which was the symptom reported on #747.
func TestMemMapFsCreateOnDirectoryDoesNotOverwriteIt(t *testing.T) {
	fs := NewMemMapFs()
	if err := fs.MkdirAll("d/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(fs, "d/sub/child", []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	if fh, err := fs.Create("d"); err == nil {
		_, werr := fh.Write([]byte("x"))
		fh.Close()
		t.Fatalf("Create+Write on existing directory returned no error (write err = %v)", werr)
	}

	if got, err := ReadFile(fs, "d/sub/child"); err != nil || string(got) != "keep" {
		t.Fatalf("d/sub/child = (%q, %v), want (%q, nil)", got, err, "keep")
	}
}
