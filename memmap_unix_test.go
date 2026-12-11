//go:build unix

package afero

import (
	"reflect"
	"syscall"
	"testing"
	"time"
)

func TestMemMapFsStatModTime(t *testing.T) {
	fs := NewMemMapFs()
	if err := WriteFile(fs, "example", []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, want := range []time.Time{
		time.Unix(1700000000, 123456789),
		time.Unix(-1, 500000000),
		{},
	} {
		if err := fs.Chtimes("example", time.Time{}, want); err != nil {
			t.Fatal(err)
		}
		info, err := fs.Stat("example")
		if err != nil {
			t.Fatal(err)
		}

		// The native field is Mtimespec on Darwin, FreeBSD and NetBSD.
		stat := reflect.ValueOf(info.Sys().(*syscall.Stat_t)).Elem()
		mt := stat.FieldByName("Mtim")
		if !mt.IsValid() {
			mt = stat.FieldByName("Mtimespec")
		}
		sec := mt.FieldByName("Sec")
		if sec.OverflowInt(want.Unix()) {
			continue // The zero time is outside the range of 32-bit seconds.
		}
		got := time.Unix(sec.Int(), mt.FieldByName("Nsec").Int())
		if !got.Equal(want) || !got.Equal(info.ModTime()) {
			t.Errorf("Sys() mtime = %v, ModTime() = %v, want %v", got, info.ModTime(), want)
		}
	}
}
