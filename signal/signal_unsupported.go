//go:build !linux && !darwin && !freebsd && !windows

package signal

import (
	"syscall"
)

// signalMap is empty on platforms for which no signal mappings are defined.
var signalMap = map[string]syscall.Signal{}
