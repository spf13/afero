// Copyright © 2018 Steve Francia <spf@spf13.com>.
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
)

// Symlinker groups the optional interfaces for inspecting, creating, and
// reading symbolic links.
type Symlinker interface {
	Lstater
	Linker
	LinkReader
}

// Linker is an optional interface for creating symbolic links.
// If the filesystem cannot create symbolic links, SymlinkIfPossible may return
// an error wrapping [ErrNoSymlink]. Unlike [Lstater.LstatIfPossible], it has no
// fallback operation.
type Linker interface {
	SymlinkIfPossible(oldname, newname string) error
}

// ErrNoSymlink indicates that creating symbolic links is unsupported.
// Use [errors.Is] to check for it, since it may be wrapped in an os.LinkError.
var ErrNoSymlink = errors.New("symlink not supported")

// LinkReader is an optional interface for reading symbolic link targets.
// If the filesystem cannot read symbolic links, ReadlinkIfPossible may return
// an error wrapping [ErrNoReadlink]. It has no fallback operation.
type LinkReader interface {
	ReadlinkIfPossible(name string) (string, error)
}

// ErrNoReadlink indicates that reading symbolic link targets is unsupported.
// Use [errors.Is] to check for it, since it may be wrapped in an os.PathError.
var ErrNoReadlink = errors.New("readlink not supported")
