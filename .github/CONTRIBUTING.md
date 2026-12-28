# Contributing

This repository is part of the [Moby Project](https://mobyproject.org/).
Contributions are welcome.

For general contribution practices and community guidelines, see the
[Moby contribution guidelines](https://github.com/moby/moby?tab=contributing-ov-file).

## Reporting issues

Search existing issues before opening a new report. Include reproduction
steps, the affected module and version, and relevant platform information.

Report security vulnerabilities privately, as described in our
[security policy](https://github.com/moby/sys/security/policy).

## Design principles

The modules in this repository are intended to be small, focused,
and reusable building blocks.

- Prefer simple, conventional implementations over unnecessary abstractions.
- Keep modules independent and avoid coupling them to specific consumers.
- Favor stability, backward compatibility, and predictable behavior.
- Keep exported APIs small and well-defined.
- Discuss significant API changes, new modules, and larger refactoring
  proposals before starting implementation.

## Dependencies and Go versions

As libraries, these modules aim to impose as few requirements as possible
on their consumers.

Prefer the Go standard library and avoid unnecessary dependencies,
including dependencies used only for testing.

Declare the minimum dependency versions needed by the module, rather
than the latest available versions.

Raise minimum dependency versions when needed for functionality,
correctness, security, or compatibility. A vulnerability in a dependency
does not by itself warrant raising the minimum required version if the
module is unaffected.

Similarly, avoid raising the minimum Go version without a concrete need.

Go's [Minimal Version Selection](https://go.dev/ref/mod#minimal-version-selection)
(MVS) and semantic versioning allow consumers to use newer, compatible
dependency versions without imposing those requirements on other consumers.

## Coding style and testing

Follow existing package conventions, [Effective Go](https://go.dev/doc/effective_go),
and the [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments).

- Format Go source files with `gofmt`.
- Document exported APIs and their expectations and limitations.
- Explain non-obvious intent and constraints in comments.
- Include tests for behavioral changes and bug fixes.
- Account for platform-specific behavior and build constraints.
- Run the relevant tests and validation before submitting changes.

## Commit messages and pull request titles

Follow the [scoped commits](https://scopedcommits.com/) convention.
Use a short, imperative summary, prefixed with the affected module
or component, for example:

- `mountinfo: Handle escaped paths`
- `atomicwriter: Preserve file permissions`
- `ci: Update test matrix`

Keep commits focused and independently reviewable. Explain the motivation
for the change and any important context, constraints, or consequences
that are not apparent from the diff.

Use the same summary convention for pull request titles.

Do not include GitHub issue/PR shorthand or URLs in commit messages; put
those references in the PR description. Use commit hashes when referring
to other code changes in commit messages.

### Sign your work

All commits must be signed off to certify compliance with the [Developer Certificate of Origin](https://developercertificate.org/) (DCO).
Configure your Git identity and use `git commit -s` to add a `Signed-off-by` trailer to your commits.
Use a known identity (sorry, no anonymous contributions).

## AI usage policy

Follow the shared [AI usage policy](https://github.com/moby/.github/blob/main/AI_POLICY.md).

Contributors remain responsible for their submissions, including AI-assisted
contributions. Review, edit, and validate AI-generated content before
submitting it, including code, documentation, issues, pull request
descriptions, comments, and commit messages.

Disclose AI assistance using a `Created with: <AGENT NAME>` note in pull
request descriptions or an `Assisted-by:` trailer in commit messages.
Reserve `Co-Authored-By` trailers for human contributors.
