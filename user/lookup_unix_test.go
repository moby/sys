//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package user_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/moby/sys/user"
)

func TestLookupUserFileFilter(t *testing.T) {
	const passwdContent = `
+alice:x:1000:0::/root:/bin/sh
alice:x:1000:1000::/home/alice:/bin/sh
-bob:x:1001:0::/root:/bin/sh
bob:x:1001:1001::/home/bob:/bin/sh
+extra:x:1002:0::/root:/bin/sh
-extra:x:1003:0::/root:/bin/sh
`
	path := filepath.Join(t.TempDir(), "passwd")
	if err := os.WriteFile(path, []byte(passwdContent), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		doc     string
		filter  func(user.User) bool
		expName string
		expErr  error
	}{
		{
			doc:     "nil filter",
			expName: "alice",
		},
		{
			doc:     "lookup by name",
			filter:  func(u user.User) bool { return u.Name == "alice" },
			expName: "alice",
		},
		{
			doc:    "leading plus in name",
			filter: func(u user.User) bool { return u.Name == "+alice" },
			expErr: user.ErrNoPasswdEntries,
		},
		{
			doc:    "leading minus in name",
			filter: func(u user.User) bool { return u.Name == "-bob" },
			expErr: user.ErrNoPasswdEntries,
		},
		{
			doc:     "leading plus must not shadow uid",
			filter:  func(u user.User) bool { return u.Uid == 1000 },
			expName: "alice",
		},
		{
			doc:     "leading minus must not shadow uid",
			filter:  func(u user.User) bool { return u.Uid == 1001 },
			expName: "bob",
		},
		{
			doc:    "uid with only leading plus entry",
			filter: func(u user.User) bool { return u.Uid == 1002 },
			expErr: user.ErrNoPasswdEntries,
		},
		{
			doc:    "uid with only leading minus entry",
			filter: func(u user.User) bool { return u.Uid == 1003 },
			expErr: user.ErrNoPasswdEntries,
		},
		{
			doc:    "missing name",
			filter: func(u user.User) bool { return u.Name == "missing" },
			expErr: user.ErrNoPasswdEntries,
		},
		{
			doc:    "missing uid",
			filter: func(u user.User) bool { return u.Uid == 9999 },
			expErr: user.ErrNoPasswdEntries,
		},
	}

	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			u, err := user.LookupUserFileFilter(path, tc.filter)
			if !errors.Is(err, tc.expErr) {
				t.Fatalf("expected error %v, got %v", tc.expErr, err)
			}
			if u.Name != tc.expName {
				t.Fatalf("expected user %q, got %q", tc.expName, u.Name)
			}
		})
	}
}

func TestLookupGroupFileFilter(t *testing.T) {
	const groupContent = `
+alice:x:1000:
alice:x:1000:
-bob:x:1001:
bob:x:1001:
+extra:x:1002:
-extra:x:1003:
`
	path := filepath.Join(t.TempDir(), "group")
	if err := os.WriteFile(path, []byte(groupContent), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		doc     string
		filter  func(user.Group) bool
		expName string
		expErr  error
	}{
		{
			doc:     "nil filter",
			expName: "alice",
		},
		{
			doc:     "lookup by name",
			filter:  func(g user.Group) bool { return g.Name == "alice" },
			expName: "alice",
		},
		{
			doc:    "leading plus in name",
			filter: func(g user.Group) bool { return g.Name == "+alice" },
			expErr: user.ErrNoGroupEntries,
		},
		{
			doc:    "leading minus in name",
			filter: func(g user.Group) bool { return g.Name == "-bob" },
			expErr: user.ErrNoGroupEntries,
		},
		{
			doc:     "leading plus must not shadow gid",
			filter:  func(g user.Group) bool { return g.Gid == 1000 },
			expName: "alice",
		},
		{
			doc:     "leading minus must not shadow gid",
			filter:  func(g user.Group) bool { return g.Gid == 1001 },
			expName: "bob",
		},
		{
			doc:    "gid with only leading plus entry",
			filter: func(g user.Group) bool { return g.Gid == 1002 },
			expErr: user.ErrNoGroupEntries,
		},
		{
			doc:    "gid with only leading minus entry",
			filter: func(g user.Group) bool { return g.Gid == 1003 },
			expErr: user.ErrNoGroupEntries,
		},
		{
			doc:    "missing name",
			filter: func(g user.Group) bool { return g.Name == "missing" },
			expErr: user.ErrNoGroupEntries,
		},
		{
			doc:    "missing gid",
			filter: func(g user.Group) bool { return g.Gid == 9999 },
			expErr: user.ErrNoGroupEntries,
		},
	}

	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			g, err := user.LookupGroupFileFilter(path, tc.filter)
			if !errors.Is(err, tc.expErr) {
				t.Fatalf("expected error %v, got %v", tc.expErr, err)
			}
			if g.Name != tc.expName {
				t.Fatalf("expected group %q, got %q", tc.expName, g.Name)
			}
		})
	}
}
