package mount

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/moby/sys/mountinfo"
)

func TestMount(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("root required")
	}

	source := t.TempDir()
	// Ensure we have a known start point by mounting tmpfs with given options
	if err := Mount("tmpfs", source, "tmpfs", "private"); err != nil {
		t.Fatal(err)
	}
	defer ensureUnmount(t, source)
	validateMount(t, source, "", "", "")
	if t.Failed() {
		t.FailNow()
	}

	target := t.TempDir()

	tests := []struct {
		source           string
		ftype            string
		options          string
		expectedOpts     string
		expectedOptional string
		expectedVFS      string
	}{
		// No options
		{"tmpfs", "tmpfs", "", "", "", ""},
		// tmpfs mount with noexec set
		{"tmpfs", "tmpfs", "noexec", "noexec", "", ""},
		// Default rw / ro test
		{source, "", "bind", "", "", ""},
		{source, "", "bind,private", "", "", ""},
		{source, "", "bind,shared", "", "shared", ""},
		{source, "", "bind,slave", "", "master", ""},
		{source, "", "bind,unbindable", "", "unbindable", ""},
		// Read Write tests
		{source, "", "bind,rw", "rw", "", ""},
		{source, "", "bind,rw,private", "rw", "", ""},
		{source, "", "bind,rw,shared", "rw", "shared", ""},
		{source, "", "bind,rw,slave", "rw", "master", ""},
		{source, "", "bind,rw,unbindable", "rw", "unbindable", ""},
		// Read Only tests
		{source, "", "bind,ro", "ro", "", ""},
		{source, "", "bind,ro,private", "ro", "", ""},
		{source, "", "bind,ro,shared", "ro", "shared", ""},
		{source, "", "bind,ro,slave", "ro", "master", ""},
		{source, "", "bind,ro,unbindable", "ro", "unbindable", ""},
		// Remount tests to change per filesystem options
		{"", "", "remount,size=128k", "rw", "", "rw,size=128k"},
		{"", "", "remount,ro,size=128k", "ro", "", "ro,size=128k"},
	}

	for _, tc := range tests {
		ftype, options := tc.ftype, tc.options
		if tc.ftype == "" {
			ftype = "none"
		}
		if tc.options == "" {
			options = "none"
		}

		t.Run(fmt.Sprintf("%v-%v", ftype, options), func(t *testing.T) {
			if strings.Contains(tc.options, "slave") {
				// Slave requires a shared source
				if err := MakeShared(source); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := MakePrivate(source); err != nil {
						t.Fatal(err)
					}
				}()
			}
			if strings.Contains(tc.options, "remount") {
				// create a new mount to remount first
				if err := Mount("tmpfs", target, "tmpfs", ""); err != nil {
					t.Fatal(err)
				}
			}
			if err := Mount(tc.source, target, tc.ftype, tc.options); err != nil {
				t.Fatal(err)
			}
			defer ensureUnmount(t, target)
			validateMount(t, target, tc.expectedOpts, tc.expectedOptional, tc.expectedVFS)
		})
	}
}

// mountOf returns the information about the mount on mnt,
// failing the test if mnt is not a mount point.
func mountOf(t *testing.T, mnt string) *mountinfo.Info {
	t.Helper()
	mi, err := mountinfo.MountOf(mnt)
	if err != nil {
		t.Fatal(err)
	}
	if mi.Mountpoint != mnt {
		t.Fatalf("%q is not a mount point (it belongs to the mount on %q)", mnt, mi.Mountpoint)
	}
	return mi
}

// validateMount checks that mnt has the given options. The optional argument
// is either empty, or one of "shared", "master", or "unbindable".
func validateMount(t *testing.T, mnt string, opts, optional, vfs string) {
	t.Helper()

	mi := mountOf(t, mnt)
	// The parent mount is the one which the directory containing mnt
	// belongs to. A mount may inherit some properties from its parent.
	p, err := mountinfo.MountOf(filepath.Dir(mnt))
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != mi.Parent {
		t.Fatalf("mount %q: expected parent ID %d, got %d (%q)", mnt, mi.Parent, p.ID, p.Mountpoint)
	}

	// Validate Options
	checkOpts(t, "mount option", mi.Options, opts, append(strings.Split(p.Options, ","), "relatime")...)

	// Validate Optional
	_, shared := mi.PeerGroup()
	_, pShared := p.PeerGroup()
	_, slave := mi.Master()
	_, pSlave := p.Master()
	for _, f := range []struct {
		name        string
		got, parent bool
	}{
		{"shared", shared, pShared},
		{"master", slave, pSlave},
		{"unbindable", mi.Unbindable(), p.Unbindable()},
	} {
		switch want := optional == f.name; {
		case want && !f.got:
			t.Errorf("missing optional field %q, found %q", f.name, mi.Optional)
		case !want && f.got && !f.parent:
			t.Errorf("unexpected optional field %q, expected %q", f.name, optional)
		}
	}

	// Validate VFS if set
	if vfs != "" {
		checkOpts(t, "vfs option", mi.VFSOptions, vfs,
			"seclabel",           // can be added by selinux
			"inode64", "inode32", // can be added by kernel 5.9+
		)
	}
}

// checkOpts checks that a comma-separated list of options got has all the
// options from want, and no other options except for those in allowed.
func checkOpts(t *testing.T, kind, got, want string, allowed ...string) {
	t.Helper()

	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return r == ',' })
	}
	gotOpts, wantOpts := split(got), split(want)
	for _, opt := range wantOpts {
		if !slices.Contains(gotOpts, opt) {
			t.Errorf("missing %s %q, found %q", kind, opt, got)
		}
	}
	for _, opt := range gotOpts {
		if !slices.Contains(wantOpts, opt) && !slices.Contains(allowed, opt) {
			t.Errorf("unexpected %s %q, expected %q", kind, opt, want)
		}
	}
}
