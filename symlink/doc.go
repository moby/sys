// Package symlink provides utilities for scoped symbolic link resolution
// and Windows long-path support.
//
// [FollowSymlinkInScope] extends [path/filepath.EvalSymlinks] by constraining
// symbolic link resolution to a specified root. The package also provides
// a Windows long-path aware version of [path/filepath.EvalSymlinks].
//
// The code from [path/filepath.EvalSymlinks] has been adapted in fs.go.
// Read the [LICENSE.BSD] file that governs fs.go and [LICENSE.APACHE] for
// fs_unix_test.go.
//
// [LICENSE.APACHE]: https://github.com/moby/sys/blob/symlink/v0.2.0/symlink/LICENSE.APACHE
// [LICENSE.BSD]: https://github.com/moby/sys/blob/symlink/v0.2.0/symlink/LICENSE.APACHE
package symlink
