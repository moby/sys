package mountinfo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	// Do not use filepath.Join, as it cleans the path.
	dot := dir + "/."
	dotdot := dir + "/.."

	for name, fn := range mountAtImpls() {
		for _, path := range []string{dir, dot, dir + "/"} {
			info, err := fn(path)
			if err != nil || info == nil {
				t.Fatalf("%s(%s): got %+v, %v", name, path, info, err)
			}
			if info.Mountpoint != dir || !strings.HasPrefix(info.Options, "ro") {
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

// TestMountAtHidden checks that a mount hidden by a mount on its parent
// directory is not returned.
func TestMountAtHidden(t *testing.T) {
	dir := t.TempDir()
	tMount(t, "tmpfs", dir, "tmpfs", 0)
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	tMount(t, "tmpfs", sub, "tmpfs", 0)

	// Hide the mount on sub by mounting over its parent, and create
	// a regular directory with the same name in the new mount.
	tMount(t, "tmpfs", dir, "tmpfs", 0)
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	for name, fn := range mountAtImpls() {
		if info, err := fn(sub); err != nil || info != nil {
			t.Errorf("%s(%s): want nil, nil, got %+v, %v", name, sub, info, err)
		}
	}
}

// TestVisibleMountAt checks visibleMountAt against mount trees which are
// hard to set up for real.
func TestVisibleMountAt(t *testing.T) {
	for _, tc := range []struct {
		desc   string
		mounts []*Info
		path   string
		wantID int // 0 means no visible mount.
	}{
		{
			desc: "root is its own parent",
			mounts: []*Info{
				{ID: 1, Parent: 1, Mountpoint: "/"},
			},
			path:   "/",
			wantID: 1,
		},
		{
			desc: "child of root which is its own parent",
			mounts: []*Info{
				{ID: 1, Parent: 1, Mountpoint: "/"},
				{ID: 2, Parent: 1, Mountpoint: "/a"},
			},
			path:   "/a",
			wantID: 2,
		},
		{
			desc: "overmounted root which is its own parent",
			mounts: []*Info{
				{ID: 1, Parent: 1, Mountpoint: "/"},
				{ID: 2, Parent: 1, Mountpoint: "/"},
			},
			path:   "/",
			wantID: 2,
		},
		{
			desc: "stacked, not in mount order",
			mounts: []*Info{
				{ID: 3, Parent: 2, Mountpoint: "/a"},
				{ID: 1, Parent: 0, Mountpoint: "/"},
				{ID: 2, Parent: 1, Mountpoint: "/a"},
			},
			path:   "/a",
			wantID: 3,
		},
		{
			desc: "hidden by a sibling",
			mounts: []*Info{
				{ID: 1, Parent: 0, Mountpoint: "/"},
				{ID: 2, Parent: 1, Mountpoint: "/a/sub"},
				{ID: 3, Parent: 1, Mountpoint: "/a"},
			},
			path: "/a/sub",
		},
		{
			desc: "ancestor hidden by a sibling",
			mounts: []*Info{
				{ID: 1, Parent: 0, Mountpoint: "/"},
				{ID: 2, Parent: 1, Mountpoint: "/a/b"},
				{ID: 3, Parent: 2, Mountpoint: "/a/b/c"},
				{ID: 4, Parent: 1, Mountpoint: "/a"},
			},
			path: "/a/b/c",
		},
		{
			// In a chroot whose root is not a mount point, the
			// mount containing the root is not shown.
			desc: "hidden by a sibling, no parent",
			mounts: []*Info{
				{ID: 2, Parent: 1, Mountpoint: "/a/sub"},
				{ID: 3, Parent: 1, Mountpoint: "/a"},
			},
			path: "/a/sub",
		},
		{
			desc: "not hidden, no parent",
			mounts: []*Info{
				{ID: 2, Parent: 1, Mountpoint: "/a/sub"},
				{ID: 3, Parent: 1, Mountpoint: "/b"},
			},
			path:   "/a/sub",
			wantID: 2,
		},
		{
			desc: "not a mount point",
			mounts: []*Info{
				{ID: 1, Parent: 0, Mountpoint: "/"},
				{ID: 2, Parent: 1, Mountpoint: "/a"},
			},
			path: "/a/sub",
		},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			gotID := 0
			if m := visibleMountAt(tc.mounts, tc.path); m != nil {
				gotID = m.ID
			}
			if gotID != tc.wantID {
				t.Errorf("want mount ID %d, got %d", tc.wantID, gotID)
			}
		})
	}
}

// TestMountAtAllMounts checks that all MountAt implementations agree with
// MountOf for all (reachable) mount points in the system.
func TestMountAtAllMounts(t *testing.T) {
	// MountOf's fallback does not account for hidden mounts, so it
	// cannot be used as a reference without mount ID support.
	if !statxMountIDSupported() {
		t.Skip("requires statx mount ID support")
	}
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
