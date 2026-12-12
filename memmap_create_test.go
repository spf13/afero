package afero

import (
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
