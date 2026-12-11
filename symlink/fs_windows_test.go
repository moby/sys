// Licensed under the Apache License, Version 2.0; See LICENSE.APACHE

package symlink_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/moby/sys/symlink"
)

// forEachWinsymlink runs f once per os.Lstat junction behavior. This module's
// go directive defaults to winsymlink=0, which reports junctions as
// os.ModeSymlink; winsymlink=1, the Go 1.23 default, does not. Toolchains
// older than Go 1.23 ignore the setting.
func forEachWinsymlink(t *testing.T, f func(t *testing.T)) {
	for _, mode := range []string{"0", "1"} {
		t.Run("winsymlink-"+mode, func(t *testing.T) {
			t.Setenv("GODEBUG", "winsymlink="+mode)
			f(t)
		})
	}
}

// mkJunction creates a junction at link pointing to a new temporary directory
// and returns the target as reported by os.Readlink.
func mkJunction(t *testing.T, link string) string {
	t.Helper()
	target := t.TempDir()
	cmd := exec.Command("cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `/c mklink /J "` + link + `" "` + target + `"`,
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mklink /J failed: %v: %s", err, out)
	}
	dest, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	return dest
}

func TestFollowSymlinkInScopeJunction(t *testing.T) {
	forEachWinsymlink(t, func(t *testing.T) {
		root := t.TempDir()
		link := filepath.Join(root, "junction")
		dest := mkJunction(t, link)

		got, err := symlink.FollowSymlinkInScope(filepath.Join(link, "file"), root)
		if err != nil {
			t.Fatal(err)
		}
		// The junction target must be re-rooted inside root.
		want := filepath.Join(root, dest[len(filepath.VolumeName(dest)):], "file")
		if got != want {
			t.Fatalf("FollowSymlinkInScope() = %q, want %q", got, want)
		}

		gotLink, err := symlink.EvalSymlinks(link)
		if err != nil {
			t.Fatal(err)
		}
		wantLink, err := symlink.EvalSymlinks(dest)
		if err != nil {
			t.Fatal(err)
		}
		if gotLink != wantLink {
			t.Fatalf("EvalSymlinks(junction) = %q, want %q", gotLink, wantLink)
		}
	})
}

func TestFollowSymlinkInScopeLongJunction(t *testing.T) {
	forEachWinsymlink(t, func(t *testing.T) {
		root := t.TempDir()
		// Create the junction at a short path so mklink's own path-length
		// limits do not prevent testing the resolver beyond MAX_PATH.
		link := filepath.Join(root, "junction")
		dest := mkJunction(t, link)

		component := strings.Repeat("long", 25)
		dir := filepath.Join(root, component, component, component)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		longLink := filepath.Join(dir, "junction")
		if err := os.Rename(link, longLink); err != nil {
			t.Fatal(err)
		}

		got, err := symlink.FollowSymlinkInScope(filepath.Join(longLink, "file"), root)
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(root, dest[len(filepath.VolumeName(dest)):], "file")
		if got != want {
			t.Fatalf("FollowSymlinkInScope() = %q, want %q", got, want)
		}
	})
}

func TestScopedLinkTarget(t *testing.T) {
	tests := []struct {
		name    string
		target  string
		want    string
		wantErr bool
	}{
		{name: "relative", target: `dir\file`, want: `dir\file`},
		{name: "root relative", target: `\dir\file`, want: `\dir\file`},
		{name: "drive absolute", target: `C:\dir\file`, want: `\dir\file`},
		{name: "extended drive absolute", target: `\\?\C:\dir\file`, want: `\dir\file`},
		{name: "drive root", target: `D:\`, want: `\`},
		{name: "drive relative", target: `C:dir\file`, wantErr: true},
		{name: "UNC", target: `\\server\share\dir`, wantErr: true},
		{name: "volume GUID", target: `\\?\Volume{01234567-89ab-cdef-0123-456789abcdef}\dir`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := symlink.ScopedLinkTarget(tt.target)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("scopedLinkTarget(%q) = %q, want an error", tt.target, got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("scopedLinkTarget(%q) = %q, want %q", tt.target, got, tt.want)
			}
		})
	}
}
