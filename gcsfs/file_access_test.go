package gcsfs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"
)

func TestGcsReadOnlyFilesRejectModification(t *testing.T) {
	tests := []struct {
		name string
		open func(string) (afero.File, error)
	}{
		{
			name: "direct handle with non-write flags",
			open: func(name string) (afero.File, error) {
				return gcsAfs.OpenFile(name, os.O_RDONLY|os.O_EXCL, 0)
			},
		},
		{
			name: "ReadOnlyFs handle",
			open: func(name string) (afero.File, error) {
				return afero.NewReadOnlyFs(gcsAfs.Fs).Open(name)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			createFiles(t)
			defer removeFiles(t)

			name := filepath.Join(bucketName, "testFile")
			before, err := gcsAfs.ReadFile(name)
			if err != nil {
				t.Fatalf("read original object: %v", err)
			}

			file, err := test.open(name)
			if err != nil {
				t.Fatalf("open read-only object: %v", err)
			}

			n, err := file.WriteString("PWNED")
			if n != 0 || err == nil {
				t.Errorf("WriteString() = (%d, %v), expected (0, read-only error)", n, err)
			}
			gcsFile := file.(*GcsFile)
			if gcsFile.resource.writer != nil {
				t.Error("WriteString created an upload writer for a read-only handle")
			}

			if err != nil {
				if err := file.Truncate(0); err == nil {
					t.Error("Truncate() succeeded for a read-only handle")
				}
			}
			if err := file.Close(); err != nil {
				t.Errorf("Close() failed: %v", err)
			}

			after, err := gcsAfs.ReadFile(name)
			if err != nil {
				t.Fatalf("read modified object: %v", err)
			}
			if string(after) != string(before) {
				t.Error("read-only operations changed the object contents")
			}
		})
	}
}

func TestGcsOpenFileReadOnlyCreate(t *testing.T) {
	name := filepath.Join(bucketName, "created-read-only")
	defer func() { _ = gcsAfs.Remove(name) }()

	file, err := gcsAfs.OpenFile(name, os.O_RDONLY|os.O_CREATE, 0o400)
	if err != nil {
		t.Fatalf("OpenFile() with O_RDONLY|O_CREATE failed: %v", err)
	}

	n, err := file.WriteString("PWNED")
	if n != 0 || err == nil {
		t.Errorf("WriteString() = (%d, %v), expected (0, read-only error)", n, err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close() failed: %v", err)
	}

	content, err := gcsAfs.ReadFile(name)
	if err != nil {
		t.Fatalf("read created object: %v", err)
	}
	if len(content) != 0 {
		t.Errorf("created object contains %q, expected an empty object", content)
	}
}
