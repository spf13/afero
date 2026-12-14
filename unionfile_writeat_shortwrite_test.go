package afero

import (
	"io"
	"testing"
)

// shortWriteFile writes at most limit bytes per Write call.
type shortWriteFile struct {
	File
	limit int
	buf   []byte
}

func (f *shortWriteFile) Write(p []byte) (int, error) {
	if len(p) > f.limit {
		p = p[:f.limit]
	}
	f.buf = append(f.buf, p...)
	return len(p), nil
}

// shortWriteAtFile writes at most limit bytes per WriteAt call.
type shortWriteAtFile struct {
	File
	limit int
	buf   []byte
}

func (f *shortWriteAtFile) WriteAt(p []byte, off int64) (int, error) {
	if len(p) > f.limit {
		p = p[:f.limit]
	}
	f.buf = append(f.buf, p...)
	return len(p), nil
}

// shortWriteStringFile writes at most limit bytes per WriteString call.
type shortWriteStringFile struct {
	File
	limit int
	buf   []byte
}

func (f *shortWriteStringFile) WriteString(s string) (int, error) {
	if len(s) > f.limit {
		s = s[:f.limit]
	}
	f.buf = append(f.buf, s...)
	return len(s), nil
}

// readBase returns the full content of f, rewinding it first.
func readBase(t *testing.T, f File) string {
	t.Helper()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("seek: %v", err)
	}
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(b)
}

func newUnionFilePair(t *testing.T) (base, layer File) {
	t.Helper()
	baseMem := NewMemMapFs()
	layerMem := NewMemMapFs()
	baseF, err := baseMem.Create("f")
	if err != nil {
		t.Fatal(err)
	}
	layerF, err := layerMem.Create("f")
	if err != nil {
		t.Fatal(err)
	}
	return baseF, layerF
}

// The layer accepting fewer bytes than requested must mirror only those bytes
// into the base, and the caller sees the layer's count.

func TestUnionFileWriteAtMirrorsOnlyBytesWrittenToLayer(t *testing.T) {
	baseF, layerF := newUnionFilePair(t)
	shortLayer := &shortWriteAtFile{File: layerF, limit: 2}
	uf := &UnionFile{Base: baseF, Layer: shortLayer}

	n, err := uf.WriteAt([]byte("abcd"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("WriteAt returned %d, want 2", n)
	}
	if got := string(shortLayer.buf); got != "ab" {
		t.Fatalf("layer content = %q, want %q", got, "ab")
	}
	if got := readBase(t, baseF); got != "ab" {
		t.Fatalf("base content = %q, want %q (short write was mirrored in full)", got, "ab")
	}
}

func TestUnionFileWriteStringMirrorsOnlyBytesWrittenToLayer(t *testing.T) {
	baseF, layerF := newUnionFilePair(t)
	shortLayer := &shortWriteStringFile{File: layerF, limit: 2}
	uf := &UnionFile{Base: baseF, Layer: shortLayer}

	n, err := uf.WriteString("abcd")
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("WriteString returned %d, want 2", n)
	}
	if got := string(shortLayer.buf); got != "ab" {
		t.Fatalf("layer content = %q, want %q", got, "ab")
	}
	if got := readBase(t, baseF); got != "ab" {
		t.Fatalf("base content = %q, want %q (short write was mirrored in full)", got, "ab")
	}
}

func TestUnionFileWriteMirrorsOnlyBytesWrittenToLayer(t *testing.T) {
	baseF, layerF := newUnionFilePair(t)
	shortLayer := &shortWriteFile{File: layerF, limit: 2}
	uf := &UnionFile{Base: baseF, Layer: shortLayer}

	n, err := uf.Write([]byte("abcd"))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("Write returned %d, want 2", n)
	}
	if got := readBase(t, baseF); got != "ab" {
		t.Fatalf("base content = %q, want %q (short write was mirrored in full)", got, "ab")
	}
}

// The base accepting fewer bytes than the layer must not be trusted: the
// layers have diverged, so the call reports io.ErrShortWrite.

func TestUnionFileWriteAtReportsBaseShortWrite(t *testing.T) {
	baseF, layerF := newUnionFilePair(t)
	shortBase := &shortWriteAtFile{File: baseF, limit: 2}
	uf := &UnionFile{Base: shortBase, Layer: layerF}

	n, err := uf.WriteAt([]byte("abcd"), 0)
	if n != 4 {
		t.Fatalf("WriteAt returned %d, want 4", n)
	}
	if err != io.ErrShortWrite {
		t.Fatalf("WriteAt error = %v, want %v", err, io.ErrShortWrite)
	}
	if got := string(shortBase.buf); got != "ab" {
		t.Fatalf("base content = %q, want %q", got, "ab")
	}
	if got := readBase(t, layerF); got != "abcd" {
		t.Fatalf("layer content = %q, want %q", got, "abcd")
	}
}

func TestUnionFileWriteStringReportsBaseShortWrite(t *testing.T) {
	baseF, layerF := newUnionFilePair(t)
	shortBase := &shortWriteStringFile{File: baseF, limit: 2}
	uf := &UnionFile{Base: shortBase, Layer: layerF}

	n, err := uf.WriteString("abcd")
	if n != 4 {
		t.Fatalf("WriteString returned %d, want 4", n)
	}
	if err != io.ErrShortWrite {
		t.Fatalf("WriteString error = %v, want %v", err, io.ErrShortWrite)
	}
	if got := string(shortBase.buf); got != "ab" {
		t.Fatalf("base content = %q, want %q", got, "ab")
	}
	if got := readBase(t, layerF); got != "abcd" {
		t.Fatalf("layer content = %q, want %q", got, "abcd")
	}
}

func TestUnionFileWriteReportsBaseShortWrite(t *testing.T) {
	baseF, layerF := newUnionFilePair(t)
	shortBase := &shortWriteFile{File: baseF, limit: 2}
	uf := &UnionFile{Base: shortBase, Layer: layerF}

	n, err := uf.Write([]byte("abcd"))
	if n != 4 {
		t.Fatalf("Write returned %d, want 4", n)
	}
	if err != io.ErrShortWrite {
		t.Fatalf("Write error = %v, want %v", err, io.ErrShortWrite)
	}
	if got := readBase(t, layerF); got != "abcd" {
		t.Fatalf("layer content = %q, want %q", got, "abcd")
	}
}

// When both layers accept everything, the write succeeds and both layers hold
// the same bytes.

func TestUnionFileWriteBothLayersComplete(t *testing.T) {
	baseF, layerF := newUnionFilePair(t)
	uf := &UnionFile{Base: baseF, Layer: layerF}

	if n, err := uf.Write([]byte("abcd")); err != nil || n != 4 {
		t.Fatalf("Write = (%d, %v), want (4, nil)", n, err)
	}
	if n, err := uf.WriteAt([]byte("WXYZ"), 0); err != nil || n != 4 {
		t.Fatalf("WriteAt = (%d, %v), want (4, nil)", n, err)
	}
	if n, err := uf.WriteString("ef"); err != nil || n != 2 {
		t.Fatalf("WriteString = (%d, %v), want (2, nil)", n, err)
	}
	base, layer := readBase(t, baseF), readBase(t, layerF)
	if base != layer {
		t.Fatalf("layers diverged: base = %q, layer = %q", base, layer)
	}
}
