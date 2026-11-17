package mountinfo

import (
	"os"
)

// GetMounts retrieves a list of mounts for the current running process,
// with an optional filter applied (use nil for no filter).
func GetMounts(f FilterFunc) ([]*Info, error) {
	return parseMountTable(f)
}

// Mounted determines if a specified path is a mount point. In case of any
// error, false (and an error) is returned.
//
// If a non-existent path is specified, an appropriate error is returned.
// In case the caller is not interested in this particular error, it should
// be handled separately using e.g. errors.Is(err, fs.ErrNotExist).
func Mounted(path string) (bool, error) {
	// root is always mounted
	if path == string(os.PathSeparator) {
		return true, nil
	}
	return mounted(path)
}

// MountOf returns information about the mount which path belongs to (i.e.
// the mount containing the file or directory the path refers to, after
// resolving all symlinks).
//
// This is a more efficient and correct alternative to calling GetMounts with
// ParentsFilter and choosing an entry with the longest mount point. On Linux
// 6.13+, it uses statx(2) and statmount(2) and avoids reading mountinfo.
//
// If several mounts are stacked on the same mount point, MountOf returns
// the topmost (i.e. visible) one when mount IDs can be obtained using statx.
// Otherwise, it falls back to path-based matching, which may return an
// incorrect mount if mounts are stacked or hidden by another mount.
//
// If a non-existent path is specified, an appropriate error is returned,
// which can be checked using errors.Is(err, fs.ErrNotExist).
//
// This function is not implemented on Windows.
func MountOf(path string) (*Info, error) {
	return mountOf(path)
}

// Info reveals information about a particular mounted filesystem. This
// struct is populated from the content in the /proc/<pid>/mountinfo file,
// or using statmount(2).
type Info struct {
	// ID is a unique identifier of the mount (may be reused after umount).
	ID int

	// Parent is the ID of the parent mount (or of self for the root
	// of this mount namespace's mount tree).
	Parent int

	// Major and Minor are the major and the minor components of the Dev
	// field of unix.Stat_t structure returned by unix.*Stat calls for
	// files on this filesystem.
	Major, Minor int

	// Root is the pathname of the directory in the filesystem which forms
	// the root of this mount.
	Root string

	// Mountpoint is the pathname of the mount point relative to the
	// process's root directory.
	Mountpoint string

	// Options is a comma-separated list of mount options.
	Options string

	// Optional are zero or more fields of the form "tag[:value]",
	// separated by a space.  Currently, the possible optional fields are
	// "shared", "master", "propagate_from", and "unbindable". For more
	// information, see mount_namespaces(7) Linux man page.
	Optional string

	// FSType is the filesystem type in the form "type[.subtype]".
	FSType string

	// Source is filesystem-specific information, or "none".
	Source string

	// VFSOptions is a comma-separated list of superblock options.
	VFSOptions string

	// UniqueID is a unique identifier of the mount (never reused), as
	// returned by statmount(2) and statx(2) with STATX_MNT_ID_UNIQUE
	// (Linux 6.8+). Note that it differs from ID.
	//
	// It is 0 when not available (e.g. on older kernels, or when Info is
	// obtained from GetMounts).
	UniqueID uint64

	// ParentUniqueID is a unique identifier of the parent mount (or of
	// self for the root of this mount namespace's mount tree).
	//
	// It is only set when statmount(2) is used (Linux 6.13+), so it may be
	// 0 even if UniqueID is set.
	ParentUniqueID uint64
}
