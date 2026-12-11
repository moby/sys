package mountinfo

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// mountAtImpls returns all implementations of mountAt to check.
// Each one takes a non-normalized path.
func mountAtImpls() map[string]func(string) (*Info, error) {
	return map[string]func(string) (*Info, error){
		"MountAt": MountAt,
		"slow":    mountAtSlow,
		"MountAtNoStatmount": func(path string) (*Info, error) {
			noStatmount = true
			defer func() { noStatmount = false }()
			return MountAt(path)
		},
	}
}

func TestMountAt(t *testing.T) {
	for _, tc := range testMounts {
		t.Run(tc.desc, func(t *testing.T) {
			path := tc.prepare(t)

			for name, fn := range mountAtImpls() {
				info, err := fn(path)
				switch {
				case tc.isNotExist:
					if !errors.Is(err, os.ErrNotExist) {
						t.Errorf("%s: want ErrNotExist, got %v", name, err)
					}
				case err != nil:
					t.Errorf("%s: %v", name, err)
				case !tc.isMount:
					if info != nil {
						t.Errorf("%s: want nil, got %+v", name, info)
					}
				case info == nil:
					t.Errorf("%s: want a mount, got nil", name)
				default:
					// For a mount point, the result must be
					// the same as that of MountOf.
					want, err := MountOf(path)
					if err != nil {
						t.Fatal(err)
					}
					if got, want := infoNoUnique(info), infoNoUnique(want); got != want {
						t.Errorf("%s: mismatch:\n got  %+v\n want %+v", name, got, want)
					}
					if name == "slow" {
						continue
					}
					// UniqueID does not depend on statmount.
					if id := statxUniqueID(t, path); info.UniqueID != id {
						t.Errorf("%s: want UniqueID %d, got %d", name, id, info.UniqueID)
					}
				}
			}
		})
	}
}

// TestMountAtOvermount checks that MountAt returns the topmost mount if
// several mounts are stacked on the same mount point, and that paths under
// a mount point are not mount points.
func TestMountAtOvermount(t *testing.T) {
	dir := t.TempDir()
	tMount(t, "tmpfs", dir, "tmpfs", 0)
	tMount(t, "tmpfs", dir, "tmpfs", unix.MS_RDONLY)
	sub := filepath.Join(dir, "sub")
	// The topmost mount is read-only, so use a path which exists anyway.
	dot := filepath.Join(dir, ".")
	dotdot := filepath.Join(dir, "..")

	for name, fn := range mountAtImpls() {
		for _, path := range []string{dir, dot, dir + "/"} {
			info, err := fn(path)
			if err != nil || info == nil {
				t.Fatalf("%s(%s): got %+v, %v", name, path, info, err)
			}
			if info.Mountpoint != dir || info.Options[:2] != "ro" {
				t.Errorf("%s(%s): expected topmost (ro) mount on %s, got %+v", name, path, dir, info)
			}
		}
		if _, err := fn(sub); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s(%s): want ErrNotExist, got %v", name, sub, err)
		}
		// The parent of dir (a temporary directory) is not a mount point.
		if info, err := fn(dotdot); err != nil || info != nil {
			t.Errorf("%s(%s): want nil, nil, got %+v, %v", name, dotdot, info, err)
		}
	}
}

// TestMountAtAllMounts checks that all MountAt implementations agree with
// MountOf for all (reachable) mount points in the system.
func TestMountAtAllMounts(t *testing.T) {
	mounts, err := GetMounts(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mounts {
		if !mountReachable(t, m) {
			continue
		}
		want, err := MountOf(m.Mountpoint)
		if err != nil {
			// Raced with umount, or no permission.
			t.Logf("MountOf(%s): %v (ignored)", m.Mountpoint, err)
			continue
		}
		if want.Mountpoint != m.Mountpoint {
			// Hidden by another mount.
			continue
		}
		for name, fn := range mountAtImpls() {
			info, err := fn(m.Mountpoint)
			if err != nil || info == nil {
				t.Errorf("%s(%s): got %+v, %v", name, m.Mountpoint, info, err)
				continue
			}
			if got, want := infoNoUnique(info), infoNoUnique(want); got != want {
				t.Errorf("%s(%s): mismatch:\n got  %+v\n want %+v", name, m.Mountpoint, got, want)
			}
		}
	}
}

func BenchmarkMountAt(b *testing.B) {
	notMount := b.TempDir()
	for _, bc := range []struct {
		name, path string
	}{
		{"mount", "/proc"},
		{"notMount", notMount},
	} {
		b.Run(bc.name+"/MountAt", func(b *testing.B) {
			for b.Loop() {
				_, _ = MountAt(bc.path)
			}
		})
		b.Run(bc.name+"/SingleEntryFilter", func(b *testing.B) {
			for b.Loop() {
				_, _ = GetMounts(SingleEntryFilter(bc.path))
			}
		})
	}
}
