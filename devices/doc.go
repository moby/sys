// Package devices provides utilities for discovering Linux devices
// and constructing device configurations.
//
// It is intended for use by container engines and other software
// that construct container device configurations based on existing
// host devices.
//
// The package originated in runc's libcontainer/devices package
// and was moved to allow its use without a dependency on runc.
package devices
