//go:build darwin || freebsd || netbsd

package mem

import (
	"syscall"
	"time"
)

func setStatModTime(stat *syscall.Stat_t, t time.Time) {
	setTimespec(&stat.Mtimespec.Sec, &stat.Mtimespec.Nsec, t)
}
