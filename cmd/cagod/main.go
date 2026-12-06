// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Command cagod is Cago's resident service. It owns all state and serves the
// cago.v1 API on the current user's local endpoint (ADR-0004).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"syscall"

	"google.golang.org/grpc"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/builtin"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/images"
	"github.com/kakala666/cago/internal/platform"
	limaruntime "github.com/kakala666/cago/internal/runtime/lima"
	"github.com/kakala666/cago/internal/secrets"
	"github.com/kakala666/cago/internal/server"
	"github.com/kakala666/cago/internal/store"
	"github.com/kakala666/cago/internal/version"
)

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Fprintf(os.Stdout, "cagod %s (lima %s)\n", version.Version, limaruntime.EngineVersion())
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx)
	stop()
	if err != nil {
		slog.Error("cagod stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	env, err := platform.CurrentEnv()
	if err != nil {
		return err
	}
	configDir, err := platform.ConfigDir(env)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return err
	}
	namespace, err := platform.Namespace(env)
	if err != nil {
		return err
	}
	st, err := store.Open(configDir)
	if err != nil {
		return err
	}
	// The images and the Machines' disks may live elsewhere (settings.yaml's
	// storage), as Lima's instances and download cache.
	settings, err := st.LoadSettings()
	if err != nil {
		return err
	}
	configPath, err := domain.ParseHostPath(configDir)
	if err != nil {
		return err
	}
	for name, value := range limaruntime.Env(settings.StorageDir(configPath).String()) {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	binDir := filepath.Dir(exe)
	probeVirtiofsd := func(ctx context.Context) error {
		return limaruntime.ProbeVirtiofsd(ctx, filepath.Join(binDir, "virtiofsd"))
	}
	backend, err := limaruntime.SelectBackend(ctx,
		limaruntime.HostInfo{OS: runtime.GOOS, Arch: runtime.GOARCH}, probeVirtiofsd)
	if err != nil {
		return err
	}
	if backend.CagosQEMU {
		useCagosQEMU(binDir)
	}
	detected, err := platform.DetectHost()
	if err != nil {
		return err
	}
	host := detected.WithVirtiofsdProbe(probeVirtiofsd)
	rt := &limaruntime.Runtime{
		Supervisor: filepath.Join(binDir, "cago-supervisor"+exeSuffix()),
		GuestAgent: filepath.Join(binDir, "lima-guestagent.Linux-"+limaArch()+".gz"),
		VMType:     backend.VMType,
		MountType:  backend.MountType,
	}
	svc := app.New(app.Deps{
		Store:   st,
		Runtime: rt,
		Secrets: secrets.NewKeyring(namespace),
		Images:  images.Debian13{GOARCH: runtime.GOARCH},
		Host:    host,
		Catalog: builtin.Catalog{},
	})

	ep, err := platform.EndpointFor(env, configDir)
	if err != nil {
		return err
	}
	lis, err := platform.Listen(ep)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", ep.Address, err)
	}
	// Only the cagod that listens records itself: a second one, started while
	// this one runs, exits above.
	pidFile := platform.CagodPIDFile(configDir)
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
		slog.Warn("could not record the process ID", "file", pidFile, "error", err)
	}
	defer os.Remove(pidFile)
	srv := grpc.NewServer()
	cagov1.RegisterCagoServiceServer(srv, server.New(svc, server.Versions{
		Cago: version.Version, Lima: limaruntime.EngineVersion(),
	}))
	slog.Info("cagod listening", "endpoint", ep.Address, "config", configDir, "storage", os.Getenv("LIMA_HOME"))
	go func() {
		<-ctx.Done()
		srv.GracefulStop()
	}()
	go func() { logHostChecks(svc.CheckHost(ctx)) }()
	// Images of earlier releases are no use to new Machines (ADR-0006).
	go func() {
		if err := svc.PruneImages(ctx); err != nil {
			slog.Warn("could not remove old images", "error", err)
		}
	}()
	if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return err
	}
	return nil
}

// logHostChecks logs the Host Checks, so a host that cannot run Machines
// shows in cagod's log before a Machine fails to start (`cago doctor` shows
// the same, with how to fix it).
func logHostChecks(checks []domain.HostCheck) {
	for _, c := range checks {
		attrs := []any{"check", c.Name, "reason", c.Reason}
		for _, k := range slices.Sorted(maps.Keys(c.Details)) {
			attrs = append(attrs, k, c.Details[k])
		}
		switch c.Status {
		case domain.HostCheckFailed:
			slog.Error("host check failed; see cago doctor", attrs...)
		case domain.HostCheckWarning:
			slog.Warn("host check warning; see cago doctor", attrs...)
		default:
			slog.Info("host check passed", attrs...)
		}
	}
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// limaArch is Lima's name for the host architecture.
func limaArch() string {
	if runtime.GOARCH == "arm64" {
		return "aarch64"
	}
	return "x86_64"
}

// useCagosQEMU puts the QEMU that comes with Cago first on PATH, for cagod and
// the supervisors it starts. Without it (a build that did not fetch it), QEMU
// is whatever the host has, or else QEMU's default Windows install directory.
func useCagosQEMU(binDir string) {
	if _, err := os.Stat(limaruntime.QEMUDir(binDir)); err == nil {
		_ = os.Setenv("PATH", limaruntime.PathWithQEMU(binDir, os.Getenv("PATH")))
		return
	}
	slog.Warn("Cago's QEMU is missing; using the host's", "expected", limaruntime.QEMUDir(binDir))
	if _, err := exec.LookPath("qemu-system-x86_64"); err == nil {
		return
	}
	dir := filepath.Join(os.Getenv("ProgramFiles"), "QEMU")
	if _, err := os.Stat(dir); err == nil {
		_ = os.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+dir)
	}
}
