// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/cli"
	"github.com/kakala666/cago/internal/i18n"
)

// Every command `cago ... --help` lists says what it does, in every command
// group: a subcommand listed bare leaves the user guessing.
func TestHelp_EveryCommandIsDescribed(t *testing.T) {
	t.Parallel()
	groups := [][]string{nil}
	for len(groups) > 0 {
		path := groups[0]
		groups = groups[1:]
		for _, sub := range listedCommands(t, path) {
			name, short, _ := strings.Cut(sub, " ")
			full := strings.Join(append(append([]string{}, path...), name), " ")
			assert.Check(t, strings.TrimSpace(short) != "", "cago %s has no description in `cago %s --help`", full, strings.Join(path, " "))
			if name != "help" && name != "completion" {
				groups = append(groups, append(append([]string{}, path...), name))
			}
		}
	}
}

// listedCommands returns the lines under "Available Commands:" of
// `cago <path> --help`, trimmed: each a command's name and description.
func listedCommands(t *testing.T, path []string) []string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(t.Context(), cli.Env{
		Args:   append(append([]string{}, path...), "--help"),
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
		Lang:   i18n.English,
	})
	assert.Equal(t, code, 0, "cago %s --help: %s", strings.Join(path, " "), stderr.String())
	_, after, ok := strings.Cut(stdout.String(), "Available Commands:\n")
	if !ok {
		return nil
	}
	block, _, _ := strings.Cut(after, "\n\n")
	var out []string
	for line := range strings.SplitSeq(block, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}
