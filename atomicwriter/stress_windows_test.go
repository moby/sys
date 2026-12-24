package atomicwriter_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/moby/sys/atomicwriter"
)

func classifyError(err error) string {
	var op string
	var linkErr *os.LinkError
	var pathErr *os.PathError
	switch {
	case errors.As(err, &linkErr):
		op = linkErr.Op
	case errors.As(err, &pathErr):
		op = pathErr.Op
	default:
		op = "unknown operation"
	}

	var errno syscall.Errno
	if errors.As(err, &errno) {
		return fmt.Sprintf("%s: %d (%v)", op, errno, errno)
	}
	return fmt.Sprintf("%s: %v", op, err)
}

func TestWriteFileStress(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping stress test")
	}

	const (
		duration       = 5 * time.Minute
		workers        = 4
		filesPerWorker = 10
	)

	dir := t.TempDir()

	type result struct {
		count    uint64
		failures uint64
		errors   map[string]uint64
	}
	results := make([]result, workers)

	start := time.Now()
	deadline := start.Add(duration)

	var wg sync.WaitGroup
	for worker := range results {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()

			r := &results[worker]
			r.errors = make(map[string]uint64)

			for time.Now().Before(deadline) {
				fileName := filepath.Join(dir, fmt.Sprintf(
					"test_daemon_%d_%d.json", worker, r.count%filesPerWorker,
				))
				r.count++

				data := fmt.Appendf(nil, `{
  "builder": {
    "gc": {
      "defaultKeepStorage": "20GB",
      "enabled": true
    }
  },
  "experimental": false,
  "worker": %d,
  "iteration": %d
}`, worker, r.count)

				if err := atomicwriter.WriteFile(fileName, data, 0o644); err != nil {
					r.failures++
					r.errors[classifyError(err)]++

					if r.failures <= 10 {
						t.Logf("Worker %d: write failed at iteration %d (%s): %v",
							worker, r.count, time.Since(start), err)
					}
				}
			}
		}(worker)
	}
	wg.Wait()

	elapsed := time.Since(start)
	var count, failures uint64
	errorCounts := make(map[string]uint64)
	for worker, r := range results {
		count += r.count
		failures += r.failures

		for kind, n := range r.errors {
			errorCounts[kind] += n
		}

		t.Logf("Worker %d: %d writes, %d succeeded, %d failed",
			worker, r.count, r.count-r.failures, r.failures)
	}

	for _, kind := range slices.Sorted(maps.Keys(errorCounts)) {
		t.Logf("Error breakdown: %d x %s", errorCounts[kind], kind)
	}

	if count == 0 {
		t.Fatal("No writes attempted")
	}

	t.Logf("Completed %d writes in %s (%.1f writes/sec): %d succeeded, %d failed (%.4f%% failure rate)",
		count, elapsed, float64(count)/elapsed.Seconds(),
		count-failures, failures, 100*float64(failures)/float64(count))

	if failures != 0 {
		t.Errorf("%d of %d writes failed", failures, count)
	}
}
