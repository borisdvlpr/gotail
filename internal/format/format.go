package format

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// BuildRunCmd renders args as a YAML flow sequence with each element
// double-quoted, e.g. ["tailscale", "up", "--advertise-routes=10.0.0.0/24,10.0.1.0/24"].
// Quoting is required: cloud-init parses runcmd entries as YAML, so an unquoted
// element containing a comma (multiple subnets) would be split into separate
// arguments by the YAML parser.
func BuildRunCmd(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		esc := strings.ReplaceAll(a, `\`, `\\`)
		esc = strings.ReplaceAll(esc, `"`, `\"`)
		quoted[i] = `"` + esc + `"`
	}

	return "[" + strings.Join(quoted, ", ") + "]"
}

// listIndent captures the indentation of the first list item in a block.
var listIndent = regexp.MustCompile(`(?m)^( *)-`)

// AddRunCmds returns userData, the content of a cloud-init user-data file, with
// cmds added at the end of its runcmd block, or in a new block if it has none.
// It only inserts lines, so the existing content is kept as is. Files where that
// doesn't give a valid result, such as runcmd: [a, b], are rejected.
func AddRunCmds(userData []byte, cmds [][]string) ([]byte, error) {
	// Parser messages are left out of the errors: they can quote secrets.
	before, err := countRunCmds(userData)
	if err != nil {
		return nil, errors.New("check for YAML syntax errors, repeated keys, or a 'runcmd' that is not a list")
	}

	lines := strings.SplitAfter(string(userData), "\n")
	end, header, indent := len(lines), "\nruncmd:\n", "  "

	start := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "runcmd:") })
	if start >= 0 {
		end, header = blockEnd(lines, start), ""
		if !strings.HasSuffix(lines[end-1], "\n") {
			header = "\n"
		}

		if m := listIndent.FindStringSubmatch(strings.Join(lines[start:end], "")); m != nil {
			indent = m[1]
		}
	}

	var b strings.Builder
	b.WriteString(header)

	for _, c := range cmds {
		b.WriteString(indent)
		b.WriteString("- ")
		b.WriteString(BuildRunCmd(c))
		b.WriteByte('\n')
	}

	added := b.String()

	merged := []byte(strings.Join(slices.Insert(lines, end, added), ""))

	after, err := countRunCmds(merged)
	if err != nil || after != before+len(cmds) {
		return nil, errors.New("cannot add to 'runcmd', write it as a list with one '- ' item per line")
	}

	return merged, nil
}

// blockEnd returns the index of the line after the top-level block that starts
// at lines[start]. Blank lines and unindented comments at its end are left out,
// as they usually belong to the next key.
func blockEnd(lines []string, start int) int {
	end := start + 1
	for i := end; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" || lines[i][0] == '#' {
			continue
		}

		if lines[i][0] != ' ' && lines[i][0] != '-' {
			break
		}

		end = i + 1
	}

	return end
}

// countRunCmds parses userData and returns its number of runcmd entries. It
// fails on repeated top-level keys, so on a second runcmd block too.
func countRunCmds(userData []byte) (int, error) {
	var config struct {
		RunCmd []any `yaml:"runcmd"`
	}

	err := yaml.Unmarshal(userData, &config)

	return len(config.RunCmd), err
}
