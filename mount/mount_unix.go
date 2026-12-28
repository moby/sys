//go:build !windows

package mount

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/moby/sys/mountinfo"
	"golang.org/x/sys/unix"
)

// Mount will mount filesystem according to the specified configuration.
// Options must be specified like the mount or fstab unix commands:
// "opt1=val1,opt2=val2". See flags.go for supported option flags.
func Mount(device, target, mType, options string) error {
	flag, data := parseOptions(options)
	return mount(device, target, mType, uintptr(flag), data)
}

// Unmount lazily unmounts a filesystem on supported platforms, otherwise does
// a normal unmount. If target is not a mount point, no error is returned.
func Unmount(target string) error {
	err := unix.Unmount(target, mntDetach)
	if err == nil || err == unix.EINVAL {
		// Ignore "not mounted" error here. Note the same error
		// can be returned if flags are invalid, so this code
		// assumes that the flags value is always correct.
		return nil
	}

	return &mountError{
		op:     "umount",
		target: target,
		flags:  uintptr(mntDetach),
		err:    err,
	}
}

// RecursiveUnmount unmounts the target and all mounts underneath, starting
// with the deepest mount first. The argument does not have to be a mount
// point itself, and can be a relative path or contain symlinks.
//
// If target is a mount point, it is unmounted (together with all the mounts
// stacked on it, and their submounts) without reading the mount table. In
// this case, mounts that were hidden by the mounts on target (for example,
// target/sub mounted before target was mounted over) are uncovered, but not
// unmounted. Most callers do not need to care about this; those who do can
// call RecursiveUnmount again (as target is no longer a mount point, the
// second call reads the mount table and unmounts what is left).
func RecursiveUnmount(target string) error {
	// Fast path, works if target is a mount point that can be unmounted.
	// On Linux, mntDetach flag ensures a recursive unmount.  For other
	// platforms, if there are submounts, we'll get EBUSY (and fall back
	// to the slow path). NOTE we do not ignore EINVAL here as target might
	// not be a mount point itself (but there can be mounts underneath).
	//
	// Since unmount only removes the topmost of the mounts stacked on
	// target (making the one below visible), repeat it until target is
	// no longer a mount point (EINVAL).
	unmounted := false
	for {
		err := unix.Unmount(target, mntDetach)
		if err == nil {
			unmounted = true
			continue
		}
		if unmounted && err == unix.EINVAL {
			return nil
		}
		break
	}

	// Slow path: get all submounts, sort, unmount one by one.
	//
	// Unmounting a mount may uncover the mounts it was hiding, such as the
	// lower mounts stacked on the same mount point, with their submounts.
	// Unless unmount is recursive (as with MNT_DETACH on Linux), those can
	// not be unmounted in the same pass, so repeat as long as there is
	// progress.
	for {
		mounts, err := mountinfo.Submounts(target)
		if err != nil {
			// Target can not be resolved (e.g. it does not exist,
			// or is hidden by another mount), but there still
			// can be mounts under it, so look it up as is.
			mounts, err = mountinfo.GetMounts(mountinfo.PrefixFilter(target))
			if err != nil {
				return err
			}
		}

		// Make the deepest mount be first
		slices.SortFunc(mounts, func(a, b *mountinfo.Info) int {
			return cmp.Compare(len(b.Mountpoint), len(a.Mountpoint))
		})

		var (
			suberr, lastErr   error
			progress, pending bool
			lastMount         = len(mounts) - 1
		)
		for i, m := range mounts {
			err := unix.Unmount(m.Mountpoint, mntDetach)
			if err == nil {
				progress = true
				continue
			}
			pending = true
			if err == unix.EINVAL {
				// Not a mount point (yet), e.g. a hidden mount.
				continue
			}
			err = &mountError{
				op:     "umount",
				target: m.Mountpoint,
				flags:  uintptr(mntDetach),
				err:    err,
			}
			if i == lastMount {
				lastErr = err
			} else if suberr == nil {
				// This is a submount, we can ignore the error for now,
				// the final unmount will fail if this is a real problem.
				// With that in mind, the _first_ failed unmount error
				// might be the real error cause, so let's keep it.
				suberr = err
			}
		}
		if pending && progress {
			continue
		}
		if lastErr != nil && suberr != nil {
			return fmt.Errorf("%w (possible cause: %w)", lastErr, suberr)
		}
		return lastErr
	}
}
