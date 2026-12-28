package atomicwriter_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/moby/sys/atomicwriter"
)

// testMode returns the file-mode to use in tests, accounting for Windows
// not supporting full Linux file mode.
func testMode() os.FileMode {
	if runtime.GOOS == "windows" {
		return 0o666
	}
	return 0o640
}

// assertFile asserts the given fileName to exist, and to have the expected
// content and mode.
func assertFile(t *testing.T, fileName string, fileContent []byte, expectedMode os.FileMode) {
	t.Helper()
	actual, err := os.ReadFile(fileName)
	if err != nil {
		t.Fatalf("Error reading from file: %v", err)
	}

	if !bytes.Equal(actual, fileContent) {
		t.Errorf("Data mismatch, expected %q, got %q", fileContent, actual)
	}

	st, err := os.Stat(fileName)
	if err != nil {
		t.Fatalf("Error statting file: %v", err)
	}
	if st.Mode() != expectedMode {
		t.Errorf("Mode mismatched, expected %o, got %o", expectedMode, st.Mode())
	}
}

// assertFileCount asserts the given directory has the expected number
// of files, and returns the list of files found.
func assertFileCount(t *testing.T, directory string, expected int) []os.DirEntry {
	t.Helper()
	files, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("Error reading dir: %v", err)
	}
	if len(files) != expected {
		t.Errorf("Expected %d files, got %d: %v", expected, len(files), files)
	}
	return files
}

func TestNewWithContext(t *testing.T) {
	for _, tc := range []struct {
		name         string
		cancelBefore string
	}{
		{name: "success"},
		{name: "cancel before new", cancelBefore: "new"},
		{name: "cancel before write", cancelBefore: "write"},
		{name: "cancel before close", cancelBefore: "close"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			tmpDir := t.TempDir()
			fileName := filepath.Join(tmpDir, "test.txt")
			originalContent := []byte("original content")
			newContent := []byte("new content")
			if err := os.WriteFile(fileName, originalContent, testMode()); err != nil {
				t.Fatal(err)
			}

			if tc.cancelBefore == "new" {
				cancel()
			}
			writer, err := atomicwriter.NewWithContext(ctx, fileName, testMode())
			if tc.cancelBefore == "new" {
				if writer != nil {
					t.Error("Should not have created writer")
					_ = writer.Close()
				}
				if !errors.Is(err, context.Canceled) {
					t.Errorf("Expected context.Canceled, got %v", err)
				}
				assertFile(t, fileName, originalContent, testMode())
				assertFileCount(t, tmpDir, 1)
				return
			}
			if err != nil {
				t.Fatal(err)
			}

			if tc.cancelBefore == "write" {
				cancel()
			}
			n, err := writer.Write(newContent)
			if tc.cancelBefore == "write" {
				if n != 0 || !errors.Is(err, context.Canceled) {
					t.Errorf("Write() = (%d, %v), want (0, context.Canceled)", n, err)
				}
			} else if err != nil || n != len(newContent) {
				t.Errorf("Write() = (%d, %v), want (%d, nil)", n, err, len(newContent))
			}

			if tc.cancelBefore == "close" {
				cancel()
			}
			err = writer.Close()
			if tc.cancelBefore != "" {
				if !errors.Is(err, context.Canceled) {
					t.Errorf("Expected context.Canceled, got %v", err)
				}
				assertFile(t, fileName, originalContent, testMode())
			} else {
				if err != nil {
					t.Fatal(err)
				}
				assertFile(t, fileName, newContent, testMode())
			}
			assertFileCount(t, tmpDir, 1)
		})
	}
}

