package atomicwriter_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moby/sys/atomicwriter"
	"golang.org/x/sys/windows"
)

// TestAtomicWriterRenameCanceled verifies that cancellation stops rename
// retries without modifying the source or destination.
func TestAtomicWriterRenameCanceled(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src.txt")
	dstPath := filepath.Join(dir, "dst.txt")
	srcContent := []byte("new")
	dstContent := []byte("old")

	if err := os.WriteFile(srcPath, srcContent, testMode()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dstPath, dstContent, testMode()); err != nil {
		t.Fatal(err)
	}

	path, err := windows.UTF16PtrFromString(atomicwriter.ExtendedPath(dstPath))
	if err != nil {
		t.Fatal(err)
	}

	h, err := windows.CreateFile(path, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := windows.CloseHandle(h); err != nil {
			t.Error(err)
		}
	})

	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()

	if err := atomicwriter.AtomicWriterRename(ctx, srcPath, dstPath); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Expected context.DeadlineExceeded, got %v", err)
	}

	assertFile(t, srcPath, srcContent, testMode())
	assertFile(t, dstPath, dstContent, testMode())
	assertFileCount(t, dir, 2)
}

func TestWriteFileRetriesRename(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "test.json")
	if err := os.WriteFile(name, []byte("old"), testMode()); err != nil {
		t.Fatal(err)
	}
	path, err := windows.UTF16PtrFromString(atomicwriter.ExtendedPath(name))
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(path, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}

	closed := make(chan error, 1)
	time.AfterFunc(250*time.Millisecond, func() {
		closed <- windows.CloseHandle(h)
	})
	writeErr := atomicwriter.WriteFile(name, []byte("new"), testMode())
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	if writeErr != nil {
		t.Fatal(writeErr)
	}
	assertFile(t, name, []byte("new"), testMode())
	assertFileCount(t, dir, 1)
}

func TestWriteFileWithOpenDestination(t *testing.T) {
	for _, tc := range []struct {
		name        string
		suffix      string
		longPath    bool
		share       uint32
		wantErr     bool
		wantContent string
	}{
		{
			name:        "delete shared",
			share:       windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE,
			wantContent: "new",
		},
		{
			name:        "long path",
			longPath:    true,
			share:       windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE,
			wantContent: "new",
		},
		{
			name:        "trailing dot",
			suffix:      ".",
			share:       windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE,
			wantContent: "new",
		},
		{
			name:        "trailing space",
			suffix:      " ",
			share:       windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE,
			wantContent: "new",
		},
		{
			name:        "delete denied",
			share:       windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE,
			wantErr:     true,
			wantContent: "old",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.longPath {
				for len(dir) <= windows.MAX_PATH {
					dir = filepath.Join(dir, strings.Repeat("d", 64))
				}
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			name := filepath.Join(dir, "test.json")
			if err := os.WriteFile(name, []byte("old"), testMode()); err != nil {
				t.Fatal(err)
			}
			path, err := windows.UTF16PtrFromString(atomicwriter.ExtendedPath(name))
			if err != nil {
				t.Fatal(err)
			}
			h, err := windows.CreateFile(path, windows.GENERIC_READ, tc.share, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
			if err != nil {
				t.Fatal(err)
			}
			reader := os.NewFile(uintptr(h), name)
			defer reader.Close()

			err = atomicwriter.WriteFile(name+tc.suffix, []byte("new"), testMode())
			var pathErr *os.PathError
			if tc.longPath && errors.As(err, &pathErr) && pathErr.Op == "open" && errors.Is(pathErr, windows.ERROR_FILENAME_EXCED_RANGE) {
				t.Skipf("cannot create a temporary file beyond MAX_PATH: %v", err)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("WriteFile() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr && (!errors.Is(err, os.ErrPermission) || !os.IsPermission(err)) {
				t.Errorf("expected a permission error, got %v", err)
			}
			if tc.wantErr {
				var linkErr *os.LinkError
				if !errors.As(err, &linkErr) || linkErr.Op != "rename" || linkErr.New != name || filepath.Dir(linkErr.Old) != dir {
					t.Errorf("expected a rename error from the temp file to %q, got %#v", name, err)
				}
			}
			original, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			if string(original) != "old" {
				t.Errorf("existing reader got %q, want old", original)
			}
			assertFile(t, name, []byte(tc.wantContent), testMode())
			assertFileCount(t, dir, 1)
		})
	}
}

func TestNTPath(t *testing.T) {
	for path, want := range map[string]string{
		`C:\dir\file`:             `\??\C:\dir\file`,
		`\\host\share\file`:       `\??\UNC\host\share\file`,
		`\\?\C:\dir\file`:         `\??\C:\dir\file`,
		`\\?\UNC\host\share\file`: `\??\UNC\host\share\file`,
		`\\.\C:\dir\file`:         `\??\C:\dir\file`,
	} {
		if got := atomicwriter.NTPath(path); got != want {
			t.Errorf("ntPath(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestExtendedPath(t *testing.T) {
	for path, want := range map[string]string{
		`C:\dir\file`:             `\\?\C:\dir\file`,
		`\\host\share\file`:       `\\?\UNC\host\share\file`,
		`\\?\C:\dir\file`:         `\\?\C:\dir\file`,
		`\\?\UNC\host\share\file`: `\\?\UNC\host\share\file`,
		`\\.\C:\dir\file`:         `\\.\C:\dir\file`,
	} {
		if got := atomicwriter.ExtendedPath(path); got != want {
			t.Errorf("extendedPath(%q) = %q, want %q", path, got, want)
		}
	}
}
