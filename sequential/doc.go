// Package sequential provides functions for opening files for sequential
// access on Windows.
//
// On Windows, files are opened with the FILE_FLAG_SEQUENTIAL_SCAN flag
// to reduce pressure on the system's standby list when accessing large
// files, such as container image layers during docker load.
//
// On other platforms, the functions are equivalent to their counterparts
// in the [os] package.
package sequential
