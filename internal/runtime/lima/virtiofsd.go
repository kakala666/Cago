// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// virtiofsdProbeTimeout bounds how long ProbeVirtiofsd waits for virtiofsd
// to listen.
const virtiofsdProbeTimeout = 5 * time.Second

// ProbeVirtiofsd reports whether the virtiofsd at path can run here: it
// must enter its namespace sandbox, which some hosts forbid to unprivileged
// programs (Ubuntu 24.04's AppArmor, unless a profile allows it). Cago never
// runs virtiofsd without its sandbox: the sandbox keeps the Machine from
// escaping the shared directory.
func ProbeVirtiofsd(ctx context.Context, path string) error {
	dir, err := os.MkdirTemp("", "cago-virtiofsd-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "probe.sock")
	ctx, cancel := context.WithTimeout(ctx, virtiofsdProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--socket-path", sock, "--shared-dir", dir) //nolint:gosec // Cago's own virtiofsd
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	// virtiofsd enters its sandbox before it listens: once the socket is
	// there, the sandbox worked.
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-exited:
			if msg := strings.TrimSpace(stderr.String()); msg != "" {
				return fmt.Errorf("virtiofsd cannot run here: %s", lastLine(msg))
			}
			return fmt.Errorf("virtiofsd cannot run here: %w", err)
		case <-ctx.Done():
			<-exited //nolint:errcheck // killed by the timeout
			return errors.New("virtiofsd did not start listening in time")
		case <-ticker.C:
			if _, err := os.Stat(sock); err == nil {
				cancel()
				<-exited //nolint:errcheck // killed: it served its purpose
				return nil
			}
		}
	}
}

func lastLine(s string) string {
	return s[strings.LastIndex(s, "\n")+1:]
}
