package user_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/moby/sys/user"
)

func TestParseLine(t *testing.T) {
	var (
		a, b string
		c    []string
		d, e int
	)

	if !user.ParseLine([]byte(""), &a, &b) {
		t.Fatal("unexpected malformed record")
	}
	if a != "" || b != "" {
		t.Fatalf("a and b should be empty ('%v', '%v')", a, b)
	}

	if !user.ParseLine([]byte("a"), &a, &b) {
		t.Fatal("unexpected malformed record")
	}
	if a != "a" || b != "" {
		t.Fatalf("a should be 'a' and b should be empty ('%v', '%v')", a, b)
	}

	if !user.ParseLine([]byte("bad boys:corny cows"), &a, &b) {
		t.Fatal("unexpected malformed record")
	}
	if a != "bad boys" || b != "corny cows" {
		t.Fatalf("a should be 'bad boys' and b should be 'corny cows' ('%v', '%v')", a, b)
	}

	if !user.ParseLine([]byte(""), &c) {
		t.Fatal("unexpected malformed record")
	}
	if len(c) != 0 {
		t.Fatalf("c should be empty (%#v)", c)
	}

	if !user.ParseLine([]byte("d,e,f:g:h:i,j,k"), &c, &a, &b, &c) {
		t.Fatal("unexpected malformed record")
	}
	if a != "g" || b != "h" || len(c) != 3 || c[0] != "i" || c[1] != "j" || c[2] != "k" {
		t.Fatalf("a should be 'g', b should be 'h', and c should be ['i','j','k'] ('%v', '%v', '%#v')", a, b, c)
	}

	if !user.ParseLine([]byte("::::::::::"), &a, &b, &c) {
		t.Fatal("unexpected malformed record")
	}
	if a != "" || b != "" || len(c) != 0 {
		t.Fatalf("a, b, and c should all be empty ('%v', '%v', '%#v')", a, b, c)
	}

	if user.ParseLine([]byte("not a number"), &d) {
		t.Fatal("expected malformed record")
	}
	if d != 0 {
		t.Fatalf("d should be 0 (%v)", d)
	}

	if !user.ParseLine([]byte("b:12:c"), &a, &d, &b) {
		t.Fatal("unexpected malformed record")
	}
	if a != "b" || b != "c" || d != 12 {
		t.Fatalf("a should be 'b' and b should be 'c', and d should be 12 ('%v', '%v', %v)", a, b, d)
	}

	// partial line, missing numeric value
	if user.ParseLine([]byte("a:b:3"), &a, &b, &d, &e) {
		t.Fatal("expected malformed record")
	}
	if a != "a" || b != "b" || d != 3 || e != 0 {
		t.Fatalf("expected 'a', 'b', 3, 0, got ('%v', '%v', '%v', '%v')", a, b, d, e)
	}
}

func TestParsePasswdFilter(t *testing.T) {
	users, err := user.ParsePasswdFilter(strings.NewReader(`
root:x:0:0:root:/root:/bin/bash
adm:x:3:4:adm:/var/adm:/bin/false
:x:0:0:::
adm:x:3
adm:x::4:
adm:x:abc:4:
adm:x:2147483648:4:
adm:x:-1:4:
adm:x:3:-1:
valid:x:42:43::/home/valid:
valid-plus:x:+44:+45::/home/valid-plus:
+nis:x:46:47::/home/nis:
-nis:x:48:49::/home/nis:
#commented:x:0:0::/root:/bin/sh
  # commented:x:0:0::/root:/bin/sh
this is just some garbage data
`), nil)
	if err != nil {
		t.Fatal(err)
	}

	expected := []user.User{
		{
			Name:  "root",
			Pass:  "x",
			Uid:   0,
			Gid:   0,
			Gecos: "root",
			Home:  "/root",
			Shell: "/bin/bash",
		},
		{
			Name:  "adm",
			Pass:  "x",
			Uid:   3,
			Gid:   4,
			Gecos: "adm",
			Home:  "/var/adm",
			Shell: "/bin/false",
		},
		{
			Pass: "x",
		},
		{
			Name: "valid",
			Pass: "x",
			Uid:  42,
			Gid:  43,
			Home: "/home/valid",
		},
		{
			Name: "valid-plus",
			Pass: "x",
			Uid:  44,
			Gid:  45,
			Home: "/home/valid-plus",
		},
		// NIS compatibility entries are preserved by the parser,
		// even though they are ignored during user lookups.
		{
			Name: "+nis",
			Pass: "x",
			Uid:  46,
			Gid:  47,
			Home: "/home/nis",
		},
		{
			Name: "-nis",
			Pass: "x",
			Uid:  48,
			Gid:  49,
			Home: "/home/nis",
		},
	}

	if !reflect.DeepEqual(users, expected) {
		t.Fatalf("unexpected users:\ngot:  %#v\nwant: %#v", users, expected)
	}
}

