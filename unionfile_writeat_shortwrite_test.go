package afero

import (
	"io"
	"testing"
)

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

func TestUnionFileWriteAtMirrorsOnlyBytesWrittenToLayer(t *testing.T) {
	baseMem := NewMemMapFs()
	layerMem := NewMemMapFs()
	baseF, _ := baseMem.Create("f")
	layerF, _ := layerMem.Create("f")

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
	baseF.Seek(0, io.SeekStart)
	baseBytes, _ := io.ReadAll(baseF)
	if string(baseBytes) != "ab" {
		t.Fatalf("base content = %q, want %q (short write was mirrored in full)", baseBytes, "ab")
	}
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

func TestUnionFileWriteStringMirrorsOnlyBytesWrittenToLayer(t *testing.T) {
	baseMem := NewMemMapFs()
	layerMem := NewMemMapFs()
	baseF, _ := baseMem.Create("f")
	layerF, _ := layerMem.Create("f")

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
	baseF.Seek(0, io.SeekStart)
	baseBytes, _ := io.ReadAll(baseF)
	if string(baseBytes) != "ab" {
		t.Fatalf("base content = %q, want %q (short write was mirrored in full)", baseBytes, "ab")
	}
}
