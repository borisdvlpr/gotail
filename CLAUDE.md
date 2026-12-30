# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

gotail is a Go CLI (Cobra) that bootstraps Tailscale onto a freshly flashed Raspberry Pi SD card. It locates the cloud-init `user-data` file on the mounted boot partition and adds commands to its `runcmd:` block (creating one if needed) that install Tailscale and run `tailscale up` on first boot. Go port of [tailgraft](https://github.com/tailscale-dev/tailgraft). Targets Linux, macOS, and Windows.

## Commands

Uses [Task](https://taskfile.dev) (`taskfile.yaml`):

```sh
task test      # go test ./... -v
task build     # runs tests, then builds bin/gotail with version from `git describe --tags` (+ "-snapshot" if there are uncommitted changes)
task install   # build + copy to ~/.local/bin (or WindowsApps on Windows)
task clean
```

Run a single test / package:

```sh
go test ./internal/input -run TestValidateTags -v
go test ./cmd -run TestSetup_Success -v
```

CI (`.github/actions/test/action.yaml`) runs on ubuntu/windows/macos and checks, in order: `go build -v ./...`, `gofmt -d ./`, `go vet ./...`, `go test -v -coverpkg=./... -coverprofile=coverage.txt -covermode=atomic ./...`. Run `gofmt` and `go vet` locally before pushing.

Run without building: `go run main.go setup [--file config.yaml]` (requires root/Administrator; on Unix it re-execs itself via `sudo`).

## Architecture

**Dependency injection for testability.** `cmd/root.go:Execute()` is the only place real implementations are wired: an `afero.OsFs`, `system.DefaultRootChecker`, and `file.NewSystemSearcher(fs)`. These are passed into `NewSetupCmd(SetupCommand{...})`. Tests build the command with `afero.NewMemMapFs()` and mock `RootChecker`/`DriveSearcher` implementations — all filesystem access must go through the injected `afero.Fs`, never `os` directly, or it won't be testable.

**Setup flow** (`cmd/setup.go`): check root → find `user-data` → load config from YAML (`--file`, bound via viper) or interactive prompts (`internal/input.PromptUser`) → `config.Validate()` → validate the hostname and validate/normalize subnets and tags (`internal/input`) → build `tailscale up` flags and extra `runcmd` entries → merge into `user-data` with `cloudinit.AddRunCmds`, which edits the text instead of re-serialising the YAML so the rest of the file keeps its layout. Each runcmd entry is rendered by `buildRunCmd` as a double-quoted YAML flow sequence; quoting matters because cloud-init parses runcmd as YAML and unquoted commas (multiple subnets/tags) would split arguments.

**Platform-specific code via build tags.** Two packages split by OS:
- `internal/file`: each `*_utils.go` file (`linux`, `darwin`, `windows`, and `!linux && !darwin && !windows`) provides its own `NewSystemSearcher` returning a `SystemSearcher` with a platform `DriveSearcher`. Linux shells out to `lsblk --json` and only searches mountpoints under `/run/media`, `/media`, `/mnt`; Windows uses Win32 APIs (`golang.org/x/sys/windows`) and only searches removable/fixed drives with FAT/FAT32/exFAT filesystems; macOS searches each volume under `/Volumes` in turn (`searchVolumes` in the untagged `file.go`, so it's testable on any OS). On every platform, a walk error on one mountpoint/drive/volume counts as "no match" and the search continues. Unsupported OSes get a `nil` searcher, which `FindUserData` turns into exit code 71. Linux fans out one goroutine per device/partition (covering its mountpoints), Windows one per drive; both use `drainSearchChan` to take the first hit and cancel the rest.
- `internal/system`: `CheckRoot` — Unix re-execs under `sudo` via `syscall.Exec`; Windows only checks token elevation and errors (no UAC auto-elevation). Both delegate to a function that takes its OS operations as parameters (`checkRootWithEnv` / `checkRootWithChecker`); tests drive those with fakes, so no test needs root or `sudo`.

When adding OS-specific behavior, add it to every build-tagged variant; tests for these files carry the same build tags and only run in CI on the matching OS.

**Errors and exit codes.** `internal/error.StatusError{Status, StatusCode}` (imported as `ierror`) carries a process exit code; `Execute()` unwraps it with `errors.As` and calls `os.Exit(StatusCode)`. Codes follow sysexits/shell conventions (1 general/validation, 2 `user-data` not found, 65 invalid config file, or `user-data` that is invalid or can't be merged safely, 66 unreadable config file, 71 unsupported OS, 74 `user-data` I/O error, 126/127 sudo/elevation problems).

**Config** (`internal/config`): YAML fields are strings; `exit_node`/`subnet_router` must be `"y"`, `"n"` or omitted (enforced by `Validate`). `auth_key` and `hostname` are required; `subnets` required when `subnet_router: y`. The hostname must be a single RFC 1123 label (`input.ValidateHostname`) because it is interpolated into a root shell command. Subnets must have no host bits set (`tailscale up` rejects them) and are trimmed; tags are entered bare (`server,prod-2`) and normalized to `tag:server,tag:prod-2`.

## Conventions

- Tests are table-driven with a `<Name>TestCase` struct whose `id` field is a descriptive snake_case name. Most prefix failure messages with `tc.id`; a few use `t.Run(tc.id, …)` subtests instead. `cmd` tests are mostly standalone `TestSetup_*`/`TestVersion_*` functions sharing `MockRootChecker`, `MockSearcher` and the `captureOutput` helper.
- Write command output with `fmt.Fprint*(cmd.OutOrStdout(), …)`, not `cmd.Print*`: cobra's `Print*` go to stderr unless `SetOut` was called, so tests that call `SetOut` won't catch it.
- Commit messages use Conventional Commits, usually with a scope (`feat(file):`, `fix(cmd):`, `test(system):`). Types in use: `feat`, `fix`, `refactor`, `perf`, `test`, `docs`, `build`, `ci`, `chore`. Tests are usually committed separately from the fix they cover, as `test(<scope>): …`.
- Release notes: before a release, `/release-notes [vX.Y.Z]` drafts a section in `CHANGELOG.md` with `git-cliff` (`cliff.toml`) and the merged PRs. The section must be in the tagged commit, because `release.yaml` uses it as the GitHub release notes and fails without it. Don't regenerate the whole file with `git-cliff -o`: that overwrites the edited notes. Mark breaking changes with `!` (`feat(config)!:`) so the version bump is right.
- Versioning: git tags are the only source of the version. Releases are cut by pushing a `v*` tag, which runs GoReleaser (`.goreleaser.yaml`) and injects the tag into `cmd.version` via ldflags; local `task build` uses the latest tag from `git describe --tags --abbrev=0` (leading `v` stripped, `-snapshot` appended when tracked files have uncommitted changes), or `dev-snapshot` outside a git checkout.