// TestParsePasswdFileCapsReads asserts the boundary behavior of the read cap:
// well below, ending exactly at, and past maxUserFileBytes.
func TestParsePasswdFileCapsReads(t *testing.T) {
	beyond := []byte("\nbeyond:x:42:42::/home/beyond:/bin/sh\n")

	for _, tc := range []struct {
		name     string
		padBytes int
		expUIDs  []int
		expErr   string
	}{
		{
			name:     "pad below cap, beyond is parsed",
			padBytes: 100,
			expUIDs:  []int{42},
		},
		{
			name:     "beyond ends exactly at cap, is parsed",
			padBytes: user.MaxUserFileBytes - len(beyond),
			expUIDs:  []int{42},
		},
		{
			name:     "pad past cap, read errors out",
			padBytes: user.MaxUserFileBytes,
			expErr:   "file exceeds",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			fileName := filepath.Join(tmpDir, "etc-passwd")

			pattern := []byte("# padding\n")
			pad := bytes.Repeat(pattern, (tc.padBytes+len(pattern)-1)/len(pattern))[:tc.padBytes]
			if len(pad) > 0 && pad[len(pad)-1] != '\n' {
				pad[len(pad)-1] = '\n'
			}

			data := append(pad, beyond...)
			err := os.WriteFile(fileName, data, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			users, err := user.ParsePasswdFile(fileName)
			if tc.expErr != "" {
				if err == nil {
					t.Fatal("expected error")
				}
				if !strings.Contains(err.Error(), tc.expErr) {
					t.Fatalf("unexpected error: %s", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			haveUIDs := make([]int, 0, len(users))
			for _, u := range users {
				haveUIDs = append(haveUIDs, u.Uid)
			}
			if !reflect.DeepEqual(haveUIDs, tc.expUIDs) {
				t.Fatalf("unexpected uids: got %v, want %v", haveUIDs, tc.expUIDs)
			}
		})
	}
}

// TestParsePasswdFileOpenErrors verifies that non-regular and missing files are rejected.
func TestParsePasswdFileOpenErrors(t *testing.T) {
	tmpDir := t.TempDir()

	tests := []struct {
		doc      string
		fileName string
		expError error
	}{
		{
			doc:      "directory",
			fileName: tmpDir,
			expError: user.ErrNotRegularFile,
		},
		{
			doc:      "device",
			fileName: "/dev/zero",
			expError: user.ErrNotRegularFile,
		},
		{
			doc:      "not found",
			fileName: filepath.Join(tmpDir, "missing"),
			expError: os.ErrNotExist,
		},
	}
	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			if tc.doc == "device" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
				t.Skip("depends on /dev/zero")
			}

			_, err := user.ParsePasswdFile(tc.fileName)
			if !errors.Is(err, tc.expError) {
				t.Fatalf("expected error %v, got %v", tc.expError, err)
			}
		})
	}
}

func TestParsePasswdFilterDevZero(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("depends on /dev/zero")
	}
	dn, err := os.Open("/dev/zero")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dn.Close() }()

	const expErr = "bufio.Scanner: token too long"
	_, err = user.ParsePasswdFilter(dn, nil)
	if err == nil || !strings.Contains(err.Error(), expErr) {
		t.Fatalf("want %q, got %v", expErr, err)
	}
}

func TestParseGroupFilter(t *testing.T) {
	groups, err := user.ParseGroupFilter(strings.NewReader(`
root:x:0:root
adm:x:4:root,adm,daemon
:x:0:
invalid:x:
invalid:x::
invalid:x:abc:
invalid:x:2147483648:
invalid:x:-1:
valid:x:42:user1,user2
valid-plus:x:+44:user1,user2
+nis:x:46:user1,user2
-nis:x:48:user1,user2
spaces:x:43: user1 , user2,, ,	user3,
this is just some garbage data
`+largeGroup()), nil)
	if err != nil {
		t.Fatal(err)
	}

	expected := []user.Group{
		{
			Name: "root",
			Pass: "x",
			Gid:  0,
			List: []string{"root"},
		},
		{
			Name: "adm",
			Pass: "x",
			Gid:  4,
			List: []string{"root", "adm", "daemon"},
		},
		{
			Pass: "x",
			List: []string{},
		},
		{
			Name: "valid",
			Pass: "x",
			Gid:  42,
			List: []string{"user1", "user2"},
		},
		{
			Name: "valid-plus",
			Pass: "x",
			Gid:  44,
			List: []string{"user1", "user2"},
		},
		// NIS compatibility entries are preserved by the parser,
		// even though they are ignored during explicit group lookups.
		{
			Name: "+nis",
			Pass: "x",
			Gid:  46,
			List: []string{"user1", "user2"},
		},
		{
			Name: "-nis",
			Pass: "x",
			Gid:  48,
			List: []string{"user1", "user2"},
		},
		{
			Name: "spaces",
			Pass: "x",
			Gid:  43,
			List: []string{"user1 ", "user2", "user3"},
		},
	}

	if len(groups) != len(expected)+1 {
		t.Fatalf("expected %d groups, got %d", len(expected)+1, len(groups))
	}
	if !reflect.DeepEqual(groups[:len(expected)], expected) {
		t.Fatalf("unexpected groups:\ngot:  %#v\nwant: %#v", groups[:len(expected)], expected)
	}

	// The last entry is generated by largeGroup().
	large := groups[len(expected)]
	if large.Name != "largegroup" || large.Pass != "x" || large.Gid != 1000 || len(large.List) != 7500 {
		t.Fatalf("unexpected large group: name=%q pass=%q gid=%d members=%d", large.Name, large.Pass, large.Gid, len(large.List))
	}
}

