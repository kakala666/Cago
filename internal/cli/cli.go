// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package cli implements the `cago` command. It talks to cagod only through
// the API client (docs/ARCHITECTURE.md §2); `cago <machine> [command...]` runs
// a command in a Machine (ADR-0011).
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/i18n/reason"
)

// Terminal controls the caller's terminal for interactive commands.
type Terminal interface {
	MakeRaw() (restore func(), err error)
	// Size is the terminal's size, from its output side (on Windows the
	// input's console handle has none).
	Size() (columns, rows uint32, err error)
	// Resized signals, until ctx is done, that the size may have changed.
	Resized(ctx context.Context) <-chan struct{}
}

// Env is everything the CLI needs from its surroundings, so it can be tested
// in-process.
type Env struct {
	Args    []string
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Cwd     string
	Lang    i18n.Lang
	Connect func(ctx context.Context) (cagov1.CagoServiceClient, func(), error)
	// StartCagod starts the Installation's cagod in the background, when
	// Connect finds none running; nil leaves cagod alone.
	StartCagod func(ctx context.Context) (client.Cagod, error)
	// Version is this cago's version. When StartCagod is set, the CLI warns
	// on stderr if the cagod it connects to reports another one.
	Version string
	// CagodPIDFile is where cagod records its process ID; that warning names
	// it, as stopping that process is how to restart cagod.
	CagodPIDFile string
	// Edit opens path in the user's editor and returns when it is closed.
	Edit func(path string) error
	// ReadSecret prompts on the terminal without echo; nil when stdin is not a terminal.
	ReadSecret func(prompt string) (string, error)
	// Terminal is nil when stdin is not a terminal.
	Terminal Terminal
	// Term is the terminal's type ($TERM), passed to an interactive
	// command; empty for cagod's default.
	Term string
	// StdoutTerminal is set when Stdout is a terminal: progress is drawn in
	// place there, and printed as plain lines of the key steps elsewhere.
	StdoutTerminal bool
	// StderrTerminal is set when Stderr is a terminal: the progress of a
	// Machine started to run a command is drawn there.
	StderrTerminal bool
}

// Exit codes besides a command's own.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// usageError marks wrong usage (exit code 2).
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

// Run executes the CLI and returns the process exit code.
func Run(ctx context.Context, env Env) int {
	c := &cmdCtx{ctx: ctx, env: env, p: i18n.New(env.Lang), code: exitOK}
	args := env.Args
	if len(args) > 0 && !isSubcommand(args[0]) && args[0] != "" && args[0][0] != '-' {
		command := args[1:]
		if len(command) > 0 && command[0] == "--" {
			command = command[1:] // a separator, as in `cago run MACHINE -- COMMAND`
		}
		return c.exec(args[0], command)
	}
	root := c.root()
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		if errors.As(err, new(*usageError)) || c.code == exitOK {
			c.printf(env.Stderr, "%s\n", err)
			return exitUsage
		}
	}
	return c.code
}

// Subcommands returns every `cago` subcommand and alias. Each must be a
// reserved Machine name (ADR-0011).
func Subcommands() []string {
	c := &cmdCtx{p: i18n.New(i18n.English)}
	var names []string
	for _, cmd := range c.root().Commands() {
		names = append(names, cmd.Name())
		names = append(names, cmd.Aliases...)
	}
	names = append(names, "help", "completion")
	slices.Sort(names)
	return slices.Compact(names)
}

func isSubcommand(name string) bool {
	return slices.Contains(Subcommands(), name)
}

// cmdCtx carries the state of one CLI invocation.
type cmdCtx struct {
	ctx  context.Context
	env  Env
	p    i18n.Printer
	code int
}

func (c *cmdCtx) root() *cobra.Command {
	root := &cobra.Command{
		Use:           "cago",
		Short:         "Isolated Linux machines for AI coding tools",
		Long:          "cago <machine> [command...] runs a command in a machine; cago <machine> opens a shell.",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetIn(c.env.Stdin)
	root.SetOut(c.env.Stdout)
	root.SetErr(c.env.Stderr)
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &usageError{msg: err.Error()} })
	root.AddCommand(
		c.createCmd(), c.listCmd(), c.startCmd(), c.stopCmd(), c.portsCmd(), c.syncCmd(), c.storageCmd(), c.settingsCmd(), c.setupCmd(), c.deleteCmd(), c.editCmd(),
		c.runCmd(), c.shellCmd(), c.snapshotCmd(), c.identityCmd(), c.secretCmd(),
		c.templateCmd(), c.toolCmd(), c.doctorCmd(), c.versionCmd(),
	)
	return root
}

// args wraps cobra's argument validators so failures are usage errors.
func args(v cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, a []string) error {
		if err := v(cmd, a); err != nil {
			return &usageError{msg: err.Error()}
		}
		return nil
	}
}

// call connects to cagod, runs f and records the outcome. It returns nil so
// cobra does not print the error again.
func (c *cmdCtx) call(subject string, f func(cagov1.CagoServiceClient) error) error {
	cagod, closeConn, err := c.connect()
	if err != nil {
		c.fail(err, subject)
		return nil
	}
	defer closeConn()
	if err := f(cagod); err != nil {
		c.fail(err, subject)
	}
	return nil
}

func (c *cmdCtx) fail(err error, subject string) {
	if status.Code(err) == codes.Unimplemented {
		// The RPC is newer than the cagod.
		c.printf(c.env.Stderr, "%s\n", c.p.T("error.cagod-too-old", c.env.CagodPIDFile))
		c.code = exitError
		return
	}
	c.printf(c.env.Stderr, "%s\n", reason.Describe(c.p, err, subject))
	c.code = exitError
}

func (c *cmdCtx) printf(w io.Writer, format string, a ...any) {
	_, _ = fmt.Fprintf(w, format, a...)
}

func (c *cmdCtx) say(key string, a ...any) {
	c.printf(c.env.Stdout, "%s\n", c.p.T(key, a...))
}
