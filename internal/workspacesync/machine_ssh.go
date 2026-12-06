// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package workspacesync

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/mutagen-io/mutagen/pkg/agent"
	"github.com/mutagen-io/mutagen/pkg/filesystem"
	"github.com/mutagen-io/mutagen/pkg/logging"
	"github.com/mutagen-io/mutagen/pkg/mutagen"
	"github.com/mutagen-io/mutagen/pkg/synchronization"
	"github.com/mutagen-io/mutagen/pkg/synchronization/endpoint/remote"
	urlpkg "github.com/mutagen-io/mutagen/pkg/url"
)

// SSHMachine reaches the Machine over Cago's own SSH connection to it, never
// the user's SSH configuration (ADR-0013).
type SSHMachine struct {
	// Command returns a command running remote, a POSIX shell command line,
	// in the Machine's home directory, with stdin and stdout connected.
	Command func(remote string) (*exec.Cmd, error)
	// Agent is Mutagen's agent built for the Machine; a .gz file is
	// decompressed.
	Agent string

	installed sync.Mutex
	done      bool
}

// agentPath is where Mutagen runs its agent, relative to the home directory.
var agentPath = strings.Join([]string{
	filesystem.MutagenDataDirectoryName, filesystem.MutagenAgentsDirectoryName, mutagen.Version, agent.BaseName,
}, "/")

// reset empties dir, making it the Machine user's. A Mount's target may lie
// outside the home directory (e.g. /work/app), where only root may create
// or remove it: then sudo does, without a password, as the user may in every
// Machine.
func (m *SSHMachine) reset(_ context.Context, dir string) error {
	d := quote(dir)
	return m.run("{ rm -rf -- "+d+" 2>/dev/null || sudo -n rm -rf -- "+d+"; } && "+
		"{ mkdir -p -- "+d+" 2>/dev/null || sudo -n mkdir -p -- "+d+"; } && "+
		"{ [ -O "+d+" ] || sudo -n chown \"$(id -u):$(id -g)\" -- "+d+"; }", nil)
}

func (m *SSHMachine) url(dir string) *urlpkg.URL {
	return &urlpkg.URL{Kind: urlpkg.Kind_Synchronization, Protocol: urlpkg.Protocol_SSH, Host: "machine", Path: dir}
}

func (m *SSHMachine) register() {
	synchronization.ProtocolHandlers[urlpkg.Protocol_SSH] = sshHandler{m}
}

// ensureAgent installs the agent unless the Machine has this very build.
func (m *SSHMachine) ensureAgent() error {
	m.installed.Lock()
	defer m.installed.Unlock()
	if m.done {
		return nil
	}
	binary, err := readAgent(m.Agent)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(binary)
	want := hex.EncodeToString(sum[:])
	var out bytes.Buffer
	if err := m.run("sha256sum "+agentPath+" 2>/dev/null || true", &out); err != nil {
		return err
	}
	if !strings.HasPrefix(out.String(), want) {
		tmp := agentPath + ".tmp"
		script := "mkdir -p " + agentPath[:strings.LastIndex(agentPath, "/")] +
			" && cat > " + tmp + " && chmod 755 " + tmp + " && mv -f " + tmp + " " + agentPath
		cmd, err := m.Command(script)
		if err != nil {
			return err
		}
		cmd.Stdin = bytes.NewReader(binary)
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("installing the sync agent: %w: %s", err, output)
		}
	}
	m.done = true
	return nil
}

func readAgent(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("sync agent: %w", err)
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return nil, fmt.Errorf("sync agent %s: %w", path, err)
		}
		defer gz.Close()
		r = gz
	}
	return io.ReadAll(r)
}

// run runs script in the Machine, collecting its stdout into out if given.
func (m *SSHMachine) run(script string, out io.Writer) error {
	cmd, err := m.Command(script)
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = out, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// quote makes s one word for a POSIX shell.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// sshHandler connects Mutagen to its agent in the Machine.
type sshHandler struct{ m *SSHMachine }

func (h sshHandler) Connect(_ context.Context, logger *logging.Logger, url *urlpkg.URL, prompter, session string,
	version synchronization.Version, configuration *synchronization.Configuration, alpha bool,
) (synchronization.Endpoint, error) {
	if err := h.m.ensureAgent(); err != nil {
		return nil, err
	}
	stream, err := agent.Dial(logger, sshTransport(h), agent.CommandSynchronizer, prompter)
	if err != nil {
		return nil, err
	}
	return remote.NewEndpoint(logger, stream, url.Path, session, version, configuration, alpha)
}

// sshTransport is Mutagen's view of the connection. The agent is installed
// beforehand, so Mutagen never tries to install its own.
type sshTransport struct{ m *SSHMachine }

func (t sshTransport) Command(command string) (*exec.Cmd, error) {
	return t.m.Command(command)
}

func (t sshTransport) Copy(string, string) error {
	return fmt.Errorf("the sync agent is installed by Cago")
}

func (t sshTransport) ClassifyError(state *os.ProcessState, output string) (tryInstall, cmdExe bool, err error) {
	return false, false, fmt.Errorf("the sync agent in the machine failed (exit %d): %s",
		state.ExitCode(), strings.TrimSpace(output))
}
