package atomicwriter_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func TestStatPathResolution(t *testing.T) {
	t.Logf("Go %s (%s/%s)", runtime.Version(), runtime.GOOS, runtime.GOARCH)

	dir := t.TempDir()
	for _, name := range []string{"file", "target"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, testMode()); err != nil {
			t.Fatal(err)
		}
	}

	for _, suffix := range []string{"/../target", "/../", "/..", "/.", "/", ""} {
		name := filepath.Join(dir, "file") + suffix

		for _, op := range []struct {
			name string
			fn   func(string) (os.FileInfo, error)
		}{
			{name: "os.Stat", fn: os.Stat},
			{name: "os.Lstat", fn: os.Lstat},
		} {
			fi, err := op.fn(name)
			if err != nil {
				var errno syscall.Errno
				errors.As(err, &errno)
				t.Logf("%s(%q): errno=%d, err=%v", op.name, name, errno, err)
				continue
			}
			st := fi.Sys().(*syscall.Stat_t)
			t.Logf("%s(%q): name=%q, mode=%v, inode=%d",
				op.name, name, fi.Name(), fi.Mode(), st.Ino)
		}

		for _, op := range []struct {
			name string
			fn   func(string, *syscall.Stat_t) error
		}{
			{name: "syscall.Stat", fn: syscall.Stat},
			{name: "syscall.Lstat", fn: syscall.Lstat},
		} {
			var st syscall.Stat_t
			if err := op.fn(name, &st); err != nil {
				var errno syscall.Errno
				errors.As(err, &errno)
				t.Logf("%s(%q): errno=%d, err=%v", op.name, name, errno, err)
				continue
			}
			t.Logf("%s(%q): mode=%#o, inode=%d",
				op.name, name, st.Mode, st.Ino)
		}
	}
}
