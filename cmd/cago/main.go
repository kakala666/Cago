// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Command cago is Cago's command-line client: `cago <machine> [command...]`
// runs a command in a machine; `cago help` lists the subcommands.
package main

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/term"

	"github.com/kakala666/cago/internal/cli"
	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/platform"
	"github.com/kakala666/cago/internal/version"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx)
	stop()
	os.Exit(code)
}

func run(ctx context.Context) int {
	cwd, _ := os.Getwd()
	hostLanguage := ""
	if h, err := platform.DetectHost(); err == nil {
		hostLanguage = h.Language().String()
	}
	env := cli.Env{
		Args:       os.Args[1:],
		Stdin:      os.Stdin,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Cwd:        cwd,
		Lang:       i18n.Detect(os.Getenv, hostLanguage),
		Connect:    client.Connect,
		StartCagod: startCagod,
		Version:    version.Version,
		Edit:       edit,
	}
	if pe, err := platform.CurrentEnv(); err == nil {
		if configDir, err := platform.ConfigDir(pe); err == nil {
			env.CagodPIDFile = platform.CagodPIDFile(configDir)
		}
	}
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) { //nolint:gosec // file descriptors fit in int
		env.Terminal = terminal{fd: fd}
		env.ReadSecret = func(prompt string) (string, error) {
			_, _ = os.Stderr.WriteString(prompt)
			b, err := term.ReadPassword(fd)
			_, _ = os.Stderr.WriteString("\n")
			return string(b), err
		}
		enableVirtualTerminal()
	}
	if term.IsTerminal(int(os.Stdout.Fd())) { //nolint:gosec // file descriptors fit in int
		env.StdoutTerminal = true
		enableVirtualTerminal()
	}
	if term.IsTerminal(int(os.Stderr.Fd())) { //nolint:gosec // file descriptors fit in int
		env.StderrTerminal = true
		enableVirtualTerminal()
	}
	return cli.Run(ctx, env)
}

// startCagod starts the cagod beside this cago in the background. It inherits
// the environment, CAGO_HOME included, so it serves the same Installation.
func startCagod(context.Context) (cli.Cagod, error) {
	env, err := platform.CurrentEnv()
	if err != nil {
		return cli.Cagod{}, err
	}
	configDir, err := platform.ConfigDir(env)
	if err != nil {
		return cli.Cagod{}, err
	}
	d := cli.Cagod{Log: platform.CagodLog(configDir)}
	exe, err := os.Executable()
	if err != nil {
		return d, err
	}
	// Not the caller's directory, which cagod would otherwise keep in use.
	d.Exited, err = platform.StartDetached(filepath.Join(filepath.Dir(exe), platform.ExeName("cagod")), configDir, d.Log)
	return d, err
}

// edit opens path in $VISUAL or $EDITOR (Notepad on Windows, vi elsewhere).
func edit(path string) error {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
		if runtime.GOOS == "windows" {
			editor = "notepad"
		}
	}
	parts := strings.Fields(editor)
	cmd := exec.Command(parts[0], append(parts[1:], path)...) //nolint:gosec // the user's chosen editor
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

type terminal struct{ fd int }

func (t terminal) MakeRaw() (func(), error) {
	state, err := term.MakeRaw(t.fd)
	if err != nil {
		return nil, err
	}
	return func() { _ = term.Restore(t.fd, state) }, nil
}

func (t terminal) Size() (columns, rows uint32, err error) {
	w, h, err := term.GetSize(t.fd)
	return uint32(w), uint32(h), err //nolint:gosec // terminal sizes are small
}