// TestParseGroupFileCapsReads asserts the boundary behavior of the read cap:
// well below, ending exactly at, and past maxUserFileBytes.
func TestParseGroupFileCapsReads(t *testing.T) {
	beyond := []byte("\nbeyond:x:42:\n")

	for _, tc := range []struct {
		name     string
		padBytes int
		expGIDs  []int
		expErr   string
	}{
		{
			name:     "pad below cap, beyond is parsed",
			padBytes: 100,
			expGIDs:  []int{42},
		},
		{
			name:     "beyond ends exactly at cap, is parsed",
			padBytes: user.MaxUserFileBytes - len(beyond),
			expGIDs:  []int{42},
		},
		{
			name:     "pad past cap, read errors out",
			padBytes: user.MaxUserFileBytes,
			expErr:   "file exceeds",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			fileName := filepath.Join(tmpDir, "etc-group")

			pattern := []byte("# padding\n")
			pad := bytes.Repeat(pattern, (tc.padBytes+len(pattern)-1)/len(pattern))[:tc.padBytes]
			if len(pad) > 0 && pad[len(pad)-1] != '\n' {
				pad[len(pad)-1] = '\n'
			}

			data := append(pad, beyond...)
			err := os.WriteFile(fileName, data, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			gids, err := user.ParseGroupFile(fileName)
			if tc.expErr != "" {
				if err == nil {
					t.Fatal("expected error")
				}
				if !strings.Contains(err.Error(), tc.expErr) {
					t.Fatalf("unexpected error: %s", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			haveGids := make([]int, 0, len(gids))
			for _, g := range gids {
				haveGids = append(haveGids, g.Gid)
			}
			if !reflect.DeepEqual(haveGids, tc.expGIDs) {
				t.Fatalf("unexpected gids: got %v, want %v", gids, tc.expGIDs)
			}
		})
	}
}

// TestParseGroupFileOpenErrors verifies that non-regular and missing files are rejected.
func TestParseGroupFileOpenErrors(t *testing.T) {
	tests := []struct {
		doc      string
		fileName string
		expError error
	}{
		{
			doc:      "directory",
			fileName: t.TempDir(),
			expError: user.ErrNotRegularFile,
		},
		{
			doc:      "device",
			fileName: "/dev/zero",
			expError: user.ErrNotRegularFile,
		},
		{
			doc:      "not found",
			fileName: filepath.Join(t.TempDir(), "missing"),
			expError: os.ErrNotExist,
		},
	}
	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			if tc.doc == "device" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
				t.Skip("depends on /dev/zero")
			}

			_, err := user.ParseGroupFile(tc.fileName)
			if !errors.Is(err, tc.expError) {
				t.Fatalf("expected error %v, got %v", tc.expError, err)
			}
		})
	}
}

func TestParseGroupFilterDevZero(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("depends on /dev/zero")
	}
	dn, err := os.Open("/dev/zero")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dn.Close() }()

	const expErr = "bufio.Scanner: token too long"
	_, err = user.ParseGroupFilter(dn, nil)
	if err == nil || !strings.Contains(err.Error(), expErr) {
		t.Fatalf("want %q, got %v", expErr, err)
	}
}

func TestParseSubIDFilter(t *testing.T) {
	entries, err := user.ParseSubIDFilter(strings.NewReader(`
	first:100000:65536
	bad:9223372036854775808:65536
	negative:-1:65536
	negative:100000:-1
	toolarge:4294967296:1
	toolarge:4294967295:2
	toolarge:0:4294967296
	:100000:65536
	short:100000
	long:100000:65536:
	empty::65536
	empty:100000:
	zero:300000:0
	maxid:4294967295:1
	full:0:4294967295
	last:200000:65536
	`), nil)
	if err != nil {
		t.Fatal(err)
	}

	expected := []user.SubID{
		{Name: "first", SubID: 100000, Count: 65536},
		{Name: "zero", SubID: 300000, Count: 0},
		{Name: "maxid", SubID: 4294967295, Count: 1},
		{Name: "full", SubID: 0, Count: 4294967295},
		{Name: "last", SubID: 200000, Count: 65536},
	}
	if !reflect.DeepEqual(entries, expected) {
		t.Fatalf("unexpected entries:\ngot:  %#v\nwant: %#v", entries, expected)
	}
}

