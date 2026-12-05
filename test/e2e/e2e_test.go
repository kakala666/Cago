// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build e2e

// Package e2e runs the built binaries against a real VM: cagod, the CLI and
// cago-supervisor with Lima and QEMU. It runs in CI only. Build first with
// `go run ./hack/build`. Set CAGO_E2E_HOME to a short, fixed directory: Lima's
// sockets must fit in 108 characters, and the downloaded image is cached in
// its images/ subdirectory, so a fixed directory downloads it only once.
package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"
)

type harness struct {
	t       *testing.T
	bin     string
	env     []string
	dataDir string
}

func (h harness) exe(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(h.bin, name)
}

// cago runs the CLI and returns stdout, stderr and the exit code.
func (h harness) cago(ctx context.Context, stdin string, args ...string) (string, string, int) {
	h.t.Helper()
	cmd := exec.CommandContext(ctx, h.exe("cago"), args...)
	cmd.Env = h.env
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else {
		assert.NilError(h.t, err)
	}
	h.t.Logf("cago %s -> %d\nstdout: %s\nstderr: %s", strings.Join(args, " "), code, stdout.String(), stderr.String())
	return stdout.String(), stderr.String(), code
}

func (h harness) mustCago(ctx context.Context, stdin string, args ...string) string {
	h.t.Helper()
	out, _, code := h.cago(ctx, stdin, args...)
	assert.Equal(h.t, code, 0, "cago %s", strings.Join(args, " "))
	return out
}

func start(t *testing.T) harness {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	assert.NilError(t, err)
	dataDir := os.Getenv("CAGO_E2E_HOME")
	if dataDir == "" {
		dataDir = t.TempDir()
	}
	h := harness{
		t:       t,
		bin:     filepath.Join(root, "_output", "bin"),
		env:     append(os.Environ(), "CAGO_HOME="+dataDir, "CAGO_LANG=en"),
		dataDir: dataDir,
	}
	logPath := filepath.Join(dataDir, "cagod.log")
	assert.NilError(t, os.MkdirAll(dataDir, 0o700))
	logFile, err := os.Create(logPath)
	assert.NilError(t, err)
	cagod := exec.Command(h.exe("cagod"))
	cagod.Env = h.env
	cagod.Stdout, cagod.Stderr = logFile, logFile
	assert.NilError(t, cagod.Start())
	t.Cleanup(func() {
		_ = cagod.Process.Kill()
		_ = cagod.Wait()
		logFile.Close()
		if t.Failed() {
			dumpLogs(t, dataDir)
		}
	})

	deadline := time.Now().Add(30 * time.Second)
	for {
		_, _, code := h.cago(t.Context(), "", "version")
		if code == 0 {
			return h
		}
		assert.Assert(t, time.Now().Before(deadline), "cagod did not come up")
		time.Sleep(500 * time.Millisecond)
	}
}

// dumpLogs prints cagod's log and every Lima instance log after a failure.
func dumpLogs(t *testing.T, dataDir string) {
	_ = filepath.WalkDir(dataDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".log") {
			return nil
		}
		limit := 6 * 1024
		if strings.HasPrefix(filepath.Base(path), "serial") {
			limit = 2 * 1024 // the console logs are long and rarely the cause
		}
		data, _ := os.ReadFile(path)
		if len(data) > limit {
			data = data[len(data)-limit:]
		}
		t.Logf("==> %s <==\n%s", path, data)
		return nil
	})
}

func TestMachineLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Minute)
	defer cancel()
	h := start(t)

	h.mustCago(ctx, "", "create", "e2e")
	t.Cleanup(func() { h.cago(context.Background(), "", "rm", "e2e") })

	out := h.mustCago(ctx, "", "e2e", "uname", "-s")
	assert.Equal(t, strings.TrimSpace(out), "Linux", "the first command starts the machine")

	_, _, code := h.cago(ctx, "", "e2e", "sh", "-c", "exit 3")
	assert.Equal(t, code, 3, "the command's exit code is passed through")

	out = h.mustCago(ctx, "", "e2e", "whoami")
	assert.Equal(t, strings.TrimSpace(out), "cago", "ADR-0009")

	h.mustCago(ctx, "it's a $ecret\n", "secret", "set", "e2e", "E2E_TOKEN")
	h.mustCago(ctx, "", "stop", "e2e")
	out = h.mustCago(ctx, "", "e2e", "printenv", "E2E_TOKEN")
	assert.Equal(t, strings.TrimSpace(out), "it's a $ecret", "secrets are injected on start")

	h.mustCago(ctx, "", "stop", "e2e")
	h.mustCago(ctx, "", "rm", "e2e")
	out = h.mustCago(ctx, "", "ls")
	assert.Assert(t, !strings.Contains(out, "e2e"), out)
}
