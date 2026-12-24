# Test style reference

Shortened excerpts from this repo's tests. Copy their shape, not their content.

## Table-driven test with `StatusError`

From `internal/input/validation_test.go` and `internal/config/config_test.go`.

```go
type ValidateSubnetsTestCase struct {
	id            string
	subnet        string
	expectedError error
}

func TestValidateSubnets(t *testing.T) {
	testCases := []ValidateSubnetsTestCase{
		{
			id:            "single_ipv4_valid",
			subnet:        "192.168.1.0/24",
			expectedError: nil,
		},
		{
			id:            "ipv4_host_bits_set",
			subnet:        "192.168.1.1/24",
			expectedError: ierror.StatusError{Status: "192.168.1.1/24: host bits set, expected 192.168.1.0/24", StatusCode: 1},
		},
	}

	for _, tc := range testCases {
		_, err := ValidateSubnets(tc.subnet)
		if !errors.Is(err, tc.expectedError) {
			t.Errorf("%v: ValidateSubnets() error = %q, wantErr %q", tc.id, err, tc.expectedError)
		}
	}
}
```

When the function returns only an error, some tests write the check out in three branches (`config_test.go`):

```go
if tc.expectedError == nil && err != nil {
	t.Errorf("%v: Validate() returned error %v, expected no error", tc.id, err)
}

if tc.expectedError != nil && err == nil {
	t.Errorf("%v: Validate() returned no error, expected error containing %q", tc.id, tc.expectedError)
}

if tc.expectedError != nil && err != nil && !errors.Is(err, tc.expectedError) {
	t.Errorf("%v: Validate() returned error %q, expected %q", tc.id, err, tc.expectedError)
}
```

When only the exit code matters (`cmd/setup_test.go`):

```go
var statusErr ierror.StatusError
if !errors.As(err, &statusErr) {
	t.Errorf("%v: Execute() returned %v (%T), expected ierror.StatusError", tc.id, err, err)
	continue
}
```

## Mock that overrides one filesystem method

From `internal/file/file_test.go`. Embed the interface, override one method, and give the type a short doc comment.

```go
// MockUnreadableDirFs wraps an afero.Fs so that opening the unreadable
// directory fails with a permission error, simulating a mounted volume the
// current user is not allowed to list.
type MockUnreadableDirFs struct {
	afero.Fs
	unreadable string
}

func (m MockUnreadableDirFs) Open(name string) (afero.File, error) {
	if name == m.unreadable {
		return nil, &os.PathError{Op: "open", Path: name, Err: os.ErrPermission}
	}
	return m.Fs.Open(name)
}
```

## Testing OS-dependent logic through a seam

From `internal/system/system_unix_test.go`. The code under test takes a struct of functions (`rootEnv`), and the test passes fakes that record calls. Nothing real runs.

```go
env := rootEnv{
	geteuid: func() int { return tc.euid },
	lookPath: func(file string) (string, error) {
		if tc.lookPathErr != nil {
			return "", tc.lookPathErr
		}
		return "/usr/bin/" + file, nil
	},
	execve: func(argv0 string, argv []string, envv []string) error {
		execCalled = true
		gotArgv0, gotArgv, gotEnv = argv0, argv, envv
		return tc.execErr
	},
	// ...
}

err := checkRootWithEnv(env)
```

## Command test in `cmd/`

From `cmd/setup_test.go`. Build the command through its factory with an in-memory filesystem and the shared mocks.

```go
func TestSetup_SubnetsNormalized(t *testing.T) {
	mockFS := afero.NewMemMapFs()

	configFile := "/tmp/config.yaml"
	_ = afero.WriteFile(mockFS, configFile, []byte("exit_node: n\nsubnet_router: y\nsubnets: \"192.168.1.0/24, 10.0.0.0/16\"\nhostname: raspberrypi\nauth_key: tskey_1234"), 0644)

	userDataPath := "/mnt/sdcard/user-data"
	_ = mockFS.MkdirAll("/mnt/sdcard", 0755)
	_ = afero.WriteFile(mockFS, userDataPath, []byte("# cloud-config\n"), 0644)

	setupDeps := SetupCommand{
		Fsys:        mockFS,
		RootChecker: MockRootChecker{ShouldError: false},
		SystemSearcher: &file.SystemSearcher{
			Fsys:     mockFS,
			Searcher: &MockSearcher{},
		},
	}

	setupCmd := NewSetupCmd(setupDeps)

	var buf bytes.Buffer
	setupCmd.SetOut(&buf)
	setupCmd.SetErr(&buf)
	setupCmd.SetArgs([]string{"--file", configFile})

	if err := setupCmd.Execute(); err != nil {
		t.Fatalf("Expected success, but got error: %v", err)
	}
	// ...read user-data back with afero.ReadFile and assert on its content
}
```

To check which stream output goes to, don't call `SetOut`/`SetErr`. Wrap the call in `captureOutput(t, func() { err = cmd.Execute() })` instead, which returns `(stdout, stderr)`.

## Feeding input to prompts

From `internal/input/input_test.go`. `PromptUser` takes a `*bufio.Reader`, so give it an in-memory one.

```go
for _, tc := range testCases {
	reader := bufio.NewReader(strings.NewReader(tc.input))

	answer, err := PromptUser(reader, tc.id, tc.allowedInputs)
	// ...
}
```

For a command, pass the answers with `SetIn`, one per line (`TestSetup_Interactive` in `cmd/setup_test.go`):

```go
setupCmd.SetIn(strings.NewReader("n\nn\nraspberrypi\n\ntskey_1234\n"))
```
