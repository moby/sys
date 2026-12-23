//go:build darwin || linux

package signal_test

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/moby/sys/signal"
)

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
