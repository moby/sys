//go:build !windows

package atomicwriter

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

// parentDir returns the parent directory without cleaning the path,
// which could hide invalid intermediate path components.
func parentDir(path string) string {
	dir, _ := filepath.Split(path)
	return dir
}

// validateParentComponents checks that path components preceding ".."
// refer to directories.
//
// This works around a macOS bug where stat and lstat can resolve ".."
// through a regular file when running as root, instead of returning
// ENOTDIR. On other Unix platforms, this function is a no-op.
func validateParentComponents(path string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}

	for i := 0; i < len(path); {
		start := i
		for i < len(path) && path[i] != '/' {
			i++
		}
		if path[start:i] == ".." && start > 0 {
			parent := path[:start]
			fi, err := os.Stat(parent)
			if err != nil {
				return err
			}
			if !fi.IsDir() {
				return &os.PathError{Op: "stat", Path: parent, Err: syscall.ENOTDIR}
			}
		}
		i++
	}
	return nil
}

func atomicwriterRename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}
