//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package user

// Export for testing.

var (
	LookupGroupFileFilter = lookupGroupFileFilter
	LookupUserFileFilter  = lookupUserFileFilter
)
