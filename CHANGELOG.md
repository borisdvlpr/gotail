# Changelog

## [1.1.3] - 2026-12-31

`gotail setup` now works with a `user-data` file that already has a `runcmd` block, and stops with an error instead of changing a file it can't edit safely. Answers piped into the interactive setup are no longer lost.

### Upgrade notes

- Earlier versions added a second `runcmd` block if the file already had one. `gotail setup` now rejects such a file with exit code 65. Merge the two blocks into one, or start again from a fresh `user-data` file. ([#25](https://github.com/borisdvlpr/gotail/pull/25))

### Changed

- `gotail setup` now refuses a `user-data` file that is larger than 1 MiB or is not a regular file, and on Linux and macOS also one that is a symlink. It exits with code 74. ([#25](https://github.com/borisdvlpr/gotail/pull/25))
- Builds from source with Task now take the version shown by `gotail --version` from the latest git tag, with `-snapshot` added only if there are uncommitted changes. Before, the version came from a file that could be out of date. ([#24](https://github.com/borisdvlpr/gotail/pull/24))

### Fixed

- `gotail setup` now adds its commands to the end of an existing `runcmd` block and leaves the rest of the file as it was. Before, it always added a new `runcmd` block, even if the file already had one. ([#25](https://github.com/borisdvlpr/gotail/pull/25))
- `gotail setup` now reads all the answers when they are piped in. Before, answers after the first prompt could be lost. ([#24](https://github.com/borisdvlpr/gotail/pull/24))

[All changes](https://github.com/borisdvlpr/gotail/compare/v1.1.2...v1.1.3)

## Earlier releases

Releases up to v1.1.2 are described on the [releases page](https://github.com/borisdvlpr/gotail/releases).
