package atomicwriter_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/moby/sys/atomicwriter"
)

func TestWriteFileStress(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping stress test")
	}

	fileName := filepath.Join(t.TempDir(), "test_daemon.json")
	data := []byte(`{
  "builder": {
    "gc": {
      "defaultKeepStorage": "20GB",
      "enabled": true
    }
  },
  "experimental": false
}`)

	start := time.Now()
	var count uint64
	for time.Since(start) < 5*time.Minute {
		count++
		if err := atomicwriter.WriteFile(fileName, data, 0o644); err != nil {
			t.Fatalf("Write failed after %d iterations (%s): %v",
				count, time.Since(start), err)
		}
	}
	t.Logf("Completed %d iterations in %s", count, time.Since(start))
}
