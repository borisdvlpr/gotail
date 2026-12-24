---
name: write-tests
description: Generate Go tests for a newly added source file, following this repo's existing test conventions.
argument-hint: <path/to/file.go | file name>
disable-model-invocation: true
---

# Write tests for: $ARGUMENTS

The target is a Go source file: its functions, methods and types. Code examples for every convention below are in [reference.md](reference.md).

## 1. Find and read the target

- If `$ARGUMENTS` is a path, use it. If it's a bare name, find it with `git ls-files '*<name>*.go'`. If it's empty, matches nothing, or matches several files, ask me.
- Read the whole file, the other files in its package (for the types and interfaces it uses), and any existing `_test.go` there. Add to an existing test file rather than duplicating its mocks or helpers.
- Note any `//go:build` line.

## 2. Decide what to test

- Behaviour of every exported function and method, plus unexported functions that hold real logic (e.g. seams like `checkRootWithEnv`).
- Edge cases (empty input, boundaries, whitespace, nil) and every error path, including the exact `StatusError` status and exit code.
- Skip trivial getters, constructors that only assign fields, and thin wrappers that only pass real OS functions into a seam.
- If the code calls the OS directly (`exec`, `syscall`, `os.Geteuid`, the real filesystem, stdin) with no seam to test through, don't work around it with globals. Stop, tell me, and propose a seam like `checkRootWithEnv`.

## 3. Write the tests

- **Location:** `<source>_test.go` next to the source, in the same package (no `_test` package suffix), with the same `//go:build` line as the source.
- **Names:** `Test<Func>` (e.g. `TestValidateTags`). For commands in `cmd/`: `Test<Cmd>_<Behaviour>` or `Test<Cmd>_Fail_<Cause>`.
- **Table-driven:** declare a `<Func>TestCase` struct above the test with `id` as its first field, then `testCases := []<Func>TestCase{...}` and `for _, tc := range testCases`. Make each `id` a descriptive snake_case name.
- **Failures:** use `t.Errorf("%v: Func() returned X, expected Y", tc.id, ...)`, and `t.Fatalf` only when the test cannot continue: fixture setup fails, or a command that must succeed returns an error. Use `t.Run(tc.id, ...)` only if the test file you're adding to already does.
- **Assertions:** standard library only, no testify. Check errors with `errors.Is(err, tc.expectedError)` against `ierror.StatusError{Status: ..., StatusCode: ...}`, using the three-branch nil/non-nil pattern. Use `errors.As` when only the code matters. Compare slices with `slices.Equal` or `reflect.DeepEqual`.
- **Fixtures:** `afero.NewMemMapFs()` plus `afero.WriteFile`. No `testdata/`, no real disk, no `t.TempDir`. Build paths with `filepath.Join`/`filepath.FromSlash`, since CI also runs tests on Windows.
- **Mocks:** small `Mock<Thing>` types in the test file, either implementing the interface or embedding `afero.Fs`/`afero.File` to override one method. Reuse existing ones: `MockRootChecker`, `MockSearcher`, `MockFailingWriteFs` and `captureOutput` in `cmd`, and `MockUnreadableDirFs` in `internal/file`.
- **Never** use `t.Parallel()` (tests swap `os.Stdout`/`os.Stderr`), and never require root, `sudo`, network access or a terminal.

## 4. Run and fix

1. Run `go test ./<pkg> -run '<NewTestNames>' -v` and fix any failures **in the tests**.
2. If a failure shows a real bug in the source, don't change the source. Stop and tell me the input, the expected result and the actual result.
3. Run `task test`, `gofmt -d ./` (it must print nothing) and `go vet ./...`.
4. For a build-tagged file this machine can't run, run `GOOS=<os> go vet ./<pkg>` and `GOOS=<os> go test -c -o /dev/null ./<pkg>`, and say the tests will only actually run in CI.

## 5. Report

Don't commit anything. Report:
- the test file
- the cases, grouped into behaviour, edge cases and errors
- the commands run and their results
- anything skipped, and why
- any suspected source bug

Then suggest a commit message in the repo's style: `test(<pkg>): <what is verified>`.
