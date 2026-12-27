package afero

import (
	"errors"
	"os"
	"testing"
)

func TestCopyOnWriteMkdirSemantics(t *testing.T) {
	base := NewMemMapFs()
	layer := NewMemMapFs()
	u := NewCopyOnWriteFs(base, layer)

	if err := u.Mkdir("existing", 0o755); err != nil {
		t.Fatalf("first Mkdir(existing) = %v, want nil", err)
	}
	if err := u.Mkdir("existing", 0o755); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second Mkdir(existing) = %v, want os.ErrExist", err)
	}
	if err := u.Mkdir("missing_parent/child", 0o755); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Mkdir(missing_parent/child) = %v, want os.ErrNotExist", err)
	}

	baseFile := NewMemMapFs()
	if err := WriteFile(baseFile, "basefile", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	u2 := NewCopyOnWriteFs(baseFile, NewMemMapFs())
	if err := u2.Mkdir("basefile", 0o755); !errors.Is(err, os.ErrExist) {
		t.Fatalf("Mkdir(basefile) = %v, want os.ErrExist", err)
	}
}