// TestParseSubIDFileCapsReads asserts the boundary behavior of the read cap:
// well below, ending exactly at, and past maxUserFileBytes.
func TestParseSubIDFileCapsReads(t *testing.T) {
	beyond := []byte("\nbeyond:100000:65536\n")

	for _, tc := range []struct {
		name      string
		padBytes  int
		expSubIDs []user.SubID
		expErr    string
	}{
		{
			name:      "pad below cap, beyond is parsed",
			padBytes:  100,
			expSubIDs: []user.SubID{{Name: "beyond", SubID: 100000, Count: 65536}},
		},
		{
			name:      "beyond ends exactly at cap, is parsed",
			padBytes:  user.MaxUserFileBytes - len(beyond),
			expSubIDs: []user.SubID{{Name: "beyond", SubID: 100000, Count: 65536}},
		},
		{
			name:     "pad past cap, read errors out",
			padBytes: user.MaxUserFileBytes,
			expErr:   "file exceeds",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			fileName := filepath.Join(tmpDir, "etc-subuid")

			pad := bytes.Repeat([]byte("\n"), tc.padBytes)
			data := append(pad, beyond...)

			if err := os.WriteFile(fileName, data, 0o644); err != nil {
				t.Fatal(err)
			}

			subids, err := user.ParseSubIDFile(fileName)
			if tc.expErr != "" {
				if err == nil {
					t.Fatal("expected error")
				}
				if !strings.Contains(err.Error(), tc.expErr) {
					t.Fatalf("unexpected error: %s", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(subids, tc.expSubIDs) {
				t.Fatalf("unexpected subids: got %v, want %v", subids, tc.expSubIDs)
			}
		})
	}
}

// TestParseSubIDFileOpenErrors verifies that non-regular and missing files are rejected.
func TestParseSubIDFileOpenErrors(t *testing.T) {
	tmpDir := t.TempDir()

	tests := []struct {
		doc      string
		fileName string
		expError error
	}{
		{
			doc:      "directory",
			fileName: tmpDir,
			expError: user.ErrNotRegularFile,
		},
		{
			doc:      "device",
			fileName: "/dev/zero",
			expError: user.ErrNotRegularFile,
		},
		{
			doc:      "not found",
			fileName: filepath.Join(tmpDir, "missing"),
			expError: os.ErrNotExist,
		},
	}
	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			if tc.doc == "device" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
				t.Skip("depends on /dev/zero")
			}

			_, err := user.ParseSubIDFile(tc.fileName)
			if !errors.Is(err, tc.expError) {
				t.Fatalf("expected error %v, got %v", tc.expError, err)
			}
		})
	}
}

