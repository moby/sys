package sequential_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/moby/sys/sequential"
)

func TestCreate(t *testing.T) {
	name := filepath.Join(t.TempDir(), "file")

	// Create a new file.
	f, err := sequential.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("hello"); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	// Creating an existing file must truncate it.
	f, err = sequential.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if fi.Size() != 0 {
		t.Errorf("expected empty file, got %d bytes", fi.Size())
	}
}

func TestOpen(t *testing.T) {
	name := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(name, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	f, err := sequential.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Errorf("unexpected contents: %q", data)
	}
}

func TestOpenFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(name, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	f, err := sequential.OpenFile(name, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(" world"); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello world" {
		t.Errorf("unexpected contents: %q", data)
	}
}

func TestCreateTemp(t *testing.T) {
	dir := t.TempDir()
	const prefix = "sequential-"
	var created atomic.Int32

	for range 100 {
		t.Run("create", func(t *testing.T) {
			t.Parallel()

			f, err := sequential.CreateTemp(dir, prefix)
			if err != nil {
				t.Fatal(err)
			}
			created.Add(1)
			defer func() { _ = f.Close() }()

			if got := filepath.Dir(f.Name()); got != dir {
				t.Errorf("expected directory %q, got %q", dir, got)
			}
			if !strings.HasPrefix(filepath.Base(f.Name()), prefix) {
				t.Errorf("unexpected filename: %q", f.Name())
			}
			if _, err := f.WriteString("hello"); err != nil {
				t.Fatal(err)
			}
		})
	}

	// Check uniqueness after all parallel subtests have completed.
	t.Cleanup(func() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if want := int(created.Load()); len(entries) != want {
			t.Errorf("expected %d files, got %d", want, len(entries))
		}
	})
}

func TestOpenNotExist(t *testing.T) {
	f, err := sequential.Open(filepath.Join(t.TempDir(), "missing"))
	if f != nil {
		_ = f.Close()
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected os.ErrNotExist, got %v", err)
	}
}

func TestCreateTempNotExist(t *testing.T) {
	f, err := sequential.CreateTemp(filepath.Join(t.TempDir(), "missing"), "prefix-")
	if f != nil {
		_ = f.Close()
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected os.ErrNotExist, got %v", err)
	}
}
