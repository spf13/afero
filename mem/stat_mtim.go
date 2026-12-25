//go:build unix && !darwin && !freebsd && !netbsd

package mem

import (
	"syscall"
	"time"
)

func setStatModTime(stat *syscall.Stat_t, t time.Time) {
	setTimespec(&stat.Mtim.Sec, &stat.Mtim.Nsec, t)
}
