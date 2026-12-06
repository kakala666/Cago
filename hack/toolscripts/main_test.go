// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

func TestTheDefaultToolsBecomeScriptsInOrder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	assert.NilError(t, write(dir))

	entries, err := os.ReadDir(dir)
	assert.NilError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.DeepEqual(t, names, []string{
		"01-build-tools.sh", "02-cjk-fonts.sh", "03-curl.sh", "04-git.sh",
		"05-jq.sh", "06-node.sh", "07-ripgrep.sh", "08-unzip.sh",
	})

	node, err := os.ReadFile(filepath.Join(dir, "06-node.sh"))
	assert.NilError(t, err)
	// The very script a Machine would run, at the default version.
	assert.Assert(t, strings.HasPrefix(string(node), "#!/bin/bash\nexport VERSION='24'\n"), string(node))
	assert.Assert(t, strings.Contains(string(node), "nodejs.org"))
}
