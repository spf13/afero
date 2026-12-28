// Copyright © 2014 Steve Francia <spf@spf13.com>.
// Copyright 2009 The Go Authors. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package afero

import (
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestWalk(t *testing.T) {
	defer removeAllTestFiles(t)
	var testDir string
	for i, fs := range Fss {
		if i == 0 {
			testDir = setupTestDirRoot(t, fs)
		} else {
			setupTestDirReusePath(t, fs, testDir)
		}
	}

	outputs := make([]string, len(Fss))
	for i, fs := range Fss {
		walkFn := func(path string, info os.FileInfo, err error) error {
			if err != nil {
				t.Error("walkFn err:", err)
			}
			var size int64
			if !info.IsDir() {
				size = info.Size()
			}
			outputs[i] += fmt.Sprintln(path, info.Name(), size, info.IsDir(), err)
			return nil
		}
		err := Walk(fs, testDir, walkFn)
		if err != nil {
			t.Error(err)
		}
	}
	fail := false
	for i, o := range outputs {
		if i == 0 {
			continue
		}
		if o != outputs[i-1] {
			fail = true
			break
		}
	}
	if fail {
		t.Log("Walk outputs not equal!")
		for i, o := range outputs {
			t.Log(Fss[i].Name() + "\n" + o)
		}
		t.Fail()
	}
}

func TestWalkDir(t *testing.T) {
	defer removeAllTestFiles(t)

	var testDir string

	for i, fs := range Fss {
		if i == 0 {
			testDir = setupTestDirRoot(t, fs)

			continue
		}

		setupTestDirReusePath(t, fs, testDir)
	}

	outputs := make([]string, len(Fss))

	for i, fs := range Fss {
		walkDirFn := func(path string, d iofs.DirEntry, err error) error {
			if err != nil {
				t.Error("walkDirFn err:", err)
			}

			var size int64

			if !d.IsDir() {
				info, infoErr := d.Info()
				if infoErr != nil {
					t.Error("d.Info() err:", infoErr)
				}

				size = info.Size()
			}

			outputs[i] += fmt.Sprintln(path, d.Name(), size, d.IsDir(), err)

			return nil
		}

		err := WalkDir(fs, testDir, walkDirFn)
		if err != nil {
			t.Error(err)
		}
	}

	fail := false

	for i, o := range outputs {
		if i == 0 {
			continue
		}

		if o != outputs[i-1] {
			fail = true

			break
		}
	}
	if fail {
		t.Log("WalkDir outputs not equal!")

		for i, o := range outputs {
			t.Log(Fss[i].Name() + "\n" + o)
		}

		t.Fail()
	}
}

func TestWalkDirSkipDir(t *testing.T) {
	defer removeAllTestFiles(t)

	for _, fs := range Fss {
		root := testDir(fs)
		fs.MkdirAll(filepath.Join(root, "more", "subdirectories"), 0o700)
		WriteFile(
			fs,
			filepath.Join(root, "more", "subdirectories", "file.txt"),
			[]byte("hello"),
			0o644,
		)
		WriteFile(fs, filepath.Join(root, "other.txt"), []byte("world"), 0o644)

		var visited []string

		walkDirFn := func(path string, d iofs.DirEntry, err error) error {
			if err != nil {
				t.Error("walkDirFn err:", err)
			}

			rel, _ := filepath.Rel(root, path)
			visited = append(visited, rel)

			if d.IsDir() && d.Name() == "more" {
				return filepath.SkipDir
			}

			return nil
		}
		err := WalkDir(fs, root, walkDirFn)
		if err != nil {
			t.Error(fs.Name(), err)
		}

		foundMore := false

		for _, v := range visited {
			if v == "more" {
				foundMore = true
			}

			if v == filepath.Join("more", "subdirectories") {
				t.Errorf("%s: should not have visited more/subdirectories", fs.Name())
			}
		}

		if !foundMore {
			t.Errorf("%s: should have visited 'more'", fs.Name())
		}
	}
}

func TestWalkDirSkipAll(t *testing.T) {
	defer removeAllTestFiles(t)

	for _, fs := range Fss {
		root := testDir(fs)

		WriteFile(fs, filepath.Join(root, "a.txt"), []byte("a"), 0o644)
		WriteFile(fs, filepath.Join(root, "b.txt"), []byte("b"), 0o644)
		WriteFile(fs, filepath.Join(root, "c.txt"), []byte("c"), 0o644)

		count := 0
		walkDirFn := func(path string, d iofs.DirEntry, err error) error {
			count++
			if count >= 2 {
				return filepath.SkipAll
			}

			return nil
		}

		err := WalkDir(fs, root, walkDirFn)
		if err != nil {
			t.Error(fs.Name(), err)
		}

		if count > 2 {
			t.Errorf("%s: expected at most 2 entries visited, got %d", fs.Name(), count)
		}
	}
}

func TestWalkDirError(t *testing.T) {
	defer removeAllTestFiles(t)

	for _, fs := range Fss {
		var callbackErr error

		walkDirFn := func(path string, d iofs.DirEntry, err error) error {
			callbackErr = err
			return err
		}

		err := WalkDir(fs, "/nonexistent-path-for-walkdir-test", walkDirFn)
		if err == nil {
			t.Errorf("%s: expected error for nonexistent root", fs.Name())
		}

		if callbackErr == nil {
			t.Errorf("%s: expected callback to receive error", fs.Name())
		}
	}
}

type partialReadDirFS struct {
	Fs
	readDirFile bool
	err         error
}

func (fs partialReadDirFS) Open(name string) (File, error) {
	f, err := fs.Fs.Open(name)
	if err != nil {
		return nil, err
	}
	dir := partialReaddirFile{File: f, err: fs.err}
	if fs.readDirFile {
		return partialReadDirFile{dir}, nil
	}
	return dir, nil
}

type partialReaddirFile struct {
	File
	err error
}

func (f partialReaddirFile) Readdir(n int) ([]os.FileInfo, error) {
	infos, err := f.File.Readdir(n)
	if err != nil {
		return infos, err
	}
	slices.Reverse(infos)
	return infos, f.err
}

type partialReadDirFile struct {
	partialReaddirFile
}

func (f partialReadDirFile) ReadDir(n int) ([]iofs.DirEntry, error) {
	entries, err := f.File.(iofs.ReadDirFile).ReadDir(n)
	if err != nil {
		return entries, err
	}
	slices.Reverse(entries)
	return entries, f.err
}

func TestWalkDirPartialRead(t *testing.T) {
	readErr := errors.New("directory read failed")
	for _, tc := range []struct {
		name        string
		readDirFile bool
	}{
		{"ReadDir", true},
		{"Readdir", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := NewMemMapFs()
			const root = "root"
			a := filepath.Join(root, "a")
			b := filepath.Join(root, "b")
			for _, name := range []string{a, b} {
				if err := WriteFile(base, name, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			fsys := partialReadDirFS{Fs: base, readDirFile: tc.readDirFile, err: readErr}

			var visited []string
			var errorsSeen []string
			err := WalkDir(fsys, root, func(path string, _ iofs.DirEntry, err error) error {
				if err != nil {
					if !errors.Is(err, readErr) {
						return err
					}
					errorsSeen = append(errorsSeen, path)
					return nil
				}
				visited = append(visited, path)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{root}; !slices.Equal(errorsSeen, want) {
				t.Errorf("reported directory errors at %v, want %v", errorsSeen, want)
			}
			if want := []string{root, a, b}; !slices.Equal(visited, want) {
				t.Errorf("visited %v, want %v", visited, want)
			}

			visited = nil
			err = WalkDir(fsys, root, func(path string, _ iofs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				visited = append(visited, path)
				return nil
			})
			if !errors.Is(err, readErr) {
				t.Errorf("WalkDir error = %v, want %v", err, readErr)
			}
			if want := []string{root}; !slices.Equal(visited, want) {
				t.Errorf("visited %v after propagating error, want %v", visited, want)
			}
		})
	}
}

func TestWalkRootDot(t *testing.T) {
	defer removeAllTestFiles(t)

	fs := NewMemMapFs()
	if err := WriteFile(fs, "file.txt", []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	var visited []string
	err := Walk(fs, ".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		visited = append(visited, path)
		return nil
	})
	if err != nil {
		t.Fatalf("Walk returned error: %v", err)
	}
	if len(visited) == 0 {
		t.Fatal("Walk visited no paths")
	}
}

type partialReaddirnamesFile struct {
	partialReaddirFile
}

func (f partialReaddirnamesFile) Readdirnames(n int) ([]string, error) {
	names, err := f.File.Readdirnames(n)
	if err != nil {
		return names, err
	}
	return names, f.err
}

type partialReaddirnamesFS struct {
	Fs
	err error
}

func (fs partialReaddirnamesFS) Open(name string) (File, error) {
	f, err := fs.Fs.Open(name)
	if err != nil {
		return nil, err
	}
	return partialReaddirnamesFile{partialReaddirFile{File: f, err: fs.err}}, nil
}

func TestWalkPartialRead(t *testing.T) {
	readErr := errors.New("directory read failed")
	base := NewMemMapFs()
	const root = "root"
	a := filepath.Join(root, "a")
	b := filepath.Join(root, "b")
	for _, name := range []string{b, a} {
		if err := WriteFile(base, name, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fsys := partialReaddirnamesFS{Fs: base, err: readErr}

	var visited []string
	var errorsSeen []string
	err := Walk(fsys, root, func(path string, _ os.FileInfo, err error) error {
		if err != nil {
			if !errors.Is(err, readErr) {
				return err
			}
			errorsSeen = append(errorsSeen, path)
			return nil
		}
		visited = append(visited, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{root}; !slices.Equal(errorsSeen, want) {
		t.Errorf("reported directory errors at %v, want %v", errorsSeen, want)
	}
	if want := []string{root, a, b}; !slices.Equal(visited, want) {
		t.Errorf("visited %v, want %v", visited, want)
	}

	visited = nil
	err = Walk(fsys, root, func(path string, _ os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		visited = append(visited, path)
		return nil
	})
	if !errors.Is(err, readErr) {
		t.Errorf("Walk error = %v, want %v", err, readErr)
	}
	if want := []string{root}; !slices.Equal(visited, want) {
		t.Errorf("visited %v after propagating error, want %v", visited, want)
	}

	visited = nil
	err = Walk(fsys, root, func(path string, _ os.FileInfo, err error) error {
		if err != nil {
			return filepath.SkipDir
		}
		visited = append(visited, path)
		return nil
	})
	if !errors.Is(err, filepath.SkipDir) {
		t.Errorf("Walk error = %v after SkipDir, want SkipDir", err)
	}
	if want := []string{root}; !slices.Equal(visited, want) {
		t.Errorf("visited %v after SkipDir, want %v", visited, want)
	}
}
