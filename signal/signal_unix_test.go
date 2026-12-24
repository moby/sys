//go:build darwin || linux

package signal_test

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/moby/sys/signal"
)

// TestNotifyFunc verifies that callbacks receive notifications for the
// registered signals, including catch-all registrations and registrations
// using the minimum buffer size.
func TestNotifyFunc(t *testing.T) {
	for _, tc := range []struct {
		name string
		sig  []os.Signal
		buf  int
		send []syscall.Signal
	}{
		{
			name: "single signal",
			sig:  []os.Signal{syscall.SIGUSR1},
			buf:  1,
			send: []syscall.Signal{syscall.SIGUSR1},
		},
		{
			name: "multiple signals",
			sig:  []os.Signal{syscall.SIGUSR1, syscall.SIGUSR2},
			buf:  2,
			send: []syscall.Signal{syscall.SIGUSR1, syscall.SIGUSR2},
		},
		{
			name: "all signals",
			buf:  128,
			send: []syscall.Signal{syscall.SIGUSR1, syscall.SIGUSR2},
		},
		{
			// SIGURG is excluded from catch-all registrations but must
			// still be supported when explicitly requested.
			name: "explicit SIGURG",
			sig:  []os.Signal{syscall.SIGURG},
			buf:  1,
			send: []syscall.Signal{syscall.SIGURG},
		},
		{
			name: "zero buffer",
			sig:  []os.Signal{syscall.SIGUSR1},
			send: []syscall.Signal{syscall.SIGUSR1},
		},
		{
			name: "negative buffer",
			sig:  []os.Signal{syscall.SIGUSR1},
			buf:  -1,
			send: []syscall.Signal{syscall.SIGUSR1},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			received := make(chan os.Signal, 1)
			stop := signal.NotifyFunc(tc.sig, tc.buf, func(sig os.Signal) {
				// Catch-all registrations may also receive unrelated
				// signals, including signals used by the Go runtime.
				if len(tc.sig) == 0 && sig != syscall.SIGUSR1 && sig != syscall.SIGUSR2 {
					return
				}
				received <- sig
			})
			defer stop()

			for _, sig := range tc.send {
				if err := syscall.Kill(os.Getpid(), sig); err != nil {
					t.Fatal(err)
				}

				select {
				case got := <-received:
					if got != sig {
						t.Fatalf("expected %v, got %v", sig, got)
					}
				case <-time.After(5 * time.Second):
					t.Fatalf("timed out waiting for signal %v", sig)
				}
			}
		})
	}
}

// TestNotifyFuncIgnoreSigUrg verifies that catch-all registrations
// exclude SIGURG, which is used internally by the Go runtime.
func TestNotifyFuncIgnoreSigUrg(t *testing.T) {
	received := make(chan os.Signal, 1)
	stop := signal.NotifyFunc(nil, 1, func(sig os.Signal) {
		if sig == syscall.SIGURG {
			received <- sig
		}
	})
	defer stop()

	if err := syscall.Kill(os.Getpid(), syscall.SIGURG); err != nil {
		t.Fatal(err)
	}

	select {
	case sig := <-received:
		t.Fatalf("unexpected signal: %v", sig)
	case <-time.After(time.Second):
	}
}

// TestNotifyFuncMultipleRegistrations verifies that multiple callbacks can
// subscribe to the same signal and that stopping one registration does not
// affect the others.
func TestNotifyFuncMultipleRegistrations(t *testing.T) {
	sig := syscall.SIGUSR1
	first := make(chan os.Signal, 1)
	second := make(chan os.Signal, 1)

	stopFirst := signal.NotifyFunc([]os.Signal{sig}, 1, func(s os.Signal) {
		first <- s
	})
	defer stopFirst()

	stopSecond := signal.NotifyFunc([]os.Signal{sig}, 1, func(s os.Signal) {
		second <- s
	})
	defer stopSecond()

	send := func() {
		t.Helper()
		if err := syscall.Kill(os.Getpid(), sig); err != nil {
			t.Fatal(err)
		}
	}

	receive := func(c <-chan os.Signal) {
		t.Helper()
		select {
		case got := <-c:
			if got != sig {
				t.Fatalf("expected %v, got %v", sig, got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for signal")
		}
	}

	send()
	receive(first)
	receive(second)

	stopFirst()

	send()
	receive(second)

	select {
	case got := <-first:
		t.Fatalf("unexpected signal after stopping: %v", got)
	default:
	}
}

// TestNotifyFuncStopFromCallback verifies that a callback can unregister
// its own signal notifications without deadlocking.
func TestNotifyFuncStopFromCallback(t *testing.T) {
	done := make(chan struct{})
	stops := make(chan func(), 1)

	stop := signal.NotifyFunc(
		[]os.Signal{syscall.SIGUSR1}, 1, func(os.Signal) {
			(<-stops)()
			close(done)
		},
	)
	defer stop()
	stops <- stop

	if err := syscall.Kill(os.Getpid(), syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for callback to stop")
	}
}

func TestCatchAll(t *testing.T) {
	sigs := make(chan os.Signal, 1)
	signal.CatchAll(sigs)
	defer signal.StopCatch(sigs)

	for _, sig := range []syscall.Signal{
		syscall.SIGHUP,
		syscall.SIGUSR1,
		syscall.SIGUSR2,
	} {
		t.Run(sig.String(), func(t *testing.T) {
			if err := syscall.Kill(os.Getpid(), sig); err != nil {
				t.Fatal(err)
			}
			select {
			case s := <-sigs:
				if s != sig {
					t.Errorf("expected: %v, got: %v", sig, s)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("timed out waiting for %v", sig)
			}
		})
	}
}

func TestCatchAllIgnoreSigUrg(t *testing.T) {
	sigs := make(chan os.Signal, 1)
	signal.CatchAll(sigs)
	defer signal.StopCatch(sigs)

	if err := syscall.Kill(os.Getpid(), syscall.SIGURG); err != nil {
		t.Fatal(err)
	}
	select {
	case <-time.After(time.Second):
	case sig := <-sigs:
		t.Fatalf("expected no signals, got: %v", sig)
	}
}

func TestStopCatch(t *testing.T) {
	sig := syscall.SIGHUP
	channel := make(chan os.Signal, 1)
	signal.CatchAll(channel)
	if err := syscall.Kill(syscall.Getpid(), sig); err != nil {
		signal.StopCatch(channel)
		t.Fatal(err)
	}
	select {
	case s := <-channel:
		if s != sig {
			t.Errorf("expected: %q, got: %q", sig, s)
		}
	case <-time.After(5 * time.Second):
		t.Error("timed out waiting for signal")
	}

	signal.StopCatch(channel)
	select {
	case _, ok := <-channel:
		if ok {
			t.Error("expected: !ok, got: ok")
		}
	case <-time.After(5 * time.Second):
		t.Error("timed out waiting for channel to close")
	}
}
