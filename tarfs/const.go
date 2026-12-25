//go:build !plan9
// +build !plan9

package tarfs

import "syscall"

const errReadOnly = syscall.EROFS