func TestGetExecUser(t *testing.T) {
	const passwdContent = `
root:x:0:0:root user:/root:/bin/bash
+adm:x:42:0::/root:/bin/bash
adm:x:42:43:adm:/var/adm:/bin/false
111:x:222:333::/var/garbage
-odd:x:111:0::/root:/bin/bash
odd:x:111:112::/home/odd:::::
+default:x:8888:0::/root:/bin/bash
-default:x:8888:0::/root:/bin/bash
2147483647:x:0:0:maxint32:/root:/bin/bash
2147483648:x:0:0:toolarge:/root:/bin/bash
9223372036854775807:x:0:0:maxint64:/root:/bin/bash
user7456:x:7456:100:Vasya:/home/user7456
this is just some garbage data
`
	groupContent := `
root:x:0:root
adm:x:43:
grp:x:1234:root, adm, user7456
+extra:x:1238:adm
-extra:x:1239:adm
444:x:555:111
odd:x:444:
2147483647:x:1235:
2147483648:x:1236:
9223372036854775807:x:1237:
this is just some garbage data
` + largeGroup()

	defaultExecUser := user.ExecUser{
		Uid:   8888,
		Gid:   8888,
		Sgids: []int{8888},
		Home:  "/8888",
	}

	tests := []struct {
		ref      string
		expected user.ExecUser
	}{
		{
			ref: "root",
			expected: user.ExecUser{
				Uid:   0,
				Gid:   0,
				Sgids: []int{0, 1234},
				Home:  "/root",
			},
		},
		{
			ref: "adm",
			expected: user.ExecUser{
				Uid: 42,
				Gid: 43,
				// Like glibc's initgroups, implicit supplementary group
				// resolution includes NIS compatibility entries.
				Sgids: []int{1234, 1238, 1239},
				Home:  "/var/adm",
			},
		},
		{
			ref: "root:adm",
			expected: user.ExecUser{
				Uid:   0,
				Gid:   43,
				Sgids: defaultExecUser.Sgids,
				Home:  "/root",
			},
		},
		{
			ref: "adm:1234",
			expected: user.ExecUser{
				Uid:   42,
				Gid:   1234,
				Sgids: defaultExecUser.Sgids,
				Home:  "/var/adm",
			},
		},
		// NIS compatibility entries must not shadow regular passwd
		// entries when looking up a user by UID.
		{
			ref: "42:1234",
			expected: user.ExecUser{
				Uid:   42,
				Gid:   1234,
				Sgids: defaultExecUser.Sgids,
				Home:  "/var/adm",
			},
		},
		{
			ref: "1337:1234",
			expected: user.ExecUser{
				Uid:   1337,
				Gid:   1234,
				Sgids: defaultExecUser.Sgids,
				Home:  defaultExecUser.Home,
			},
		},
		{
			ref: "1337",
			expected: user.ExecUser{
				Uid:   1337,
				Gid:   defaultExecUser.Gid,
				Sgids: defaultExecUser.Sgids,
				Home:  defaultExecUser.Home,
			},
		},
		// NIS compatibility entries must also be ignored when
		// looking up the default UID.
		{
			ref: "",
			expected: user.ExecUser{
				Uid:   defaultExecUser.Uid,
				Gid:   defaultExecUser.Gid,
				Sgids: defaultExecUser.Sgids,
				Home:  defaultExecUser.Home,
			},
		},

		// Regression tests for #695.
		// Also verify that NIS compatibility entries starting with "-"
		// do not shadow regular passwd entries.
		{
			ref: "111",
			expected: user.ExecUser{
				Uid:   111,
				Gid:   112,
				Sgids: defaultExecUser.Sgids,
				Home:  "/home/odd",
			},
		},
		{
			ref: "111:444",
			expected: user.ExecUser{
				Uid:   111,
				Gid:   444,
				Sgids: defaultExecUser.Sgids,
				Home:  "/home/odd",
			},
		},
		// Test for #3036.
		{
			ref: "7456",
			expected: user.ExecUser{
				Uid:   7456,
				Gid:   100,
				Sgids: []int{1234, 1000}, // 1000 is largegroup GID
				Home:  "/home/user7456",
			},
		},
		{
			ref: "7456:2147483647",
			expected: user.ExecUser{
				Uid:   7456,
				Gid:   2147483647, // maxID
				Sgids: defaultExecUser.Sgids,
				Home:  "/home/user7456",
			},
		},
		{
			ref: "2147483647:43",
			expected: user.ExecUser{
				Uid:   2147483647, // maxID
				Gid:   43,
				Sgids: defaultExecUser.Sgids,
				Home:  defaultExecUser.Home,
			},
		},
		{
			ref: "2147483647",
			expected: user.ExecUser{
				Uid:   2147483647, // maxID
				Gid:   defaultExecUser.Gid,
				Sgids: defaultExecUser.Sgids,
				Home:  defaultExecUser.Home,
			},
		},
	}

	for _, tc := range tests {
		name := tc.ref
		if name == "" {
			name = "<empty>"
		}
		t.Run(name, func(t *testing.T) {
			passwd := strings.NewReader(passwdContent)
			group := strings.NewReader(groupContent)

			execUser, err := user.GetExecUser(tc.ref, &defaultExecUser, passwd, group)
			if err != nil {
				t.Fatalf("got unexpected error when parsing '%s': %s", tc.ref, err.Error())
			}

			if !reflect.DeepEqual(tc.expected, *execUser) {
				t.Logf("ref:      %v", tc.ref)
				t.Logf("got:      %#v", execUser)
				t.Logf("expected: %#v", tc.expected)
				t.Fail()
			}
		})
	}
}

