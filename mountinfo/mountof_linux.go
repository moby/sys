package mountinfo

import (
	"fmt"
	"os"
	"runtime"

	"golang.org/x/sys/unix"
)

func mountOf(path string) (*Info, error) {
	return mountOfStatx(path, false)
}

func mountAt(path string) (*Info, error) {
	return mountOfStatx(path, true)
}

// mountOfStatx implements MountOf and, if at is set, MountAt (i.e. nil is
// returned if path is not a mount point).
func mountOfStatx(path string, at bool) (*Info, error) {
	slow := mountOfByParentsSlow
	if at {
		slow = mountAtSlow
	}

	// Make sure the mount namespace does not change in between the calls.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Use AT_NO_AUTOMOUNT to be consistent with Mounted.
	const flags = unix.AT_NO_AUTOMOUNT
	var st unix.Statx_t
	err := unix.Statx(unix.AT_FDCWD, path, flags, unix.STATX_MNT_ID_UNIQUE, &st)
	if err != nil {
		if !isUnsupported(err) {
			return nil, &os.PathError{Op: "statx", Path: path, Err: err}
		}
		// No statx (or blocked by seccomp).
		return slow(path)
	}

	if at {
		// STATX_ATTR_MOUNT_ROOT requires Linux 5.8+.
		if st.Attributes_mask&unix.STATX_ATTR_MOUNT_ROOT == 0 {
			return slow(path)
		}
		if st.Attributes&unix.STATX_ATTR_MOUNT_ROOT == 0 {
			// Not a mount point.
			return nil, nil
		}
	}

	// Fast path: statx + statmount (Linux 6.8+, all Info fields need 6.13+).
	if st.Mask&unix.STATX_MNT_ID_UNIQUE != 0 {
		info, err := statmount(st.Mnt_id)
		if !isUnsupported(err) {
			return info, err
		}
		return mountOfUnique(path)
	}

	// Slower path: statx + mountinfo by mount ID (Linux 5.8+).
	if st.Mask&unix.STATX_MNT_ID != 0 {
		return mountOfByID(int(st.Mnt_id))
	}

	// Slowest path.
	return slow(path)
}

// visibleMountAt returns the visible mount on path, or nil if there is none.
// The mounts must include all the mounts on path and its parent directories.
//
// Rather than relying on the order of mounts (which is not always the order
// they were mounted in, e.g. if a mount was moved), use the mount tree. A
// mount is visible if it is not overmounted, and neither it nor any of its
// ancestors is hidden by a sibling mount on its parent directory.
func visibleMountAt(mounts []*Info, path string) *Info {
	byID := make(map[int]*Info, len(mounts))
	for _, m := range mounts {
		byID[m.ID] = m
	}
	hidden := func(m *Info) bool {
		for {
			// Check the siblings first, as the parent may be missing
			// (e.g. in a chroot whose root is not a mount point). The
			// root of the mount tree is its own parent, not a sibling.
			for _, o := range mounts {
				if o.Parent == m.Parent && o.ID != o.Parent && isParentDir(o.Mountpoint, m.Mountpoint) {
					return true
				}
			}
			p := byID[m.Parent]
			if p == nil || p == m {
				return false
			}
			m = p
		}
	}
	for _, m := range mounts {
		if m.Mountpoint != path {
			continue
		}
		overmounted := false
		for _, o := range mounts {
			// The root of the mount tree is its own parent.
			if o != m && o.Parent == m.ID && o.Mountpoint == path {
				overmounted = true
				break
			}
		}
		if !overmounted && !hidden(m) {
			return m
		}
	}
	return nil
}

// mountOfUnique is used when the kernel supports unique mount IDs, but not
// (all the needed features of) statmount. It gets Info from mountinfo, and
// adds UniqueID to it.
func mountOfUnique(path string) (*Info, error) {
	// Use a file descriptor, so that both IDs are of the same mount, and
	// the mount can not go away (and its ID can not be reused).
	fd, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	defer unix.Close(fd)

	const flags = unix.AT_EMPTY_PATH | unix.AT_NO_AUTOMOUNT
	var st unix.Statx_t
	if err := unix.Statx(fd, "", flags, unix.STATX_MNT_ID_UNIQUE, &st); err != nil {
		return nil, &os.PathError{Op: "statx", Path: path, Err: err}
	}
	uniqueID := st.Mnt_id
	if err := unix.Statx(fd, "", flags, unix.STATX_MNT_ID, &st); err != nil {
		return nil, &os.PathError{Op: "statx", Path: path, Err: err}
	}
	info, err := mountOfByID(int(st.Mnt_id))
	if err != nil {
		return nil, err
	}
	info.UniqueID = uniqueID
	return info, nil
}

// mountOfByID returns Info of a mount with a given (non-unique) mount ID.
func mountOfByID(id int) (*Info, error) {
	mounts, err := GetMounts(func(m *Info) (skip, stop bool) {
		return m.ID != id, m.ID == id
	})
	if err != nil {
		return nil, err
	}
	if len(mounts) == 0 {
		// Unmounted since statx.
		return nil, fmt.Errorf("mount ID %d: %w", id, unix.ENOENT)
	}
	return mounts[0], nil
}
