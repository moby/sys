package mount

import (
	"golang.org/x/sys/unix"
)

// broflags is the combination of bind and read only.
const broflags = unix.MS_BIND | unix.MS_RDONLY

// isremount returns true if either device name or flags identify a remount request, false otherwise.
func isremount(device string, flags uintptr) bool {
	switch {
	// We treat device "" and "none" as a remount request to provide compatibility with
	// requests that don't explicitly set MS_REMOUNT such as those manipulating bind mounts.
	case flags&unix.MS_REMOUNT != 0, device == "", device == "none":
		return true
	default:
		return false
	}
}

// mount mounts device on target. Propagation options are passed separately in
// propFlags and applied in a second mount(2) call, because MS_REC in flags
// requests a recursive bind (rbind) whereas MS_REC in propFlags requests a
// recursive propagation change (e.g. rprivate).
func mount(device, target, mType string, flags, propFlags uintptr, data string) error {
	if !isremount(device, flags) || data != "" {
		// Initial call applying all non-propagation flags for mount
		// or remount with changed data
		if err := unix.Mount(device, target, mType, flags, data); err != nil {
			return &mountError{
				op:     "mount",
				source: device,
				target: target,
				flags:  flags,
				data:   data,
				err:    err,
			}
		}
	}

	if propFlags != 0 {
		// Change the propagation type.
		if err := unix.Mount("", target, "", propFlags, ""); err != nil {
			return &mountError{
				op:     "remount",
				target: target,
				flags:  propFlags,
				err:    err,
			}
		}
	}

	if flags&broflags == broflags {
		// Remount the bind to apply read only.
		if err := unix.Mount("", target, "", flags|unix.MS_REMOUNT, ""); err != nil {
			return &mountError{
				op:     "remount-ro",
				target: target,
				flags:  flags | unix.MS_REMOUNT,
				err:    err,
			}
		}
	}

	return nil
}