func TestGetExecUserInvalid(t *testing.T) {
	const passwdContent = `
root:x:0:0:root user:/root:/bin/bash
adm:x:42:43:adm:/var/adm:/bin/false
-42:x:12:13:broken:/very/broken
+42:x:0:0::/root:/bin/bash
-root:x:0:0::/root:/bin/bash
+root:x:0:0::/root:/bin/bash
2147483647:x:0:0:maxint32:/root:/bin/bash
2147483648:x:0:0:toolarge:/root:/bin/bash
9223372036854775807:x:0:0:maxint64:/root:/bin/bash
9223372036854775808:x:0:0:maxint64plusone:/root:/bin/bash
this is just some garbage data
`
	const groupContent = `
root:x:0:root
adm:x:43:
grp:x:1234:root,adm
+43:x:0:
-root:x:0:
+root:x:0:
2147483647:x:1235:
2147483648:x:1236:
9223372036854775807:x:1237:
9223372036854775808:x:1238:
this is just some garbage data
`

	tests := []struct {
		ref    string
		expErr error
	}{
		// No such user/group.
		{ref: "notuser", expErr: user.ErrNoPasswdEntries},
		{ref: "notuser:notgroup", expErr: user.ErrNoPasswdEntries},
		{ref: "root:notgroup", expErr: user.ErrNoGroupEntries},
		{ref: "notuser:adm", expErr: user.ErrNoPasswdEntries},
		{ref: "8888:notgroup", expErr: user.ErrNoGroupEntries},
		{ref: "notuser:8888", expErr: user.ErrNoPasswdEntries},

		// Negative numeric IDs must return ErrRange.
		{ref: "-1:0", expErr: user.ErrRange},
		{ref: "0:-3", expErr: user.ErrRange},
		{ref: "-5:-2", expErr: user.ErrRange},
		{ref: "-42", expErr: user.ErrRange},
		{ref: "-43", expErr: user.ErrRange},

		// Leading "+" or "-" must not resolve as an ID or a name.
		{ref: "+0"},
		{ref: "+42"},
		{ref: "+root"},
		{ref: "+42:43"},
		{ref: "42:+43"},
		{ref: "42:+root"},
		{ref: ":+43"},
		{ref: "+42:+43"},
		{ref: "-0"},
		{ref: "-root"},
		{ref: "-0:43"},
		{ref: "42:-0"},
		{ref: "42:-root"},
		{ref: ":-0"},
		{ref: "-0:-0"},

		// Out-of-range numeric IDs must not resolve as names.
		{ref: "42:2147483648", expErr: user.ErrRange},            // maxID + 1
		{ref: "2147483648:43", expErr: user.ErrRange},            // maxID + 1
		{ref: "2147483648", expErr: user.ErrRange},               // maxID + 1
		{ref: "7456:9223372036854775807", expErr: user.ErrRange}, // maxInt64
		{ref: "9223372036854775807:43", expErr: user.ErrRange},   // maxInt64
		{ref: "9223372036854775807", expErr: user.ErrRange},      // maxInt64
		{ref: "9223372036854775808", expErr: user.ErrRange},      // maxInt64 + 1
		{ref: "0:9223372036854775808", expErr: user.ErrRange},    // maxInt64 + 1
	}

	for _, tc := range tests {
		t.Run(tc.ref, func(t *testing.T) {
			passwd := strings.NewReader(passwdContent)
			group := strings.NewReader(groupContent)

			execUser, err := user.GetExecUser(tc.ref, nil, passwd, group)
			if err == nil {
				t.Fatalf("got unexpected success when parsing %q: %#v", tc.ref, execUser)
			}
			if tc.expErr != nil && !errors.Is(err, tc.expErr) {
				t.Fatalf("expected error %v, got %v", tc.expErr, err)
			}
		})
	}
}

