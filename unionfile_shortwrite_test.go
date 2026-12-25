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

func TestUnionFileWriteMirrorsOnlyBytesWrittenToLayer(t *testing.T) {
	baseMem := NewMemMapFs()
	layerMem := NewMemMapFs()
	baseF, _ := baseMem.Create("f")
	layerF, _ := layerMem.Create("f")

	shortLayer := &shortWriteFile{File: layerF, limit: 2}
	uf := &UnionFile{Base: baseF, Layer: shortLayer}

	n, err := uf.Write([]byte("abcd"))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("Write returned %d, want 2", n)
	}
	// The base must receive only the 2 bytes the layer actually accepted,
	// otherwise the two layers diverge.
	if got := string(shortLayer.buf); got != "ab" {
		t.Fatalf("layer content = %q, want %q", got, "ab")
	}
	baseF.Seek(0, io.SeekStart)
	baseBytes, _ := io.ReadAll(baseF)
	if string(baseBytes) != "ab" {
		t.Fatalf("base content = %q, want %q (short write was mirrored in full)", baseBytes, "ab")
	}
}
