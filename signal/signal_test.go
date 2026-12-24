package signal_test

import (
	"syscall"
	"testing"

	"github.com/moby/sys/signal"
)

func TestParseSignal(t *testing.T) {
	_, err := signal.ParseSignal("0")
	expectedErr := "invalid signal: 0"
	if err == nil || err.Error() != expectedErr {
		t.Errorf("expected  %q, but got %v", expectedErr, err)
	}

	_, err = signal.ParseSignal("SIG")
	expectedErr = "invalid signal: SIG"
	if err == nil || err.Error() != expectedErr {
		t.Errorf("expected  %q, but got %v", expectedErr, err)
	}

	for sigStr := range signal.SignalMap {
		responseSignal, err := signal.ParseSignal(sigStr)
		if err != nil {
			t.Error(err)
		}
		sig := signal.SignalMap[sigStr]
		if responseSignal != sig {
			t.Errorf("expected: %q, got: %q", sig, responseSignal)
		}
	}
}

func TestValidSignalForPlatform(t *testing.T) {
	isValidSignal := signal.ValidSignalForPlatform(syscall.Signal(0))
	if isValidSignal {
		t.Error("expected !isValidSignal")
	}

	for _, sigN := range signal.SignalMap {
		isValidSignal = signal.ValidSignalForPlatform(sigN)
		if !isValidSignal {
			t.Error("expected isValidSignal")
		}
	}
}
