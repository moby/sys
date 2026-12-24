package signal_test

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/moby/sys/signal"
)

func ExampleNotifyFunc() {
	// Register a callback to receive interrupt notifications (Ctrl+C),
	// allowing one pending notification while the callback is executing.
	stop := signal.NotifyFunc([]os.Signal{os.Interrupt}, 1, func(s os.Signal) {
		fmt.Println("received:", s)
	})
	defer stop()

	// Continue with normal program execution.
	fmt.Println("registered handler for interrupt")

	// Output:
	// registered handler for interrupt
}

// TestNotifyFuncDrain verifies that stopping does not block on an executing
// callback and that pending notifications are processed serially.
func TestNotifyFuncDrain(t *testing.T) {
	c := make(chan os.Signal, 1)
	started := make(chan struct{})
	release := make(chan struct{})
	received := make(chan os.Signal, 2)

	stop := signal.NotifyFuncWithChannel(c, func(s os.Signal) {
		if s == os.Interrupt {
			close(started)
			<-release
		}
		received <- s
	})
	defer stop()

	c <- os.Interrupt
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for callback to start")
	}

	// Queue another notification while the first callback is blocked.
	c <- syscall.SIGTERM

	stopped := make(chan struct{})
	go func() {
		stop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("stop blocked waiting for callback")
	}

	close(release)

	for _, want := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
		select {
		case got := <-received:
			if got != want {
				t.Fatalf("expected %v, got %v", want, got)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for %v", want)
		}
	}
}

// TestNotifyFuncStop verifies that the returned stop function is safe to
// call multiple times, including concurrently.
func TestNotifyFuncStop(t *testing.T) {
	for _, concurrent := range []bool{false, true} {
		t.Run(fmt.Sprintf("concurrent=%t", concurrent), func(t *testing.T) {
			stop := signal.NotifyFunc([]os.Signal{os.Interrupt}, 1, func(os.Signal) {})
			defer stop()

			if concurrent {
				var wg sync.WaitGroup
				for range 10 {
					wg.Add(1)
					go func() {
						defer wg.Done()
						stop()
					}()
				}
				wg.Wait()
			} else {
				stop()
				stop()
			}
		})
	}
}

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
