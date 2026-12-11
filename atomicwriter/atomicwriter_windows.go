package atomicwriter

import (
	"errors"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// fileRenameInformationEx is the FILE_RENAME_INFORMATION_EX structure used by
// NtSetInformationFile to rename a file.
type fileRenameInformationEx struct {
	Flags          uint32
	RootDirectory  windows.Handle
	FileNameLength uint32
	FileName       [1]uint16
}

// atomicwriterRename uses POSIX replacement when an open destination reader
// allows delete sharing. Preserve the original rename error if that fails.
func atomicwriterRename(oldpath, newpath string) error {
	renameErr := os.Rename(oldpath, newpath)
	if !errors.Is(renameErr, windows.ERROR_ACCESS_DENIED) && !errors.Is(renameErr, windows.ERROR_SHARING_VIOLATION) {
		return renameErr
	}
	// Open the source file requesting DELETE access so we can rename it.
	srcPtr, err := windows.UTF16PtrFromString(extendedPath(oldpath))
	if err != nil {
		return renameErr
	}
	handle, err := windows.CreateFile(
		srcPtr,
		windows.DELETE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return renameErr
	}
	defer func() {
		_ = windows.CloseHandle(handle)
	}()

	// NtSetInformationFile requires an absolute NT path (\??\C:\...) when
	// RootDirectory is NULL.
	newPathUTF16, err := windows.UTF16FromString(ntPath(newpath))
	if err != nil {
		return renameErr
	}

	fileNameLen := len(newPathUTF16)*2 - 2 // byte length, excluding null terminator
	size := int(unsafe.Offsetof(fileRenameInformationEx{}.FileName)) + fileNameLen
	buf := make([]byte, size)
	info := (*fileRenameInformationEx)(unsafe.Pointer(&buf[0]))
	info.Flags = windows.FILE_RENAME_REPLACE_IF_EXISTS | windows.FILE_RENAME_POSIX_SEMANTICS
	info.FileNameLength = uint32(fileNameLen)
	copy(unsafe.Slice(&info.FileName[0], fileNameLen/2), newPathUTF16)

	const fileRenameInformationExClass = 65
	var iosb windows.IO_STATUS_BLOCK
	if err := windows.NtSetInformationFile(handle, &iosb, &buf[0], uint32(size), fileRenameInformationExClass); err != nil {
		return renameErr
	}
	return nil
}

// extendedPath makes an absolute Windows path usable by CreateFile even
// when the system's long-path policy is disabled.
func extendedPath(path string) string {
	switch {
	case strings.HasPrefix(path, `\\?\`), strings.HasPrefix(path, `\\.\`):
		return path
	case strings.HasPrefix(path, `\\`):
		return `\\?\UNC\` + path[2:]
	default:
		return `\\?\` + path
	}
}

// ntPath translates an absolute Windows path into its NT namespace spelling.
func ntPath(path string) string {
	return `\??\` + extendedPath(path)[4:]
}
