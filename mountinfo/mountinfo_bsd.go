//go:build freebsd || openbsd || darwin

package mountinfo

import "golang.org/x/sys/unix"

// parseMountTable returns information about mounted filesystems
func parseMountTable(filter FilterFunc) ([]*Info, error) {
	count, err := unix.Getfsstat(nil, unix.MNT_WAIT)
	if err != nil {
		return nil, err
	}

	entries := make([]unix.Statfs_t, count)
	_, err = unix.Getfsstat(entries, unix.MNT_WAIT)
	if err != nil {
		return nil, err
	}

	var out []*Info
	for _, entry := range entries {
		mountinfo := getMountinfo(&entry)

		var skip, stop bool
		if filter != nil {
			// filter out entries we're not interested in
			skip, stop = filter(mountinfo)
		}

		if !skip {
			out = append(out, mountinfo)
		}
		if stop {
			break
		}
	}
	return out, nil
}

func mounted(path string) (bool, error) {
	path, err := normalizePath(path)
	if err != nil {
		return false, err
	}
	// Fast path: compare st.st_dev fields.
	// This should always work for FreeBSD and OpenBSD.
	mounted, err := mountedByStat(path)
	if err == nil {
		return mounted, nil
	}

	// Fallback to parsing mountinfo
	return mountedByMountinfo(path)
}

func mountOf(path string) (*Info, error) {
	return mountOfByParentsSlow(path)
}

func mountAt(path string) (*Info, error) {
	return mountAtSlow(path)
}

// visibleMountAt returns the visible mount on path, or nil if there is none.
// The mounts must include all the mounts on path and its parent directories,
// in the order returned by GetMounts.
//
// There are no mount IDs on BSDs, so rely on the order of mounts, which is
// the order they were mounted in: the last mount on path is the topmost one,
// and it is visible unless a parent directory of path was mounted over later.
func visibleMountAt(mounts []*Info, path string) *Info {
	var res *Info
	for _, m := range mounts {
		if m.Mountpoint == path {
			res = m
		} else if isParentDir(m.Mountpoint, path) {
			res = nil // Hides everything under it.
		}
	}
	return res
}

func submounts(path string) ([]*Info, error) {
	return submountsByPrefixSlow(path)
}
