//go:build plan9
// +build plan9

package tarfs

import "syscall"

var errReadOnly = syscall.NewError("read-only file system")
