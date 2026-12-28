# Moby sys

This repository provides a collection of reusable Go modules for low-level
system operations.

These modules are used by projects such as Moby, containerd, and runc.
They are intended to be used independently and are not specific to any of
these projects.

Each module is independently versioned and released.

| Module                                                                      | Description                                  |
| :-------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------- |
| [github.com/moby/sys/atomicwriter](https://pkg.go.dev/github.com/moby/sys/atomicwriter) | Provides utilities to perform atomic writes to a file or set of files. |
| [github.com/moby/sys/capability](https://pkg.go.dev/github.com/moby/sys/capability) | Provides utilities for manipulating Linux capabilities. |
| [github.com/moby/sys/devices](https://pkg.go.dev/github.com/moby/sys/devices) | Provides utilities for discovering Linux devices and constructing device configurations. |
| [github.com/moby/sys/mount](https://pkg.go.dev/github.com/moby/sys/mount) | Provides utilities for mounting and unmounting filesystems. |
| [github.com/moby/sys/mountinfo](https://pkg.go.dev/github.com/moby/sys/mountinfo) | Provides utilities to retrieve information about OS mounts. |
| [github.com/moby/sys/reexec](https://pkg.go.dev/github.com/moby/sys/reexec) | Provides utilities for re-executing Go programs as BusyBox-style multi-call binaries. |
| [github.com/moby/sys/sequential](https://pkg.go.dev/github.com/moby/sys/sequential) | Provides utilities for opening files for sequential access on Windows. |
| [github.com/moby/sys/signal](https://pkg.go.dev/github.com/moby/sys/signal) | Provides utilities for handling operating system signals across platforms. |
| [github.com/moby/sys/symlink](https://pkg.go.dev/github.com/moby/sys/symlink) | Provides utilities for scoped symbolic link resolution and Windows long-path support. |
| [github.com/moby/sys/user](https://pkg.go.dev/github.com/moby/sys/user) | Provides utilities for user and group lookup, identity mapping, and filesystem ownership. |
| [github.com/moby/sys/userns](https://pkg.go.dev/github.com/moby/sys/userns) | Provides utilities to detect if a process is running in a Linux user namespace. |

## Contributing

See the [contribution guidelines](.github/CONTRIBUTING.md).

For reporting vulnerabilities, see our [security policy](.github/SECURITY.md).

## Licensing

Unless otherwise specified, this repository is licensed under the
[Apache License, Version 2.0](LICENSE).

Individual modules may have their own licensing terms. Refer to the
license and copyright notices accompanying each module.
