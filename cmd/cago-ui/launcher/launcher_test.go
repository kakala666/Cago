// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package launcher_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"gotest.tools/v3/assert"
)

// launcher is cago-ui as the Linux release package has it: the launcher
// script, with a stand-in for the real program (cago-ui-bin) beside it, and
// a stand-in ldd that reports lddOutput.
type launcher struct {
	dir string
	env []string
}

func newLauncher(t *testing.T, lddOutput string, lddExit int) launcher {
	t.Helper()
	dir := t.TempDir()
	script, err := os.ReadFile("cago-ui.sh")
	assert.NilError(t, err)
	writeExecutable(t, filepath.Join(dir, "cago-ui"), script)
	writeExecutable(t, filepath.Join(dir, "cago-ui-bin"), []byte("#!/bin/sh\necho \"ran with: $*\"\nexit 7\n"))

	tools := filepath.Join(dir, "tools")
	assert.NilError(t, os.Mkdir(tools, 0o755))
	ldd := "#!/bin/sh\ncat <<'EOF'\n" + lddOutput + "EOF\nexit " + strconv.Itoa(lddExit) + "\n"
	writeExecutable(t, filepath.Join(tools, "ldd"), []byte(ldd))
	return launcher{dir: dir, env: []string{"PATH=" + tools + string(os.PathListSeparator) + os.Getenv("PATH")}}
}

// writeExecutable writes an executable that the test then runs. It holds
// syscall.ForkLock while the file is open for writing: a child that another
// parallel test forks in that time inherits the descriptor until it execs,
// and running the file meanwhile fails with ETXTBSY (golang.org/issue/22315).
func writeExecutable(t *testing.T, path string, content []byte) {
	t.Helper()
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	assert.NilError(t, os.WriteFile(path, content, 0o755)) //nolint:gosec // an executable
}

// run runs the launcher with args and the extra environment.
func (l launcher) run(t *testing.T, env []string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	cmd := exec.Command(filepath.Join(l.dir, "cago-ui"), args...) //nolint:gosec // the test's own script
	cmd.Env = append(append([]string{}, l.env...), env...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		code = exit.ExitCode()
	} else {
		assert.NilError(t, err)
	}
	return code, out.String(), errOut.String()
}

const lddAllFound = "\tlinux-vdso.so.1 (0x00007ffc)\n" +
	"\tlibgtk-4.so.1 => /lib/x86_64-linux-gnu/libgtk-4.so.1 (0x00007f00)\n" +
	"\tlibwebkitgtk-6.0.so.4 => /lib/x86_64-linux-gnu/libwebkitgtk-6.0.so.4 (0x00007f01)\n"

const lddWebKitMissing = "\tlinux-vdso.so.1 (0x00007ffc)\n" +
	"\tlibgtk-4.so.1 => /lib/x86_64-linux-gnu/libgtk-4.so.1 (0x00007f00)\n" +
	"\tlibwebkitgtk-6.0.so.4 => not found\n" +
	"\tlibjavascriptcoregtk-6.0.so.1 => not found\n"

func TestTheLauncherRunsCagoUIWhenItsLibrariesAreInstalled(t *testing.T) {
	t.Parallel()
	l := newLauncher(t, lddAllFound, 0)

	code, stdout, stderr := l.run(t, nil, "-version", "two words")

	assert.Equal(t, code, 7)
	assert.Equal(t, stdout, "ran with: -version two words\n")
	assert.Equal(t, stderr, "")
}

func TestTheLauncherNamesTheMissingLibrariesAndHowToInstallThem(t *testing.T) {
	t.Parallel()
	l := newLauncher(t, lddWebKitMissing, 0)

	code, stdout, stderr := l.run(t, []string{"CAGO_LANG=", "LC_ALL=", "LANG=en_US.UTF-8"})

	assert.Equal(t, code, 1)
	assert.Equal(t, stdout, "", "cago-ui-bin must not run")
	assert.Equal(t, stderr, `cago-ui needs GTK 4 and WebKitGTK 6.0 (Debian 12, Ubuntu 24.04 or newer). These libraries are missing:
  libwebkitgtk-6.0.so.4
  libjavascriptcoregtk-6.0.so.1
Install them:
  Debian, Ubuntu: sudo apt install libgtk-4-1 libwebkitgtk-6.0-4
  Fedora: sudo dnf install gtk4 webkitgtk6.0
  Arch Linux: sudo pacman -S gtk4 webkitgtk-6.0
  openSUSE: sudo zypper install libgtk-4-1 libwebkitgtk-6_0-4
`)
}

func TestTheLauncherSpeaksChineseLikeTheCommandLine(t *testing.T) {
	t.Parallel()
	l := newLauncher(t, lddWebKitMissing, 0)

	for _, env := range [][]string{
		{"CAGO_LANG=zh", "LC_ALL=", "LANG=en_US.UTF-8"},
		{"CAGO_LANG=", "LC_ALL=zh_CN.UTF-8", "LANG=en_US.UTF-8"},
		{"CAGO_LANG=", "LC_ALL=", "LANG=zh_CN.UTF-8"},
	} {
		code, _, stderr := l.run(t, env)

		assert.Equal(t, code, 1)
		assert.Assert(t, strings.HasPrefix(stderr, "cago-ui 需要 GTK 4 和 WebKitGTK 6.0"), "%v: %s", env, stderr)
		assert.Assert(t, strings.Contains(stderr, "  libwebkitgtk-6.0.so.4\n"), "%v: %s", env, stderr)
		assert.Assert(t, strings.Contains(stderr, "  Debian, Ubuntu：sudo apt install libgtk-4-1 libwebkitgtk-6.0-4\n"), "%v: %s", env, stderr)
	}

	code, _, stderr := l.run(t, []string{"CAGO_LANG=en", "LC_ALL=zh_CN.UTF-8"})
	assert.Equal(t, code, 1)
	assert.Assert(t, strings.HasPrefix(stderr, "cago-ui needs"), stderr)
}

// When ldd cannot tell (it fails, e.g. on a libc whose ldd works
// differently), the launcher does not stand in the way.
func TestTheLauncherRunsCagoUIWhenLddFails(t *testing.T) {
	t.Parallel()
	l := newLauncher(t, "\tnot a dynamic executable\n", 1)

	code, stdout, _ := l.run(t, nil)

	assert.Equal(t, code, 7)
	assert.Equal(t, stdout, "ran with: \n")
}
