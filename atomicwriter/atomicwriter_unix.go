//go:build !windows

package atomicwriter

import (
	"os"
	"path/filepath"
)

// parentDir returns the parent directory without cleaning the path,
// which could hide invalid intermediate path components.
func parentDir(path string) string {
	dir, _ := filepath.Split(path)
	return dir
}

func atomicwriterRename(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}
