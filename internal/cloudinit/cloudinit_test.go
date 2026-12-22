package cloudinit

import (
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type BuildRunCmdTestCase struct {
	id       string
	input    []string
	expected string
}

func TestBuildRunCmd(t *testing.T) {
	testCases := []BuildRunCmdTestCase{
		{
			id:       "typical_command",
			input:    []string{"tailscale", "up", "--ssh"},
			expected: `["tailscale", "up", "--ssh"]`,
		},
		{
			id:       "single_element",
			input:    []string{"sh"},
			expected: `["sh"]`,
		},
		{
			id:       "comma_in_value_preserved",
			input:    []string{"--advertise-routes=192.168.1.0/24,10.0.0.0/16"},
			expected: `["--advertise-routes=192.168.1.0/24,10.0.0.0/16"]`,
		},
		{
			id:       "embedded_double_quote_escaped",
			input:    []string{`say "hi"`},
			expected: `["say \"hi\""]`,
		},
		{
			id:       "embedded_backslash_escaped",
			input:    []string{`path\to\thing`},
			expected: `["path\\to\\thing"]`,
		},
		{
			id:       "backslash_and_quote_escaped",
			input:    []string{`weird\"mix`},
			expected: `["weird\\\"mix"]`,
		},
		{
			id:       "empty_string_element",
			input:    []string{""},
			expected: `[""]`,
		},
		{
			id:       "empty_slice",
			input:    []string{},
			expected: `[]`,
		},
		{
			id:       "nil_slice",
			input:    nil,
			expected: `[]`,
		},
	}

	for _, tc := range testCases {
		output := buildRunCmd(tc.input)

		if output != tc.expected {
			t.Errorf("%v: buildRunCmd(%q) = %q, expected %q", tc.id, tc.input, output, tc.expected)
		}
	}
}

// TestBuildRunCmd_RoundTrip asserts the real contract: the output is a valid
// YAML flow sequence that parses back to the exact input args. This is what
// protects against the comma-splitting bug and catches any escaping error,
// independent of the exact spacing/quoting style.
func TestBuildRunCmd_RoundTrip(t *testing.T) {
	inputs := [][]string{
		{"tailscale", "up", "--ssh", "--advertise-routes=192.168.1.0/24,10.0.0.0/16", "--authkey=tskey-abcd1234"},
		{"sh", "-c", "curl -fsSL https://tailscale.com/install.sh | sh"},
		{"sh", "-c", "echo 'net.ipv4.ip_forward = 1' | sudo tee -a /etc/sysctl.d/99-tailscale.conf"},
		{`arg with "quotes"`, `arg\with\backslashes`, "value,with,commas"},
	}

	for i, args := range inputs {
		out := buildRunCmd(args)

		var parsed []string
		if err := yaml.Unmarshal([]byte(out), &parsed); err != nil {
			t.Errorf("case %d: output %q is not valid YAML: %v", i, out, err)
			continue
		}

		if !reflect.DeepEqual(parsed, args) {
			t.Errorf("case %d: round-trip mismatch\n  input:  %q\n  output: %s\n  parsed: %q", i, args, out, parsed)
		}
	}
}

type AddRunCmdsTestCase struct {
	id       string
	userData string
	expected string
	existing []any // commands expected before the new ones
}

func TestAddRunCmds(t *testing.T) {
	cmds := [][]string{{"sh", "-c", "a | b"}, {"tailscale", "up", "--advertise-tags=tag:a,tag:b"}}
	added := []any{
		[]any{"sh", "-c", "a | b"},
		[]any{"tailscale", "up", "--advertise-tags=tag:a,tag:b"},
	}

	unindented := "- [\"sh\", \"-c\", \"a | b\"]\n- [\"tailscale\", \"up\", \"--advertise-tags=tag:a,tag:b\"]\n"
	indented := "  - [\"sh\", \"-c\", \"a | b\"]\n  - [\"tailscale\", \"up\", \"--advertise-tags=tag:a,tag:b\"]\n"

	testCases := []AddRunCmdsTestCase{
		{
			id:       "empty_file",
			userData: "",
			expected: "\nruncmd:\n" + indented,
		},
		{
			id:       "comments_only",
			userData: "#cloud-config\n#runcmd:\n#  - ls\n",
			expected: "#cloud-config\n#runcmd:\n#  - ls\n\nruncmd:\n" + indented,
		},
		{
			id:       "comments_only_no_trailing_newline",
			userData: "#cloud-config",
			expected: "#cloud-config\nruncmd:\n" + indented,
		},
		{
			id:       "null_document",
			userData: "#cloud-config\n---\n",
			expected: "#cloud-config\n---\n\nruncmd:\n" + indented,
		},
		{
			id:       "no_runcmd",
			userData: "#cloud-config\nhostname: pi\n",
			expected: "#cloud-config\nhostname: pi\n\nruncmd:\n" + indented,
		},
		{
			id:       "nested_runcmd_ignored",
			userData: "other:\n  runcmd:\n    - ls\n",
			expected: "other:\n  runcmd:\n    - ls\n\nruncmd:\n" + indented,
		},
		{
			id:       "indented_items",
			userData: "#cloud-config\nruncmd:\n  - ls\n  - [echo, hi]\n",
			expected: "#cloud-config\nruncmd:\n  - ls\n  - [echo, hi]\n" + indented,
			existing: []any{"ls", []any{"echo", "hi"}},
		},
		{
			id:       "unindented_items",
			userData: "runcmd:\n- ls\n- [echo, hi]\nhostname: pi\n",
			expected: "runcmd:\n- ls\n- [echo, hi]\n" + unindented + "hostname: pi\n",
			existing: []any{"ls", []any{"echo", "hi"}},
		},
		{
			id:       "middle_of_file",
			userData: "a:   1\n\nruncmd: # mine\n  - ls  # list\n\n  - pwd\n  # - reboot\n\n\n# the hostname\nhostname:   pi\n\n",
			expected: "a:   1\n\nruncmd: # mine\n  - ls  # list\n\n  - pwd\n  # - reboot\n" + indented + "\n\n# the hostname\nhostname:   pi\n\n",
			existing: []any{"ls", "pwd"},
		},
		{
			id:       "last_no_trailing_newline",
			userData: "hostname: pi\nruncmd:\n  - ls",
			expected: "hostname: pi\nruncmd:\n  - ls\n" + indented,
			existing: []any{"ls"},
		},
		{
			id:       "last_trailing_blank_lines_and_comment",
			userData: "runcmd:\n  - ls\n\n# end\n",
			expected: "runcmd:\n  - ls\n" + indented + "\n# end\n",
			existing: []any{"ls"},
		},
		{
			id:       "literal_scalar_with_hash_line",
			userData: "runcmd:\n  - |\n    echo hi\n\n    # not a comment\n\nhostname: pi\n",
			expected: "runcmd:\n  - |\n    echo hi\n\n    # not a comment\n" + indented + "\nhostname: pi\n",
			existing: []any{"echo hi\n\n# not a comment\n"},
		},
		{
			id:       "literal_scalar_no_trailing_newline",
			userData: "runcmd:\n- |\n  echo hi\n  # not a comment",
			expected: "runcmd:\n- |\n  echo hi\n  # not a comment\n" + unindented,
			existing: []any{"echo hi\n# not a comment\n"},
		},
		{
			id:       "empty_value",
			userData: "runcmd:\n\nhostname: pi\n",
			expected: "runcmd:\n" + indented + "\nhostname: pi\n",
		},
		{
			id:       "empty_value_no_trailing_newline",
			userData: "runcmd:",
			expected: "runcmd:\n" + indented,
		},
		{
			id:       "empty_value_commented_items",
			userData: "runcmd:\n  # - ls\n#  - pwd\nhostname: pi\n",
			expected: "runcmd:\n  # - ls\n" + indented + "#  - pwd\nhostname: pi\n",
		},
		{
			id:       "crlf",
			userData: "#cloud-config\r\nruncmd:\r\n  - ls\r\n  - |\r\n    a\r\n    b\r\n\r\n# c\r\nhostname: pi\r\n",
			expected: "#cloud-config\r\nruncmd:\r\n  - ls\r\n  - |\r\n    a\r\n    b\r\n" + indented + "\r\n# c\r\nhostname: pi\r\n",
			existing: []any{"ls", "a\nb\n"},
		},
	}

	for _, tc := range testCases {
		output, err := AddRunCmds([]byte(tc.userData), cmds)
		if err != nil {
			t.Errorf("%v: AddRunCmds() returned error %v, expected no error", tc.id, err)
			continue
		}

		if string(output) != tc.expected {
			t.Errorf("%v: AddRunCmds() returned\n%s\nexpected\n%s", tc.id, output, tc.expected)
		}

		// Decoding into a map fails on duplicate keys, so this also asserts
		// that there is a single runcmd block.
		var parsed map[string]any
		if err := yaml.Unmarshal(output, &parsed); err != nil {
			t.Errorf("%v: AddRunCmds() returned invalid YAML: %v\n%s", tc.id, err, output)
			continue
		}

		if want := append(tc.existing, added...); !reflect.DeepEqual(parsed["runcmd"], want) {
			t.Errorf("%v: AddRunCmds() result has commands %v, expected %v", tc.id, parsed["runcmd"], want)
		}
	}
}

type AddRunCmdsFailTestCase struct {
	id            string
	userData      string
	expectedError string
}

func TestAddRunCmds_Fail(t *testing.T) {
	testCases := []AddRunCmdsFailTestCase{
		{
			id:            "invalid_yaml",
			userData:      "runcmd: [s3cret\n",
			expectedError: "check for YAML syntax errors, repeated keys",
		},
		{
			// The YAML parser quotes the unknown alias in its own message.
			id:            "invalid_yaml_unquoted_secret",
			userData:      "password: *s3cret\n",
			expectedError: "check for YAML syntax errors, repeated keys",
		},
		{
			id:            "root_is_scalar",
			userData:      "s3cret\n",
			expectedError: "check for YAML syntax errors, repeated keys",
		},
		{
			id:            "root_is_flow_mapping",
			userData:      "{password: s3cret}\n",
			expectedError: "cannot add to 'runcmd'",
		},
		{
			id:            "runcmd_is_string",
			userData:      "runcmd: s3cret\n",
			expectedError: "check for YAML syntax errors, repeated keys",
		},
		{
			id:            "runcmd_is_map",
			userData:      "runcmd:\n  a: s3cret\n",
			expectedError: "check for YAML syntax errors, repeated keys",
		},
		{
			id:            "runcmd_is_alias",
			userData:      "bootcmd: &s3cret\n  - ls\nruncmd: *s3cret\n",
			expectedError: "cannot add to 'runcmd'",
		},
		{
			id:            "several_runcmd_blocks",
			userData:      "runcmd:\n  - s3cret\n\nruncmd:\n  - ls\n",
			expectedError: "check for YAML syntax errors, repeated keys",
		},
		{
			id:            "several_documents",
			userData:      "runcmd:\n  - s3cret\n---\na: 1\n",
			expectedError: "cannot add to 'runcmd'",
		},
		{
			id:            "indented_root",
			userData:      "  a: s3cret\n  b: 1\n",
			expectedError: "cannot add to 'runcmd'",
		},
		{
			id:            "flow_list",
			userData:      "runcmd: [s3cret]\nhostname: pi\n",
			expectedError: "cannot add to 'runcmd'",
		},
		{
			id:            "flow_list_multi_line",
			userData:      "runcmd: [\n  s3cret,\n]\n",
			expectedError: "cannot add to 'runcmd'",
		},
		{
			id:            "explicit_null",
			userData:      "runcmd: ~\npassword: s3cret\n",
			expectedError: "cannot add to 'runcmd'",
		},
		{
			id:            "quoted_key",
			userData:      "\"runcmd\":\n  - s3cret\n",
			expectedError: "cannot add to 'runcmd'",
		},
	}

	for _, tc := range testCases {
		output, err := AddRunCmds([]byte(tc.userData), [][]string{{"new"}})

		if err == nil || !strings.Contains(err.Error(), tc.expectedError) {
			t.Errorf("%v: AddRunCmds() returned error %v, expected error containing %q", tc.id, err, tc.expectedError)
		}

		if err != nil && strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%v: AddRunCmds() returned error %q, expected no file contents in it", tc.id, err)
		}

		if output != nil {
			t.Errorf("%v: AddRunCmds() returned output %q, expected none", tc.id, output)
		}
	}
}