// TestGetExecUserInvalidNilSources verifies that invalid user and group
// specifications are rejected even in the absence of passwd and group data.
func TestGetExecUserInvalidNilSources(t *testing.T) {
	for _, ref := range []string{
		"+42", "42:+43", ":+43",
		"-0", "42:-0", ":-0",
	} {
		t.Run(ref, func(t *testing.T) {
			if _, err := user.GetExecUser(ref, nil, nil, nil); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestGetExecUserNilSources(t *testing.T) {
	const passwdContent = `
root:x:0:0:root user:/root:/bin/bash
adm:x:42:43:adm:/var/adm:/bin/false
this is just some garbage data
`
	const groupContent = `
root:x:0:root
adm:x:43:
grp:x:1234:root,adm
this is just some garbage data
`

	defaultExecUser := user.ExecUser{
		Uid:   8888,
		Gid:   8888,
		Sgids: []int{8888},
		Home:  "/8888",
	}

	tests := []struct {
		ref           string
		passwd, group bool
		expected      user.ExecUser
	}{
		{
			ref:    "",
			passwd: false,
			group:  false,
			expected: user.ExecUser{
				Uid:   8888,
				Gid:   8888,
				Sgids: []int{8888},
				Home:  "/8888",
			},
		},
		{
			ref:    "root",
			passwd: true,
			group:  false,
			expected: user.ExecUser{
				Uid:   0,
				Gid:   0,
				Sgids: []int{8888},
				Home:  "/root",
			},
		},
		{
			ref:    "0",
			passwd: false,
			group:  false,
			expected: user.ExecUser{
				Uid:   0,
				Gid:   8888,
				Sgids: []int{8888},
				Home:  "/8888",
			},
		},
		{
			ref:    "0:0",
			passwd: false,
			group:  false,
			expected: user.ExecUser{
				Uid:   0,
				Gid:   0,
				Sgids: []int{8888},
				Home:  "/8888",
			},
		},
	}

	for _, tc := range tests {
		name := tc.ref
		if name == "" {
			name = "<empty>"
		}
		t.Run(name, func(t *testing.T) {
			var passwd, group io.Reader

			if tc.passwd {
				passwd = strings.NewReader(passwdContent)
			}

			if tc.group {
				group = strings.NewReader(groupContent)
			}

			execUser, err := user.GetExecUser(tc.ref, &defaultExecUser, passwd, group)
			if err != nil {
				t.Fatalf("got unexpected error when parsing '%s': %s", tc.ref, err.Error())
			}

			if !reflect.DeepEqual(tc.expected, *execUser) {
				t.Logf("got:      %#v", execUser)
				t.Logf("expected: %#v", tc.expected)
				t.Fail()
			}
		})
	}
}

func TestGetAdditionalGroups(t *testing.T) {
	groupContent := `
root:x:0:root
adm:x:43:
grp:x:1234:root,adm
adm:x:4343:root,adm-duplicate
+43:x:0:
-root:x:0:
+root:x:0:
2147483648:x:0:
9223372036854775808:x:0:
toolarge:x:2147483648:
this is just some garbage data
` + largeGroup()
	tests := []struct {
		doc      string
		groups   []string
		expected []int
		hasError bool
		expErr   error
	}{
		{
			doc:      "empty group",
			groups:   []string{},
			expected: []int{},
		},
		{
			doc:      "single group",
			groups:   []string{"adm"},
			expected: []int{43},
		},
		{
			doc:      "numeric group miss must continue checking remaining groups",
			groups:   []string{"10001", "adm"},
			expected: []int{43, 10001},
		},
		{
			doc:      "multiple groups",
			groups:   []string{"adm", "grp"},
			expected: []int{43, 1234},
		},
		{
			doc:      "invalid group",
			groups:   []string{"adm", "grp", "not-exist"},
			expected: nil,
			hasError: true,
			expErr:   user.ErrNoGroupEntries,
		},
		{
			doc:      "group with numeric id",
			groups:   []string{"43"},
			expected: []int{43},
		},
		{
			doc:      "group with unknown numeric id",
			groups:   []string{"adm", "10001"},
			expected: []int{43, 10001},
		},
		{
			doc:      "groups specified twice with numeric and name",
			groups:   []string{"adm", "43"},
			expected: []int{43},
		},
		{
			doc:      "leading plus in numeric group",
			groups:   []string{"+43"},
			hasError: true,
		},
		{
			doc:      "leading plus in group name",
			groups:   []string{"+root"},
			hasError: true,
		},
		{
			doc:      "leading minus in zero group id",
			groups:   []string{"-0"},
			hasError: true,
		},
		{
			doc:      "leading minus in group name",
			groups:   []string{"-root"},
			hasError: true,
		},
		{
			doc:      "groups with negative id",
			groups:   []string{"-1"},
			expected: nil,
			hasError: true,
			expErr:   user.ErrRange,
		},
		{
			doc:      "groups with too large id",
			groups:   []string{strconv.FormatInt(1<<31, 10)},
			expected: nil,
			hasError: true,
			expErr:   user.ErrRange,
		},
		{
			doc:      "group with very long list of users",
			groups:   []string{"largegroup"},
			expected: []int{1000},
		},
		{
			doc:      "maxID + 1 group must not resolve as group name",
			groups:   []string{"2147483648"},
			expected: nil,
			hasError: true,
			expErr:   user.ErrRange,
		},
		{
			doc:      "maxInt64+1 group must not resolve as group name",
			groups:   []string{"9223372036854775808"},
			expected: nil,
			hasError: true,
			expErr:   user.ErrRange,
		},
		{
			doc:      "empty group name",
			groups:   []string{"adm", ""},
			expected: nil,
			hasError: true,
		},
		{
			doc:      "group entry with out-of-range gid",
			groups:   []string{"toolarge"},
			expected: nil,
			hasError: true,
			expErr:   user.ErrNoGroupEntries,
		},
	}

	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			group := strings.NewReader(groupContent)

			gids, err := user.GetAdditionalGroups(tc.groups, group)
			if tc.hasError && err == nil {
				t.Fatal("expected error")
			}
			if !tc.hasError && err != nil {
				t.Fatal(err)
			}
			if tc.expErr != nil && !errors.Is(err, tc.expErr) {
				t.Fatalf("expected error %v, got %v", tc.expErr, err)
			}
			sort.Ints(gids)
			if !reflect.DeepEqual(gids, tc.expected) {
				t.Errorf("Gids(%v), expect %v from groups %v", gids, tc.expected, tc.groups)
			}
		})
	}
}

func TestGetAdditionalGroupsNumeric(t *testing.T) {
	tests := []struct {
		doc      string
		groups   []string
		expected []int
		hasError bool
		expErr   error
	}{
		{
			doc:      "numeric groups only",
			groups:   []string{"1234", "5678"},
			expected: []int{1234, 5678},
		},
		{
			doc:      "leading plus in numeric group",
			groups:   []string{"+43"},
			hasError: true,
		},
		{
			doc:      "leading minus in zero group id",
			groups:   []string{"-0"},
			hasError: true,
		},
		{
			doc:      "negative group id",
			groups:   []string{"-1"},
			hasError: true,
			expErr:   user.ErrRange,
		},
		{
			doc:      "out-of-range group id",
			groups:   []string{"2147483648"},
			hasError: true,
			expErr:   user.ErrRange,
		},
		{
			doc:      "numeric and alphabetic",
			groups:   []string{"1234", "fake"},
			expected: nil,
			hasError: true,
			expErr:   user.ErrNoGroupEntries,
		},
	}

	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			gids, err := user.GetAdditionalGroups(tc.groups, nil)
			if tc.hasError && err == nil {
				t.Fatal("expected error")
			}
			if !tc.hasError && err != nil {
				t.Fatal(err)
			}
			if tc.expErr != nil && !errors.Is(err, tc.expErr) {
				t.Fatalf("expected error %v, got %v", tc.expErr, err)
			}
			sort.Ints(gids)
			if !reflect.DeepEqual(gids, tc.expected) {
				t.Errorf("Gids(%v), expect %v from groups %v", gids, tc.expected, tc.groups)
			}
		})
	}
}

