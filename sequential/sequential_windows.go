//go:build windows

package sequential

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
)

// Create is a copy of [os.Create], modified to use sequential file access.
//
// It uses the Windows sequential scan file flag. Refer to the [Win32 API
// documentation] for details on sequential file access.
//
// [Win32 API documentation]: https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilea#FILE_FLAG_SEQUENTIAL_SCAN
func Create(name string) (*os.File, error) {
	return openFileSequential(name, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o666)
}

// Open is a copy of [os.Open], modified to use sequential file access.
//
// It uses the Windows sequential scan file flag. Refer to the [Win32 API
// documentation] for details on sequential file access.
//
// [Win32 API documentation]: https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilea#FILE_FLAG_SEQUENTIAL_SCAN
func Open(name string) (*os.File, error) {
	return openFileSequential(name, os.O_RDONLY, 0)
}

// OpenFile is a copy of [os.OpenFile], modified to use sequential file access.
//
// It uses the Windows sequential scan file flag. Refer to the [Win32 API
// documentation] for details on sequential file access.
//
// [Win32 API documentation]: https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilea#FILE_FLAG_SEQUENTIAL_SCAN
func OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	return openFileSequential(name, flag, perm)
}

// nextRandom returns a random suffix for temporary file names.
// Based on https://go.dev/src/os/tempfile.go.
func nextRandom() string {
	return strconv.FormatUint(uint64(rand.Uint32()), 10)
}

// CreateTemp is a copy of [os.CreateTemp], modified to use sequential file access.
//
// It uses the Windows sequential scan file flag. Refer to the [Win32 API
// documentation] for details on sequential file access.
//
// [Win32 API documentation]: https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilea#FILE_FLAG_SEQUENTIAL_SCAN
func CreateTemp(dir, prefix string) (f *os.File, err error) {
	if dir == "" {
		dir = os.TempDir()
	}

	for range 10000 {
		name := filepath.Join(dir, prefix+nextRandom())
		f, err = openFileSequential(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if !os.IsExist(err) {
			break
		}
	}
	return
}
