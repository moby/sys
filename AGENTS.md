# Contribution guidelines

Read and follow [.github/CONTRIBUTING.md](.github/CONTRIBUTING.md)
before making changes or opening pull requests.

# Repository layout

This repository contains independently versioned Go modules.

Run Go commands from the relevant module directory.
Do not introduce dependencies or raise minimum Go or dependency
versions as incidental changes.

# Submitting contributions

- Follow the shared [AI usage policy](https://github.com/moby/.github/blob/main/AI_POLICY.md).
- Review and refine generated content before submitting it. Remove
  redundant explanations, unnecessary comments, and unrelated changes.
- Disclose AI assistance using a `Created with: <AGENT NAME>` note in
  pull request descriptions or an `Assisted-by:` commit trailer.
- Reserve `Co-Authored-By` trailers for human contributors.
- Follow the [scoped commits](https://scopedcommits.com/) convention
  for commit summaries and pull request titles.
- Follow the [pull request template](.github/PULL_REQUEST_TEMPLATE.md),
  including its release note guidelines.
