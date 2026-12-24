// Package reexectest provides helpers for subprocess tests and benchmarks that
// re-exec the current test binary. The child process is selected by setting
// argv0 to a deterministic token derived from (t.Name(), name), while
// -test.run or -test.bench is used to select the current test or benchmark.
//
// Typical usage:
//
//	func TestSomething(t *testing.T) {
//		if reexectest.Run(t, "child", func(t *testing.T) {
//			// child branch
//		}) {
//			return
//		}
//
//		// parent branch
//		cmd := reexectest.Command(t, "child", "arg1")
//		out, err := cmd.CombinedOutput()
//		if err != nil {
//			t.Fatalf("child failed: %v\n%s", err, out)
//		}
//	}
//
// Arguments passed to [Command] or [CommandContext] are forwarded to the child
// unchanged. Arguments beginning with "-" are not interpreted as flags by the
// test binary and may be parsed by the child as needed.
//
// The same helpers can be used from benchmarks:
//
//	func BenchmarkSomething(b *testing.B) {
//		if reexectest.Run(b, "child", func(b *testing.B) {
//			// child branch
//		}) {
//			return
//		}
//
//		for b.Loop() {
//			cmd := reexectest.Command(b, "child", "arg1")
//			if out, err := cmd.CombinedOutput(); err != nil {
//				b.Fatalf("child failed: %v\n%s", err, out)
//			}
//		}
//	}
package reexectest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/moby/sys/reexec"
)

const argv0Prefix = "reexectest-"

// argv0Token returns a short (16 hex chars) deterministic argv0 token
// based on the test's name to prevent collisions.
func argv0Token(t testing.TB, name string) string {
	sum := sha256.Sum256([]byte(t.Name() + "\x00" + name))
	return argv0Prefix + hex.EncodeToString(sum[:8])
}

// Run runs f in the current process iff it is the matching child process for
// (t, name). It returns true if f ran (i.e., we are the child).
//
// When Run returns true, callers should return from the test or benchmark
// to avoid running the parent branch in the child process.
func Run[T testing.TB](t T, name string, f func(T)) bool {
	t.Helper()

	if os.Args[0] != argv0Token(t, name) {
		return false
	}

	// Validate the arguments injected by CommandContext, including the "--"
	// separator. Arguments after the separator belong to the caller and are
	// passed through unchanged.
	args := testArgs(t)
	offset := 1 + len(args)
	if len(os.Args) < offset || !slices.Equal(os.Args[1:offset], args) {
		t.Fatalf("unexpected reexec arguments: %q", os.Args)
	}

	// Scrub the injected test arguments for the lifetime of the child test.
	origArgs := os.Args
	os.Args = append([]string{os.Args[0]}, os.Args[offset:]...)
	t.Cleanup(func() {
		os.Args = origArgs
	})

	f(t)
	return true
}

// Command returns an [*exec.Cmd] configured to re-exec the current test binary
// as a subprocess for the given test or benchmark and name.
//
// It is a convenience wrapper around [CommandContext] using [testing.TB.Context]
// as context.
func Command(t testing.TB, name string, args ...string) *exec.Cmd {
	return commandContext(t, t.Context(), name, args...)
}

// CommandContext returns an [*exec.Cmd] configured to re-exec the current test
// binary as a subprocess for the given test and name.
//
// The child process is restricted to run only the current test, benchmark,
// or their respective subtests or sub-benchmarks. Child benchmarks are run
// with -test.benchtime=1x to prevent repeated execution of the child handler.
// Its argv[0] is set to a deterministic token derived from (t.Name(), name),
// which is used by [Run] to select the child execution path.
//
// The provided context controls cancellation of the subprocess in the same way
// as [exec.CommandContext].
//
// On Linux, the returned command has [syscall.SysProcAttr.Pdeathsig] set to
// SIGTERM, so the child receives SIGTERM if the creating thread dies. Callers
// may modify SysProcAttr before starting the command.
//
// It is analogous to [exec.CommandContext], but targets the current test binary.
func CommandContext(t testing.TB, ctx context.Context, name string, args ...string) *exec.Cmd {
	return commandContext(t, ctx, name, args...)
}

func commandContext(t testing.TB, ctx context.Context, name string, args ...string) *exec.Cmd {
	argv := append([]string{argv0Token(t, name)}, testArgs(t)...)
	argv = append(argv, args...)
	return reexec.CommandContext(ctx, argv...)
}

func testRunPattern(name string) string {
	parts := strings.Split(name, "/")
	for i := range parts {
		parts[i] = "^" + regexp.QuoteMeta(parts[i]) + "$"
	}
	return strings.Join(parts, "/")
}

// testArgs returns the testing flags used to select the current test
// or benchmark in the child process.
func testArgs(t testing.TB) []string {
	name := t.Name()
	pattern := testRunPattern(name)

	// Match by name because type assertions may miss wrappers embedding testing.TB.
	if strings.HasPrefix(name, "Benchmark") {
		return []string{
			"-test.run=^$",
			"-test.bench=" + pattern,
			"-test.benchtime=1x",
			"--",
		}
	}
	return []string{"-test.run=" + pattern, "--"}
}
