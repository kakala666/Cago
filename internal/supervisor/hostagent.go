// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-FileCopyrightText: Copyright The Lima Authors
// SPDX-License-Identifier: Apache-2.0

// Package supervisor runs the per-Machine host-side process (docs/ARCHITECTURE.md §1).
// Lima starts it as `cago-supervisor hostagent ... INSTANCE`; the command is
// adapted from Lima's cmd/limactl/hostagent.go, which lives in a main package
// and cannot be imported. Cago's own extensions (Egress, ssh-agent forwarding)
// hook in here in later slices.
package supervisor

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	// The QEMU driver runs Machines on Windows (WHPX) and Linux (KVM).
	_ "github.com/lima-vm/lima/v2/pkg/driver/qemu"
	"github.com/lima-vm/lima/v2/pkg/hostagent"
	"github.com/lima-vm/lima/v2/pkg/hostagent/api/server"
	"github.com/lima-vm/lima/v2/pkg/limatype/dirnames"
	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"github.com/lima-vm/lima/v2/pkg/store"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// NewHostagentCommand returns the `hostagent` command Lima invokes. Its flags
// must match what Lima's instance.StartWithPaths passes.
func NewHostagentCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:    "hostagent INSTANCE",
		Short:  "Run the host agent of a Machine (started by cagod)",
		Args:   cobra.ExactArgs(1),
		RunE:   hostagentAction,
		Hidden: true,
	}
	cmd.Flags().StringP("pidfile", "p", "", "Write PID to file")
	cmd.Flags().String("socket", "", "Path of hostagent socket")
	cmd.Flags().Bool("run-gui", false, "Run GUI synchronously within hostagent")
	cmd.Flags().String("guestagent", "", "Local file path (not URL) of lima-guestagent.OS-ARCH[.gz]")
	cmd.Flags().String("nerdctl-archive", "", "Local file path (not URL) of nerdctl-full-VERSION-GOOS-GOARCH.tar.gz")
	cmd.Flags().Bool("progress", false, "Show provision script progress by monitoring cloud-init logs")
	return cmd
}

func hostagentAction(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	flags := cmd.Flags()
	pidfile, _ := flags.GetString("pidfile")
	if pidfile != "" {
		if existingPID, err := store.ReadPIDFile(pidfile); existingPID != 0 {
			return fmt.Errorf("another hostagent may already be running with pid %d (pidfile %#q)", existingPID, pidfile)
		} else if err != nil {
			return fmt.Errorf("failed to determine if another hostagent is running: %w", err)
		}
		if err := store.WritePIDFile(pidfile, os.Getpid()); err != nil {
			return err
		}
		defer os.RemoveAll(pidfile)
	}
	socket, _ := flags.GetString("socket")
	if socket == "" {
		return errors.New("socket must be specified (cagod and cago-supervisor version mismatch?)")
	}
	if runGUI, _ := flags.GetBool("run-gui"); runGUI {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
	}

	signalCh := make(chan os.Signal, 1)
	signal.Notify(signalCh, os.Interrupt, syscall.SIGTERM)
	// A stop request first stops the Mount sync, so that it saves its
	// state while the Machine is still reachable, then reaches the host agent.
	var syncStopper stopper
	haSignal := make(chan os.Signal, 1)
	go func() {
		for s := range signalCh {
			syncStopper.stop()
			haSignal <- s
		}
	}()

	stdout := &syncWriter{w: cmd.OutOrStdout()}
	stderr := &syncWriter{w: cmd.ErrOrStderr()}
	defer stdout.flush()
	defer stderr.flush()
	initLogrus(stderr)

	var opts []hostagent.Opt
	if guestagent, _ := flags.GetString("guestagent"); guestagent != "" {
		opts = append(opts, hostagent.WithGuestAgentBinary(guestagent))
	}
	if archive, _ := flags.GetString("nerdctl-archive"); archive != "" {
		opts = append(opts, hostagent.WithNerdctlArchive(archive))
	}
	if progress, _ := flags.GetBool("progress"); progress {
		opts = append(opts, hostagent.WithCloudInitProgress(progress))
	}
	inst, err := store.Inspect(ctx, args[0])
	if err != nil {
		return err
	}
	if err := useOwnVirtiofsd(); err != nil {
		return err
	}
	configDir, err := dirnames.LimaConfigDir()
	if err != nil {
		return err
	}
	wiring, err := Start(ctx, Setup{
		Instance:   inst,
		Driver:     qemuHooks{},
		SSHKeyFile: filepath.Join(configDir, filenames.UserPrivateKey),
	})
	if err != nil {
		return err
	}
	defer wiring.Stop()
	ha, err := hostagent.New(ctx, args[0], stdout, haSignal, opts...)
	if err != nil {
		return err
	}
	info, err := ha.Info(ctx)
	if err != nil {
		return err
	}
	if err := wiring.ExposeSSH(inst.SSHAddress, info.SSHLocalPort); err != nil {
		return fmt.Errorf("forwarding the SSH port: %w", err)
	}
	stopSync, err := startSync(ctx, inst, info.SSHLocalPort)
	if err != nil {
		return fmt.Errorf("workspace sync: %w", err)
	}
	syncStopper.set(stopSync)
	defer syncStopper.stop()

	mux := http.NewServeMux()
	server.AddRoutes(mux, &server.Backend{Agent: ha})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := os.RemoveAll(socket); err != nil {
		return err
	}
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "unix", socket)
	if err != nil {
		return err
	}
	logrus.Infof("hostagent socket created at %s", socket)
	go func() {
		if serveErr := srv.Serve(l); !errors.Is(serveErr, http.ErrServerClosed) {
			logrus.WithError(serveErr).Warn("hostagent API server exited with an error")
		}
	}()
	defer srv.Close()
	return ha.Run(ctx)
}

type syncer interface {
	Sync() error
}

const syncInterval = 100 * time.Millisecond

// syncWriter flushes the log files Lima tails shortly after each write.
type syncWriter struct {
	w io.Writer

	mu    sync.Mutex
	dirty bool
	timer *time.Timer
}

func (w *syncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	written, err := w.w.Write(p)
	if err == nil {
		w.dirty = true
		if w.timer == nil {
			w.timer = time.AfterFunc(syncInterval, w.flush)
		}
	}
	return written, err
}

func (w *syncWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	if !w.dirty {
		return
	}
	if s, ok := w.w.(syncer); ok {
		_ = s.Sync()
	}
	w.dirty = false
}

// initLogrus emits JSON logs, which cagod's Lima code parses (hostagent events).
func initLogrus(stderr io.Writer) {
	logrus.SetOutput(stderr)
	logrus.SetFormatter(new(logrus.JSONFormatter))
	if logrus.GetLevel() == logrus.DebugLevel {
		logrus.SetLevel(logrus.TraceLevel)
	} else {
		logrus.SetLevel(logrus.DebugLevel)
	}
}
