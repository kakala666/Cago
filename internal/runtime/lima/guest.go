// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"al.essio.dev/pkg/shellescape"
	"github.com/lima-vm/lima/v2/pkg/limatype"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/sshagent"
)

// secretsFile is where Secret values live inside a running Machine: /run is
// a tmpfs, so they vanish when the Machine stops. Only the cago user can read it.
const secretsFile = "/run/cago/secrets.env"

// statusFromLima maps a Lima instance status. Anything but running or
// stopped (broken, half-installed, unknown) is reported as broken rather than
// silently treated as stopped.
func statusFromLima(s limatype.Status) app.Status {
	switch s {
	case limatype.StatusRunning:
		return app.StatusRunning
	case limatype.StatusStopped:
		return app.StatusStopped
	default:
		return app.StatusBroken
	}
}

// agentConfig is what the supervisor needs to serve the Identity's SSH
// configuration as the Machine's ssh-agent: key file paths, never keys.
func agentConfig(c domain.SSHConfig) sshagent.Config {
	cfg := sshagent.Config{HostAgent: c.HostAgent}
	for _, k := range c.Keys {
		cfg.Keys = append(cfg.Keys, k.String())
	}
	return cfg
}

// hasAgent reports whether cfg gives the Machine an ssh-agent.
func hasAgent(cfg sshagent.Config) bool {
	return cfg.HostAgent || len(cfg.Keys) > 0
}

// within runs f with a context that ends after d, and returns once f does or,
// if f ignores its context, once d has passed (context.DeadlineExceeded);
// f then keeps running in the background.
func within(ctx context.Context, d time.Duration, f func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- f(ctx) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// startable reports whether a VM that is not running may be started. A
// broken one may not: its processes are in an unknown state, and Lima's own
// complaint ("seems running") would hide the reason, which is returned instead.
func startable(inst *limatype.Instance) error {
	if inst.Status != limatype.StatusBroken {
		return nil
	}
	return fmt.Errorf("machine %s is in a broken state: %w", inst.Name, errors.Join(inst.Errors...))
}

// wireCommand encodes script for ssh's command line. On Windows the ssh
// client re-parses its command line, and Cygwin/MSYS clients treat single
// quotes as quoting too, so a script with quotes arrives mangled. The script
// travels as base64 instead; with IFS empty and globbing off, the command
// substitution is one field, which eval runs after restoring both.
func wireCommand(script string) string {
	payload := base64.StdEncoding.EncodeToString([]byte("unset IFS;set +f;" + script))
	return "set -f;IFS=;eval $(echo " + payload + "|base64 -d)"
}

// remoteScript is the shell command run over SSH: change to workdir (or ~),
// export the Secrets, then exec a login shell, either interactive or running
// command. Every argument is quoted, then the command line is quoted again for -c.
func remoteScript(workdir domain.GuestPath, command []string) string {
	script := "cd " + shellescape.Quote(workdir.String()) + " || cd ~; " +
		"if [ -r " + secretsFile + " ]; then set -a; . " + secretsFile + "; set +a; fi; " +
		"exec bash -l"
	if len(command) == 0 {
		return script
	}
	quoted := make([]string, len(command))
	for i, arg := range command {
		quoted[i] = shellescape.Quote(arg)
	}
	return script + " -c " + shellescape.Quote(strings.Join(quoted, " "))
}

// secretsEnvFile renders Secrets as NAME=value lines, sorted and shell-quoted,
// so sourcing the file reproduces each value exactly.
func secretsEnvFile(secrets map[string]string) []byte {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(secrets)) {
		b.WriteString(name + "=" + shellescape.Quote(secrets[name]) + "\n")
	}
	return []byte(b.String())
}
