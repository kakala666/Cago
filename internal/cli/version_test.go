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

const cagodPIDFile = `C:\Users\me\.cago\cagod.pid`

// runAgainst runs the CLI as cago version cagoVersion, against a running
// cagod that reports version 1.2.3.
func runAgainst(t *testing.T, cagoVersion string, lang i18n.Lang, args ...string) result {
	t.Helper()
	f := &fakeCagod{running: true, machines: []string{"work"}}
	var stdout, stderr bytes.Buffer
	code := cli.Run(t.Context(), cli.Env{
		Args:         args,
		Stdin:        strings.NewReader(""),
		Stdout:       &stdout,
		Stderr:       &stderr,
		Lang:         lang,
		Connect:      f.connect,
		StartCagod:   f.start,
		Version:      cagoVersion,
		CagodPIDFile: cagodPIDFile,
	})
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func TestCagodOfAnotherVersionIsWarnedAbout(t *testing.T) {
	t.Parallel()

	res := runAgainst(t, "1.3.0", i18n.English, "ls")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, strings.Contains(res.stdout, "work"), "the command still ran: %s", res.stdout)
	assert.Assert(t, !strings.Contains(res.stdout, "1.2.3"), "the warning stays out of stdout: %s", res.stdout)
	assert.Assert(t, strings.Contains(res.stderr, "cago 1.3.0 is talking to cagod 1.2.3"), res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, cagodPIDFile), "says how to restart cagod: %s", res.stderr)

	res = runAgainst(t, "1.3.0", i18n.Chinese, "ls")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, "cago 1.3.0 连接的 cagod 版本是 1.2.3"), res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, cagodPIDFile), res.stderr)
}

func TestCagodOfTheSameVersionPrintsNothingExtra(t *testing.T) {
	t.Parallel()

	res := runAgainst(t, "1.2.3", i18n.English, "ls")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stderr, "")
	assert.Assert(t, strings.Contains(res.stdout, "work"), res.stdout)
}