func TestNew(t *testing.T) {
	for _, tc := range []string{"normal", "symlinked"} {
		tmpDir := t.TempDir()
		parentDir := tmpDir
		actualParentDir := parentDir
		if tc == "symlinked" {
			actualParentDir = filepath.Join(tmpDir, "parent-dir")
			if err := os.Mkdir(actualParentDir, 0o700); err != nil {
				t.Fatal(err)
			}
			parentDir = filepath.Join(tmpDir, "parent-dir-symlink")
			if err := os.Symlink(actualParentDir, parentDir); err != nil {
				t.Fatal(err)
			}
		}
		t.Run(tc, func(t *testing.T) {
			for _, tc := range []string{"new-file", "existing-file"} {
				t.Run(tc, func(t *testing.T) {
					fileName := filepath.Join(parentDir, "test.txt")
					var origFileCount int
					if tc == "existing-file" {
						if err := os.WriteFile(fileName, []byte("original content"), testMode()); err != nil {
							t.Fatalf("Error writing file: %v", err)
						}
						origFileCount = 1
					}

					for _, tc := range []struct {
						name string
						perm os.FileMode
					}{
						{name: "writable", perm: testMode()},
						{name: "read-only", perm: 0o444},
					} {
						t.Run(tc.name, func(t *testing.T) {
							writer, err := atomicwriter.New(fileName, tc.perm)
							if err != nil {
								t.Fatalf("Error creating new writer: %v", err)
							}
							if writer == nil {
								t.Fatal("Writer is nil")
							}
							files := assertFileCount(t, actualParentDir, origFileCount+1)
							if tmpFileName := files[0].Name(); !strings.HasPrefix(tmpFileName, ".tmp-test.txt") {
								t.Errorf("Unexpected file name for temp-file: %s", tmpFileName)
							}

							// Closing the writer without writing should clean up the temp-file,
							// and should not replace the destination file.
							if err := writer.Close(); err != nil {
								t.Errorf("Error closing writer: %v", err)
							}
							assertFileCount(t, actualParentDir, origFileCount)
							if origFileCount != 0 {
								assertFile(t, fileName, []byte("original content"), testMode())
							}
						})
					}
				})
			}
		})
	}
}

