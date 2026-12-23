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

	err := syscall.Kill(syscall.Getpid(), syscall.SIGURG)
	if err != nil {
		t.Fatal(err)
	}
	timer := time.NewTimer(1 * time.Second)
	defer timer.Stop()
	select {
	case <-timer.C:
	case s := <-sigs:
		t.Fatalf("expected no signals to be handled, but received %q", s.String())
	}
}

func TestStopCatch(t *testing.T) {
	sig := signal.SignalMap["HUP"]
	channel := make(chan os.Signal, 1)
	signal.CatchAll(channel)
	_ = syscall.Kill(syscall.Getpid(), sig)
	signalString := <-channel
	if signalString.String() != sig.String() {
		t.Errorf("expected: %q, got: %q", sig, signalString)
	}

	signal.StopCatch(channel)
	_, ok := <-channel
	if ok {
		t.Error("expected: !ok, got: ok")
	}
}
