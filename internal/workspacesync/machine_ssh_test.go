// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package workspacesync

import (
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
)

// shellMachine runs "remote" commands with a local POSIX shell whose home is
// a temporary directory, counting them.
func shellMachine(t *testing.T, agentFile string) (m *SSHMachine, home string, calls *int) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no POSIX shell")
	}
	home = t.TempDir()
	calls = new(int)
	m = &SSHMachine{
		Agent: agentFile,
		Command: func(remote string) (*exec.Cmd, error) {
			*calls++
			cmd := exec.Command(sh, "-c", remote)
			cmd.Dir = home
			return cmd, nil
		},
	}
	return m, home, calls
}

func writeGzip(t *testing.T, path, content string) {
	t.Helper()
	f, err := os.Create(path)
	assert.NilError(t, err)
	gz := gzip.NewWriter(f)
	_, err = gz.Write([]byte(content))
	assert.NilError(t, err)
	assert.NilError(t, gz.Close())
	assert.NilError(t, f.Close())
}

func TestTheAgentIsInstalledOnlyWhenItDiffers(t *testing.T) {
	agentFile := filepath.Join(t.TempDir(), "mutagen-agent.Linux-x86_64.gz")
	writeGzip(t, agentFile, "agent build 1")

	m, home, calls := shellMachine(t, agentFile)
	assert.NilError(t, m.ensureAgent())
	installed, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(agentPath)))
	assert.NilError(t, err)
	assert.Equal(t, string(installed), "agent build 1")

	// A new connection of a new supervisor finds the same build: only a check.
	again, _, _ := shellMachine(t, agentFile)
	again.Command, *calls = m.Command, 0
	assert.NilError(t, again.ensureAgent())
	assert.Equal(t, *calls, 1, "reinstalled an identical agent")

	// A different build replaces it.
	writeGzip(t, agentFile, "agent build 2")
	newer, _, _ := shellMachine(t, agentFile)
	newer.Command = m.Command
	assert.NilError(t, newer.ensureAgent())
	installed, err = os.ReadFile(filepath.Join(home, filepath.FromSlash(agentPath)))
	assert.NilError(t, err)
	assert.Equal(t, string(installed), "agent build 2")
}

func TestResetEmptiesTheMachinesCopy(t *testing.T) {
	m, home, _ := shellMachine(t, "")
	dir := filepath.ToSlash(filepath.Join(home, "it's", "app"))
	assert.NilError(t, os.MkdirAll(filepath.Join(home, "it's", "app", "old"), 0o755))
	assert.NilError(t, m.reset(t.Context(), dir))
	entries, err := os.ReadDir(filepath.Join(home, "it's", "app"))
	assert.NilError(t, err)
	assert.Equal(t, len(entries), 0)
}