func TestNewInvalid(t *testing.T) {
	t.Run("missing target dir", func(t *testing.T) {
		tmpDir := t.TempDir()
		fileName := filepath.Join(tmpDir, "missing-dir", "test.txt")
		writer, err := atomicwriter.New(fileName, testMode())
		if writer != nil {
			t.Errorf("Should not have created writer")
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Should produce a 'not found' error, but got %[1]T (%[1]v)", err)
		}
	})
	t.Run("target dir is not a directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		parentPath := filepath.Join(tmpDir, "not-a-dir")
		err := os.WriteFile(parentPath, nil, testMode())
		if err != nil {
			t.Fatalf("Error writing file: %v", err)
		}
		fileName := filepath.Join(parentPath, "new-file.txt")
		writer, err := atomicwriter.New(fileName, testMode())
		if writer != nil {
			t.Errorf("Should not have created writer")
		}
		// This should match the behavior of os.WriteFile, which returns a [os.PathError] with [syscall.ENOTDIR].
		if !errors.Is(err, syscall.ENOTDIR) {
			t.Errorf("Should produce a 'not a directory' error, but got %[1]T (%[1]v)", err)
		}
	})
	t.Run("empty filename", func(t *testing.T) {
		writer, err := atomicwriter.New("", testMode())
		if writer != nil {
			t.Errorf("Should not have created writer")
		}
		if err == nil || err.Error() != "file name is empty" {
			t.Errorf("Should produce a 'file name is empty' error, but got %[1]T (%[1]v)", err)
		}
	})
	t.Run("directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		writer, err := atomicwriter.New(tmpDir, testMode())
		if writer != nil {
			t.Errorf("Should not have created writer")
		}
		if err == nil || err.Error() != "cannot write to a directory" {
			t.Errorf("Should produce a 'cannot write to a directory' error, but got %[1]T (%[1]v)", err)
		}
	})
	t.Run("invalid destination path", func(t *testing.T) {
		tmpDir := t.TempDir()
		fileName := filepath.Join(tmpDir, "test.txt")
		originalContent := []byte("original content")
		if err := os.WriteFile(fileName, originalContent, testMode()); err != nil {
			t.Fatal(err)
		}

		for _, tc := range []struct {
			name   string
			suffix string
			skip   bool
		}{
			{
				name:   "trailing slash",
				suffix: "/",
			},
			{
				name:   "current directory",
				suffix: "/.",
			},
			{
				name:   "parent directory",
				suffix: "/..",
			},
			{
				name:   "non-directory intermediate component",
				suffix: "/../target",
				skip:   runtime.GOOS == "windows",
			},
			{
				name:   "non-directory before multiple parent components",
				suffix: "/.././../target",
				skip:   runtime.GOOS == "windows",
			},
			{
				name:   "trailing backslash",
				suffix: `\`,
				skip:   runtime.GOOS != "windows",
			},
			{
				name:   "current directory backslash",
				suffix: `\.`,
				skip:   runtime.GOOS != "windows",
			},
			{
				name:   "parent directory backslash",
				suffix: `\..`,
				skip:   runtime.GOOS != "windows",
			},
			{
				name:   "trailing dots",
				suffix: `\...`,
				skip:   runtime.GOOS != "windows",
			},
			{
				name:   "trailing space",
				suffix: `\ `,
				skip:   runtime.GOOS != "windows",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if tc.skip {
					t.Skip("requires platform-specific path resolution semantics")
				}
				writer, err := atomicwriter.New(fileName+tc.suffix, testMode())
				if writer != nil {
					t.Error("Should not have created writer")
					_ = writer.Close()
				}
				if !errors.Is(err, syscall.ENOTDIR) {
					t.Errorf("Should produce a 'not a directory' error, but got %[1]T (%[1]v)", err)
				}
				assertFile(t, fileName, originalContent, testMode())
				assertFileCount(t, tmpDir, 1)
			})
		}
	})
	t.Run("missing parent directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		parent := filepath.Join(tmpDir, "missing")

		for _, tc := range []struct {
			name     string
			suffix   string
			wantPath string
			unixOnly bool
		}{
			{
				name:     "single separator",
				suffix:   "/",
				wantPath: parent,
			},
			{
				name:     "double separator",
				suffix:   "//",
				wantPath: parent,
			},
			{
				name:     "triple separator",
				suffix:   "///",
				wantPath: parent,
			},
			{
				name:     "current directory component",
				suffix:   "/./",
				wantPath: parent + "/.",
				unixOnly: true,
			},
			{
				name:     "parent directory component",
				suffix:   "/../",
				wantPath: parent + "/..",
				unixOnly: true,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if tc.unixOnly && runtime.GOOS == "windows" {
					t.Skip("requires Unix path resolution semantics")
				}

				writer, err := atomicwriter.New(parent+tc.suffix+"target", testMode())
				if writer != nil {
					t.Error("Should not have created writer")
					_ = writer.Close()
				}
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("Should produce a 'not found' error, but got %[1]T (%[1]v)", err)
				}

				var pathErr *os.PathError
				if !errors.As(err, &pathErr) {
					t.Fatalf("Expected a PathError, got %[1]T (%[1]v)", err)
				}
				wantPath := tc.wantPath
				if runtime.GOOS == "darwin" && tc.suffix == "/../" {
					// Darwin validates the component preceding ".." separately.
					//
					// TODO(thaJeztah): Remove this special case when the Darwin validateParentComponents workaround is removed.
					wantPath = parent
				}
				if pathErr.Path != wantPath {
					t.Errorf("Unexpected error path: got %q, want %q", pathErr.Path, wantPath)
				}
				assertFileCount(t, tmpDir, 0)
			})
		}
	})
	t.Run("missing intermediate directory", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("requires Unix path resolution semantics")
		}

		tmpDir := t.TempDir()
		target := filepath.Join(tmpDir, "target")
		originalContent := []byte("original content")
		if err := os.WriteFile(target, originalContent, testMode()); err != nil {
			t.Fatal(err)
		}

		// Do not use filepath.Join for the full path, as it would
		// remove the missing directory component.
		fileName := filepath.Join(tmpDir, "missing") + "/../target"

		writer, err := atomicwriter.New(fileName, testMode())
		if writer != nil {
			t.Error("Should not have created writer")
			_ = writer.Close()
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Should produce a 'not found' error, but got %[1]T (%[1]v)", err)
		}

		assertFile(t, target, originalContent, testMode())
		assertFileCount(t, tmpDir, 1)
	})
	t.Run("symlinked file", func(t *testing.T) {
		tmpDir := t.TempDir()
		linkTarget := filepath.Join(tmpDir, "symlink-target")
		if err := os.WriteFile(linkTarget, []byte("orig content"), testMode()); err != nil {
			t.Fatal(err)
		}
		fileName := filepath.Join(tmpDir, "symlinked-file")
		if err := os.Symlink(linkTarget, fileName); err != nil {
			t.Fatal(err)
		}
		writer, err := atomicwriter.New(fileName, testMode())
		if writer != nil {
			t.Errorf("Should not have created writer")
		}
		if err == nil || err.Error() != "cannot write to a symbolic link directly" {
			t.Errorf("Should produce a 'cannot write to a symbolic link directly' error, but got %[1]T (%[1]v)", err)
		}
	})
	t.Run("symlinked file after path normalization", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("requires Unix symlink resolution semantics")
		}

		tmpDir := t.TempDir()
		parentDir := filepath.Join(tmpDir, "parent-dir")
		subDir := filepath.Join(parentDir, "subdir")
		if err := os.MkdirAll(subDir, 0o700); err != nil {
			t.Fatal(err)
		}

		original := filepath.Join(parentDir, "test.txt")
		if err := os.WriteFile(original, []byte("original"), testMode()); err != nil {
			t.Fatal(err)
		}

		linkTarget := filepath.Join(tmpDir, "symlink-target")
		if err := os.WriteFile(linkTarget, []byte("target"), testMode()); err != nil {
			t.Fatal(err)
		}

		destination := filepath.Join(tmpDir, "test.txt")
		if err := os.Symlink(linkTarget, destination); err != nil {
			t.Fatal(err)
		}

		parentLink := filepath.Join(tmpDir, "parent-link")
		if err := os.Symlink(subDir, parentLink); err != nil {
			t.Fatal(err)
		}

		// The original path refers to a regular file, but the cleaned
		// path refers to a symlink. Do not use filepath.Join, as it
		// would clean the path before passing it to New.
		fileName := parentLink + "/../test.txt"
		writer, err := atomicwriter.New(fileName, testMode())
		if writer != nil {
			t.Error("Should not have created writer")
			t.Cleanup(func() { _ = writer.Close() })
		}
		if err == nil || err.Error() != "cannot write to a symbolic link directly" {
			t.Errorf("Should produce a 'cannot write to a symbolic link directly' error, but got %[1]T (%[1]v)", err)
		}

		got, err := os.Readlink(destination)
		if err != nil {
			t.Fatal(err)
		}
		if got != linkTarget {
			t.Errorf("Unexpected symlink target: got %q, want %q", got, linkTarget)
		}

		assertFile(t, original, []byte("original"), testMode())
		assertFile(t, linkTarget, []byte("target"), testMode())
		assertFileCount(t, tmpDir, 4)
		assertFileCount(t, parentDir, 2)
		assertFileCount(t, subDir, 0)
	})
}

func TestWriteFile(t *testing.T) {
	t.Run("empty filename", func(t *testing.T) {
		err := atomicwriter.WriteFile("", nil, testMode())
		if err == nil || err.Error() != "file name is empty" {
			t.Errorf("Should produce a 'file name is empty' error, but got %[1]T (%[1]v)", err)
		}
	})
	t.Run("write to directory", func(t *testing.T) {
		err := atomicwriter.WriteFile(t.TempDir(), nil, testMode())
		if err == nil || err.Error() != "cannot write to a directory" {
			t.Errorf("Should produce a 'cannot write to a directory' error, but got %[1]T (%[1]v)", err)
		}
	})
	t.Run("write to file", func(t *testing.T) {
		tmpDir := t.TempDir()
		fileName := filepath.Join(tmpDir, "test.txt")
		fileContent := []byte("file content")
		fileMode := testMode()
		if err := atomicwriter.WriteFile(fileName, fileContent, fileMode); err != nil {
			t.Fatalf("Error writing to file: %v", err)
		}
		assertFile(t, fileName, fileContent, fileMode)
		assertFileCount(t, tmpDir, 1)
	})
	t.Run("missing parent directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		fileName := filepath.Join(tmpDir, "missing-dir", "test.txt")
		fileContent := []byte("file content")
		fileMode := testMode()
		if err := atomicwriter.WriteFile(fileName, fileContent, fileMode); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Should produce a 'not found' error, but got %[1]T (%[1]v)", err)
		}
		assertFileCount(t, tmpDir, 0)
	})
	t.Run("parent directory component", func(t *testing.T) {
		for _, tc := range []string{"normal", "symlinked"} {
			t.Run(tc, func(t *testing.T) {
				tmpDir := t.TempDir()
				parentDir := filepath.Join(tmpDir, "parent")
				if err := os.Mkdir(parentDir, 0o700); err != nil {
					t.Fatal(err)
				}

				dir := parentDir
				if tc == "symlinked" {
					dir = filepath.Join(tmpDir, "parent-link")
					if err := os.Symlink(parentDir, dir); err != nil {
						t.Fatal(err)
					}
				}

				// Do not use filepath.Join, as it would remove the
				// parent directory component before calling WriteFile.
				fileName := dir + "/../target"
				fileContent := []byte("file content")
				fileMode := testMode()

				if err := atomicwriter.WriteFile(fileName, fileContent, fileMode); err != nil {
					t.Fatalf("Error writing to file: %v", err)
				}

				assertFile(t, filepath.Join(tmpDir, "target"), fileContent, fileMode)
				assertFileCount(t, parentDir, 0)
			})
		}
	})
	t.Run("symlinked file", func(t *testing.T) {
		tmpDir := t.TempDir()
		linkTarget := filepath.Join(tmpDir, "symlink-target")
		originalContent := []byte("original content")
		fileMode := testMode()
		if err := os.WriteFile(linkTarget, originalContent, fileMode); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(linkTarget, filepath.Join(tmpDir, "symlinked-file")); err != nil {
			t.Fatal(err)
		}
		origFileCount := 2
		assertFileCount(t, tmpDir, origFileCount)

		fileName := filepath.Join(tmpDir, "symlinked-file")
		err := atomicwriter.WriteFile(fileName, []byte("new content"), testMode())
		if err == nil || err.Error() != "cannot write to a symbolic link directly" {
			t.Errorf("Should produce a 'cannot write to a symbolic link directly' error, but got %[1]T (%[1]v)", err)
		}
		assertFile(t, linkTarget, originalContent, fileMode)
		assertFileCount(t, tmpDir, origFileCount)
	})
	t.Run("symlinked directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		actualParentDir := filepath.Join(tmpDir, "parent-dir")
		if err := os.Mkdir(actualParentDir, 0o700); err != nil {
			t.Fatal(err)
		}
		actualTargetFile := filepath.Join(actualParentDir, "target-file")
		if err := os.WriteFile(actualTargetFile, []byte("orig content"), testMode()); err != nil {
			t.Fatal(err)
		}
		parentDir := filepath.Join(tmpDir, "parent-dir-symlink")
		if err := os.Symlink(actualParentDir, parentDir); err != nil {
			t.Fatal(err)
		}
		origFileCount := 1
		assertFileCount(t, actualParentDir, origFileCount)

		fileName := filepath.Join(parentDir, "target-file")
		fileContent := []byte("new content")
		fileMode := testMode()
		if err := atomicwriter.WriteFile(fileName, fileContent, fileMode); err != nil {
			t.Fatalf("Error writing to file: %v", err)
		}
		assertFile(t, fileName, fileContent, fileMode)
		assertFile(t, actualTargetFile, fileContent, fileMode)
		assertFileCount(t, actualParentDir, origFileCount)
	})
}

func TestAtomicWriterRename(t *testing.T) {
	t.Run("rename to new path", func(t *testing.T) {
		tmpDir := t.TempDir()
		srcPath := filepath.Join(tmpDir, "src.txt")
		dstPath := filepath.Join(tmpDir, "dst.txt")
		srcContent := []byte("source content")
		fileMode := testMode()
		if err := os.WriteFile(srcPath, srcContent, fileMode); err != nil {
			t.Fatalf("Error writing source file: %v", err)
		}

		if err := atomicwriter.AtomicWriterRename(t.Context(), srcPath, dstPath); err != nil {
			t.Fatalf("Error renaming file: %v", err)
		}

		if _, err := os.Stat(srcPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Source file should no longer exist, got err: %v", err)
		}
		assertFile(t, dstPath, srcContent, fileMode)
	})
	t.Run("replace existing destination", func(t *testing.T) {
		tmpDir := t.TempDir()
		srcPath := filepath.Join(tmpDir, "src.txt")
		dstPath := filepath.Join(tmpDir, "dst.txt")
		srcContent := []byte("new content")
		fileMode := testMode()
		if err := os.WriteFile(srcPath, srcContent, fileMode); err != nil {
			t.Fatalf("Error writing source file: %v", err)
		}
		if err := os.WriteFile(dstPath, []byte("original content"), fileMode); err != nil {
			t.Fatalf("Error writing destination file: %v", err)
		}

		if err := atomicwriter.AtomicWriterRename(t.Context(), srcPath, dstPath); err != nil {
			t.Fatalf("Error renaming file: %v", err)
		}

		if _, err := os.Stat(srcPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Source file should no longer exist, got err: %v", err)
		}
		assertFile(t, dstPath, srcContent, fileMode)
	})
	t.Run("missing source", func(t *testing.T) {
		tmpDir := t.TempDir()
		srcPath := filepath.Join(tmpDir, "missing.txt")
		dstPath := filepath.Join(tmpDir, "dst.txt")

		err := atomicwriter.AtomicWriterRename(t.Context(), srcPath, dstPath)
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Should produce a 'not found' error, but got %[1]T (%[1]v)", err)
		}
		if _, err := os.Stat(dstPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Destination should not exist, got err: %v", err)
		}
	})
	t.Run("canceled context", func(t *testing.T) {
		tmpDir := t.TempDir()
		srcPath := filepath.Join(tmpDir, "src.txt")
		dstPath := filepath.Join(tmpDir, "dst.txt")
		srcContent := []byte("source content")
		dstContent := []byte("original content")
		fileMode := testMode()

		if err := os.WriteFile(srcPath, srcContent, fileMode); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dstPath, dstContent, fileMode); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		if err := atomicwriter.AtomicWriterRename(ctx, srcPath, dstPath); !errors.Is(err, context.Canceled) {
			t.Errorf("Expected context.Canceled, got %v", err)
		}

		assertFile(t, srcPath, srcContent, fileMode)
		assertFile(t, dstPath, dstContent, fileMode)
		assertFileCount(t, tmpDir, 2)
	})
}

func TestWriteSetCommit(t *testing.T) {
	tmpDir := t.TempDir()

	if err := os.Mkdir(filepath.Join(tmpDir, "tmp"), 0o700); err != nil {
		t.Fatalf("Error creating tmp directory: %s", err)
	}

	targetDir := filepath.Join(tmpDir, "target")
	ws, err := atomicwriter.NewWriteSet(filepath.Join(tmpDir, "tmp"))
	if err != nil {
		t.Fatalf("Error creating atomic write set: %s", err)
	}

	fileContent := []byte("file content")
	fileMode := testMode()

	if err := ws.WriteFile("foo", fileContent, fileMode); err != nil {
		t.Fatalf("Error writing to file: %v", err)
	}

	if _, err := os.ReadFile(filepath.Join(targetDir, "foo")); err == nil {
		t.Fatalf("Expected error reading file where should not exist")
	}

	if err := ws.Commit(targetDir); err != nil {
		t.Fatalf("Error committing file: %s", err)
	}

	assertFile(t, filepath.Join(targetDir, "foo"), fileContent, fileMode)
	assertFileCount(t, targetDir, 1)
}

func TestWriteSetCancel(t *testing.T) {
	tmpDir := t.TempDir()

	if err := os.Mkdir(filepath.Join(tmpDir, "tmp"), 0o700); err != nil {
		t.Fatalf("Error creating tmp directory: %s", err)
	}

	ws, err := atomicwriter.NewWriteSet(filepath.Join(tmpDir, "tmp"))
	if err != nil {
		t.Fatalf("Error creating atomic write set: %s", err)
	}

	fileContent := []byte("file content")
	fileMode := testMode()
	if err := ws.WriteFile("foo", fileContent, fileMode); err != nil {
		t.Fatalf("Error writing to file: %v", err)
	}

	if err := ws.Cancel(); err != nil {
		t.Fatalf("Error committing file: %s", err)
	}

	if _, err := os.ReadFile(filepath.Join(tmpDir, "target", "foo")); err == nil {
		t.Fatalf("Expected error reading file where should not exist")
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Unexpected error reading file: %s", err)
	}
	assertFileCount(t, filepath.Join(tmpDir, "tmp"), 0)
}
