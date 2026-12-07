// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/i18n"
)

func TestSnapshots_WithNotes(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for _, args := range [][]string{{"create", "work"}, {"start", "work"}, {"stop", "work"}} {
		res := r.run(t, "", i18n.English, args...)
		assert.Equal(t, res.code, 0, res.stderr)
	}

	res := r.run(t, "", i18n.English, "snapshot", "create", "work", "clean", "--note", "fresh install, 刚装好")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, "Created snapshot clean.\n")
	res = r.run(t, "", i18n.English, "snapshot", "create", "work", "bare")
	assert.Equal(t, res.code, 0, res.stderr)

	res = r.run(t, "", i18n.English, "snapshot", "ls", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	lines := strings.Split(strings.TrimRight(res.stdout, "\n"), "\n")
	assert.Equal(t, len(lines), 3, res.stdout)
	assert.Assert(t, strings.HasPrefix(lines[0], "NAME") && strings.HasSuffix(lines[0], "NOTE"), lines[0])
	noteAt := strings.Index(lines[0], "NOTE")
	assert.Assert(t, strings.HasPrefix(lines[1], "clean"), lines[1])
	assert.Equal(t, strings.Index(lines[1], "fresh install"), noteAt, "the notes line up:\n%s", res.stdout)
	assert.Assert(t, strings.HasSuffix(lines[2], "-"), "no note: %q", lines[2])

	res = r.run(t, "", i18n.Chinese, "snapshot", "ls", "work")
	assert.Assert(t, strings.Contains(res.stdout, "备注"), res.stdout)

	res = r.run(t, "", i18n.English, "snapshot", "create", "work", "two", "--note", "a\tb")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, "note"), res.stderr)

	// The Snapshot that does not exist is named as one, not as the Machine.
	res = r.run(t, "", i18n.Chinese, "snapshot", "restore", "work", "gone")
	assert.Equal(t, res.code, 1)
	assert.Equal(t, res.stderr, "快照 gone 不存在。\n")
	res = r.run(t, "", i18n.English, "snapshot", "rm", "work", "gone")
	assert.Equal(t, res.stderr, "Snapshot gone does not exist.\n")
}

func TestSnapshots_ANoteAnOlderCagodIgnoresIsWarnedAbout(t *testing.T) {
	t.Parallel()
	f := &fakeCagod{running: true}

	res := runWithCagod(t.Context(), f, i18n.English, "snapshot", "create", "work", "clean", "--note", "fresh")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, "Created snapshot clean.\n")
	assert.Assert(t, strings.Contains(res.stderr, "The note was not saved"), res.stderr)

	res = runWithCagod(t.Context(), f, i18n.English, "snapshot", "create", "work", "clean")
	assert.Equal(t, res.stderr, "", "no note, nothing lost")
}

func TestSnapshots_OfAMachineNeverStartedAreNone(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	res := r.run(t, "", i18n.English, "create", "work")
	assert.Equal(t, res.code, 0, res.stderr)

	res = r.run(t, "", i18n.English, "snapshot", "ls", "work")

	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, strings.Count(res.stdout, "\n"), 1, "the header alone: %q", res.stdout)
}
