// Package signal provides helper functions for dealing with signals across
// various operating systems.
package signal

import (
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// NotifyFunc registers f to receive notifications of the specified signals.
// If no signals are provided, signals are registered as described by
// [CatchAll]. Otherwise, signals are registered using [signal.Notify].
//
// Notifications are buffered up to buf, and f is called serially in a
// separate goroutine. If buf is less than 1, a buffer of 1 is used.
// Notifications may be dropped if the buffer is full.
//
// The returned stop function unregisters the signal notifications and is
// safe to call multiple times, including concurrently. Any pending
// notifications are processed before the goroutine exits. The stop
// function does not wait for f to return and may be called from f.
func NotifyFunc(sig []os.Signal, buf int, f func(os.Signal)) (stop func()) {
	c := make(chan os.Signal, max(1, buf))
	if len(sig) == 0 {
		// Since Go 1.14, the runtime uses SIGURG for asynchronous
		// preemption. Exclude it from catch-all registrations to avoid
		// spurious callbacks and consuming buffer space.
		// See https://github.com/golang/go/issues/24543.
		CatchAll(c)
	} else {
		signal.Notify(c, sig...)
	}

	return notifyFuncWithChannel(c, f)
}

func notifyFuncWithChannel(c chan os.Signal, f func(os.Signal)) (stop func()) {
	go func() {
		for s := range c {
			f(s)
		}
	}()

	return sync.OnceFunc(func() {
		StopCatch(c)
	})
}

// CatchAll catches all signals and relays them to the specified channel.
// SIGURG is ignored, as it is used by the Go runtime for internal purposes
// (see https://github.com/golang/go/issues/24543).
func CatchAll(sigc chan os.Signal) {
	var handledSigs []os.Signal
	for n, s := range SignalMap {
		if n == "URG" {
			continue
		}
		handledSigs = append(handledSigs, s)
	}
	signal.Notify(sigc, handledSigs...)
}

// StopCatch stops catching the signals and closes the specified channel.
func StopCatch(sigc chan os.Signal) {
	signal.Stop(sigc)
	close(sigc)
}

// ParseSignal translates a string to a valid syscall signal.
// It returns an error if the signal map doesn't include the given signal.
func ParseSignal(rawSignal string) (syscall.Signal, error) {
	s, err := strconv.Atoi(rawSignal)
	if err == nil {
		if s == 0 {
			return -1, fmt.Errorf("invalid signal: %s", rawSignal)
		}
		return syscall.Signal(s), nil
	}
	sig, ok := SignalMap[strings.TrimPrefix(strings.ToUpper(rawSignal), "SIG")]
	if !ok {
		return -1, fmt.Errorf("invalid signal: %s", rawSignal)
	}
	return sig, nil
}

// ValidSignalForPlatform returns true if a signal is valid on the platform
func ValidSignalForPlatform(sig syscall.Signal) bool {
	for _, v := range SignalMap {
		if v == sig {
			return true
		}
	}
	return false
}
