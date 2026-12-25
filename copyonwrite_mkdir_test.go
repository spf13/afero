package afero

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

// CopyOnWriteFs.Mkdir/MkdirAll must judge the entry the union actually
// shows, not only the base layer: an entry that is visible through the
// layer alone must behave exactly like one that is visible through the base.
func TestCopyOnWriteMkdirVisibleEntry(t *testing.T) {
	const name = "entry"
	states := []string{"missing", "file", "directory"}
	for _, operation := range []string{"Mkdir", "MkdirAll"} {
		t.Run(operation, func(t *testing.T) {
			for _, baseState := range states {
				for _, layerState := range states {
					t.Run("base-"+baseState+"_layer-"+layerState, func(t *testing.T) {
						base, layer := NewMemMapFs(), NewMemMapFs()
						setup := func(fs Fs, state, content string) {
							t.Helper()
							var err error
							if state == "file" {
								err = WriteFile(fs, name, []byte(content), 0o644)
							} else if state == "directory" {
								err = fs.Mkdir(name, 0o755)
							}
							if err != nil {
								t.Fatal(err)
							}
						}
						setup(base, baseState, "base")
						setup(layer, layerState, "layer")
						union := NewCopyOnWriteFs(NewReadOnlyFs(base), layer)

						visible := layerState
						if visible == "missing" {
							visible = baseState
						}

						var err error
						if operation == "Mkdir" {
							err = union.Mkdir(name, 0o700)
						} else {
							err = union.MkdirAll(name, 0o700)
						}

						switch {
						case operation == "Mkdir" && visible != "missing":
							if !os.IsExist(err) || !errors.Is(err, os.ErrExist) {
								t.Errorf("%s returned %v; want ErrExist", operation, err)
							}
						case operation == "MkdirAll" && visible == "file":
							if !errors.Is(err, syscall.ENOTDIR) {
								t.Errorf("%s returned %v; want ENOTDIR", operation, err)
							}
						case err != nil:
							t.Errorf("%s returned %v; want success", operation, err)
						}

						// A failed Mkdir/MkdirAll must not leave a directory
						// in the layer shadowing a visible base file.
						if visible == "file" {
							if fi, statErr := layer.Stat(name); statErr == nil && fi.IsDir() {
								t.Errorf("layer gained a directory shadowing the visible file")
							}
							got, readErr := ReadFile(union, name)
							if readErr != nil {
								t.Errorf("visible file unreadable after %s: %v", operation, readErr)
							} else if string(got) != "base" && string(got) != "layer" {
								t.Errorf("visible file content changed to %q", got)
							}
						}
					})
				}
			}
		})
	}
}