func TestGetAdditionalGroupsPathCapsReads(t *testing.T) {
	entry := []byte("beyond:x:42:\n")
	for _, tc := range []struct {
		name    string
		size    int
		wantErr bool
	}{
		{name: "below cap", size: 100},
		{name: "exactly at cap", size: user.MaxUserFileBytes},
		{name: "past cap", size: user.MaxUserFileBytes + 1, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fileName := filepath.Join(t.TempDir(), "etc-group")
			data := append([]byte(nil), entry...)
			data = append(data, bytes.Repeat([]byte("\n"), tc.size-len(entry))...)
			if err := os.WriteFile(fileName, data, 0o644); err != nil {
				t.Fatal(err)
			}
			gids, err := user.GetAdditionalGroupsPath([]string{"beyond"}, fileName)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "file exceeds") {
					t.Fatalf("expected file size error, got %v", err)
				}
				if len(gids) != 0 {
					t.Fatalf("unexpected partial results: %v", gids)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gids, []int{42}) {
				t.Fatalf("unexpected gids: got %v, want [42]", gids)
			}
		})
	}
}

// TestGetAdditionalGroupsPathOpenErrors verifies that non-regular and missing
// files are handled correctly.
func TestGetAdditionalGroupsPathOpenErrors(t *testing.T) {
	tempDir := t.TempDir()

	tests := []struct {
		doc      string
		fileName string
		expError error
	}{
		{
			doc:      "directory",
			fileName: tempDir,
			expError: user.ErrNotRegularFile,
		},
		{
			doc:      "device",
			fileName: "/dev/zero",
			expError: user.ErrNotRegularFile,
		},
		{
			doc:      "not found",
			fileName: filepath.Join(tempDir, "missing"),
			expError: user.ErrNoGroupEntries,
		},
	}
	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			if tc.doc == "device" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
				t.Skip("depends on /dev/zero")
			}

			_, err := user.GetAdditionalGroupsPath([]string{"beyond"}, tc.fileName)
			if !errors.Is(err, tc.expError) {
				t.Fatalf("expected error %v, got %v", tc.expError, err)
			}
		})
	}
}

// Generate a proper "largegroup" entry for group tests.
func largeGroup() (res string) {
	var b strings.Builder
	b.WriteString("largegroup:x:1000:user1")
	for i := 2; i <= 7500; i++ {
		_, _ = fmt.Fprintf(&b, ",user%d", i)
	}
	return b.String()
}

// TestParseIDMapFileCapsReads asserts the boundary behavior of the read cap:
// well below, ending exactly at, and past maxUserFileBytes.
func TestParseIDMapFileCapsReads(t *testing.T) {
	beyond := []byte("\n0 100000 65536\n")

	for _, tc := range []struct {
		name      string
		padBytes  int
		expIDMaps []user.IDMap
		expErr    string
	}{
		{
			name:      "pad below cap, beyond is parsed",
			padBytes:  100,
			expIDMaps: []user.IDMap{{ID: 0, ParentID: 100000, Count: 65536}},
		},
		{
			name:      "beyond ends exactly at cap, is parsed",
			padBytes:  user.MaxUserFileBytes - len(beyond),
			expIDMaps: []user.IDMap{{ID: 0, ParentID: 100000, Count: 65536}},
		},
		{
			name:     "pad past cap, read errors out",
			padBytes: user.MaxUserFileBytes,
			expErr:   "file exceeds",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fileName := filepath.Join(t.TempDir(), "uid_map")

			pad := bytes.Repeat([]byte("\n"), tc.padBytes)
			data := append(pad, beyond...)

			if err := os.WriteFile(fileName, data, 0o644); err != nil {
				t.Fatal(err)
			}

			idmaps, err := user.ParseIDMapFile(fileName)
			if tc.expErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.expErr) {
					t.Fatalf("expected %q error, got %v", tc.expErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(idmaps, tc.expIDMaps) {
				t.Fatalf("unexpected idmaps: got %v, want %v", idmaps, tc.expIDMaps)
			}
		})
	}
}

// TestParseIDMapFileProcfs verifies that procfs-backed ID mapping files
// remain supported.
func TestParseIDMapFileProcfs(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux procfs")
	}

	for _, path := range []string{
		"/proc/self/uid_map",
		"/proc/self/gid_map",
	} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			idmaps, err := user.ParseIDMapFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(idmaps) == 0 {
				t.Fatal("expected at least one ID mapping")
			}
		})
	}
}
