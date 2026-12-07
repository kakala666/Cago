// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lima-vm/lima/v2/pkg/downloader"
	"github.com/lima-vm/lima/v2/pkg/driver"
	"github.com/lima-vm/lima/v2/pkg/instance"
	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"github.com/lima-vm/lima/v2/pkg/limayaml"
	"github.com/lima-vm/lima/v2/pkg/osutil"
	"github.com/lima-vm/lima/v2/pkg/snapshot"
	"github.com/lima-vm/lima/v2/pkg/sshutil"
	"github.com/lima-vm/lima/v2/pkg/store"
	"github.com/sirupsen/logrus"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/atomicfile"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/egress"
	"github.com/kakala666/cago/internal/mountsync"
)

// Runtime implements app.Runtime with Lima. LIMA_HOME must point inside
// Cago's data directory before it is used (cagod sets it at start-up).
type Runtime struct {
	// Supervisor is the executable Lima runs as `<Supervisor> hostagent ...`
	// for each Machine (cago-supervisor).
	Supervisor string
	// GuestAgent is the Lima guest agent binary for the Machine's architecture.
	GuestAgent string
	VMType     string // "qemu" on Windows and Linux, "vz" on macOS
	MountType  string
	// CagosQEMU, where Machines run with the QEMU that comes with Cago
	// (Backend.CagosQEMU), checks it. A Machine starts only if it passes:
	// never with another QEMU the host has on PATH.
	CagosQEMU func() domain.HostCheck

	mu    sync.Mutex
	locks map[domain.MachineName]*sync.Mutex
	// storage is held for reading by every operation on a Machine, and for
	// writing while the storage directory moves.
	storage sync.RWMutex
	// limaYAML is held for writing while a lima.yaml is renamed over, and
	// for reading while store.Inspect reads one: on Windows a file cannot be
	// opened while it is renamed over, and Inspect does not retry. It is
	// taken last, after lock's, and held only for those two calls (and to
	// change beingCreated).
	limaYAML sync.RWMutex
	// beingCreated are the Machines whose VM instance.Create is creating.
	beingCreated map[domain.MachineName]struct{}
	// snapshotter is Lima's snapshot package; nil means the real one.
	snapshotter limaSnapshots
}

// limaSnapshots is Lima's snapshot package. Save takes the snapshot's tag
// (its name), Load and Del its QEMU ID.
type limaSnapshots interface {
	List(ctx context.Context, inst *limatype.Instance) ([]driver.Snapshot, error)
	Save(ctx context.Context, inst *limatype.Instance, tag string) error
	Load(ctx context.Context, inst *limatype.Instance, id string) error
	Del(ctx context.Context, inst *limatype.Instance, id string) error
}

type limaSnapshotPackage struct{}

func (limaSnapshotPackage) List(ctx context.Context, inst *limatype.Instance) ([]driver.Snapshot, error) {
	return snapshot.List(ctx, inst)
}

func (limaSnapshotPackage) Save(ctx context.Context, inst *limatype.Instance, tag string) error {
	return snapshot.Save(ctx, inst, tag)
}

func (limaSnapshotPackage) Load(ctx context.Context, inst *limatype.Instance, id string) error {
	return snapshot.Load(ctx, inst, id)
}

func (limaSnapshotPackage) Del(ctx context.Context, inst *limatype.Instance, id string) error {
	return snapshot.Del(ctx, inst, id)
}

func (r *Runtime) limaSnapshots() limaSnapshots {
	if r.snapshotter == nil {
		return limaSnapshotPackage{}
	}
	return r.snapshotter
}

var _ app.Runtime = (*Runtime)(nil)

// lock serializes lifecycle operations on one Machine, e.g. two concurrent
// `cago work ...` both auto-starting it.
func (r *Runtime) lock(name domain.MachineName) func() {
	r.storage.RLock() // the storage does not move under an operation (MoveStorage)
	r.mu.Lock()
	if r.locks == nil {
		r.locks = map[domain.MachineName]*sync.Mutex{}
	}
	l, ok := r.locks[name]
	if !ok {
		l = &sync.Mutex{}
		r.locks[name] = l
	}
	r.mu.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		r.storage.RUnlock()
	}
}

// needCagosQEMU fails if Machines run with Cago's QEMU and it fails its
// check: QEMU and qemu-img would otherwise come from elsewhere on PATH.
func (r *Runtime) needCagosQEMU() error {
	if r.CagosQEMU == nil {
		return nil
	}
	if check := r.CagosQEMU(); check.Status == domain.HostCheckFailed {
		return &app.HostCheckError{Check: check}
	}
	return nil
}

// inspect returns the Lima instance, or nil if the Machine has no VM yet.
func (r *Runtime) inspect(ctx context.Context, name domain.MachineName) (*limatype.Instance, error) {
	inst, err := r.inspectLima(ctx, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return inst, err
}

// inspectLima is store.Inspect, which must not read a lima.yaml while
// writeConfig renames over it, nor while instance.Create writes it.
func (r *Runtime) inspectLima(ctx context.Context, name domain.MachineName) (*limatype.Instance, error) {
	r.limaYAML.RLock()
	defer r.limaYAML.RUnlock()
	if _, ok := r.beingCreated[name]; ok {
		return nil, fmt.Errorf("machine %s is being created: %w", name, fs.ErrNotExist)
	}
	return store.Inspect(ctx, name.String())
}

// creating marks the Machine as being created until done is called: Lima's
// instance.Create writes lima.yaml in place, and removes the instance
// directory again if creating fails, so until it returns the Machine is not
// created, whatever its directory holds.
func (r *Runtime) creating(name domain.MachineName) (done func()) {
	r.limaYAML.Lock()
	if r.beingCreated == nil {
		r.beingCreated = map[domain.MachineName]struct{}{}
	}
	r.beingCreated[name] = struct{}{}
	r.limaYAML.Unlock()
	return func() {
		r.limaYAML.Lock()
		delete(r.beingCreated, name)
		r.limaYAML.Unlock()
	}
}

// Status reports the Machine's VM status.
func (r *Runtime) Status(ctx context.Context, name domain.MachineName) (app.Status, error) {
	inst, err := r.inspect(ctx, name)
	if err != nil || inst == nil {
		return app.StatusNotCreated, err
	}
	return statusFromLima(inst.Status), nil
}

// Start creates the VM on first use, otherwise rewrites its lima.yaml from the
// current configuration, starts it, then injects the Secret values. A running
// Machine only gets its Secrets refreshed; other changes apply on the next start.
func (r *Runtime) Start(ctx context.Context, spec app.MachineSpec, report func(app.StartProgress)) error {
	name := spec.Machine.Name
	defer r.lock(name)()
	if err := r.needCagosQEMU(); err != nil {
		return err
	}
	agent := agentConfig(spec.SSH)
	if err := checkMounts(name.String(), r.VMType, r.MountType, spec.Combined.Mounts); err != nil {
		return err
	}
	synced := syncSettings(spec.Combined.Mounts)
	doc, err := Translate(Spec{
		Machine: spec.Machine, Combined: spec.Combined, Image: spec.Image,
		Tools: spec.Tools, VMType: r.VMType, MountType: r.MountType, SSHAgent: hasAgent(agent),
	})
	if err != nil {
		return err
	}
	inst, err := r.inspect(ctx, name)
	if err != nil {
		return err
	}
	switch {
	case inst == nil:
		created := r.creating(name)
		inst, err = instance.Create(ctx, name.String(), doc, false)
		created()
		if err != nil {
			return err
		}
	case inst.Status != limatype.StatusRunning:
		if err := startable(inst); err != nil {
			return err
		}
		if err := r.writeConfig(ctx, inst.Dir, doc); err != nil {
			return err
		}
		if inst, err = r.inspectLima(ctx, name); err != nil {
			return err
		}
	}
	if inst.Status != limatype.StatusRunning {
		// cago-supervisor builds the Machine's network from these (ADR-0003).
		settings := egress.SettingsFor(spec.Machine.Egress, spec.Machine.HostAccess)
		settings.SSHAgent = agent
		if err := egress.WriteSettings(inst.Dir, settings); err != nil {
			return err
		}
		syncDir := mountsync.StateDir(inst.Dir)
		if err := mountsync.WriteSettings(syncDir, synced); err != nil {
			return err
		}
		started := time.Now()
		progress := newStartTracker(report)
		defer progress.Stop()
		// Lima starts the host agent with exec.CommandContext(ctx), which kills
		// it when ctx is done. In limactl ctx lives as long as the command; here
		// it is one request's, so the host agent would die with the request and
		// leave QEMU running without it. The Machine outlives the request.
		startCtx := downloader.WithProgress(context.WithoutCancel(ctx), progress.Downloaded)
		startCtx = instance.WithEventHandler(startCtx, progress.HostAgentEvent)
		if err := instance.StartWithPaths(startCtx, inst, false, false, r.Supervisor, r.GuestAgent); err != nil {
			return err
		}
		if inst, err = r.inspectLima(ctx, name); err != nil {
			return err
		}
		// Nothing should work in a synced Mount before it holds the host's
		// files.
		if len(synced) > 0 {
			progress.Synced(mountsync.Status{})
			if _, err := mountsync.WaitReady(ctx, syncDir, started, syncStall, progress.Synced); err != nil {
				return fmt.Errorf("machine %s: %w", name, err)
			}
		}
	}
	target, err := targetOf(inst)
	if err != nil {
		return err
	}
	return injectSecrets(ctx, target, spec.Secrets)
}

// writeConfig validates doc as Lima would and replaces the instance's lima.yaml.
func (r *Runtime) writeConfig(ctx context.Context, instDir string, doc []byte) error {
	path := filepath.Join(instDir, filenames.LimaYAML)
	y, err := limayaml.Load(ctx, doc, path)
	if err != nil {
		return err
	}
	if err := limayaml.Validate(y, false); err != nil {
		return err
	}
	r.limaYAML.Lock()
	defer r.limaYAML.Unlock()
	return atomicfile.Write(path, doc, 0o644)
}

// injectSecrets writes the Secret values to a tmpfs file readable only by
// the cago user. Values travel on SSH's stdin, never in a command line, and
// only to the Machine's own sshd (its pinned host key).
func injectSecrets(ctx context.Context, t sshTarget, secrets map[string]string) error {
	remote := "rm -f " + secretsFile
	if len(secrets) > 0 {
		remote = "sudo install -d -o " + GuestUser + " -g " + GuestUser + " -m 0700 /run/cago && " +
			"umask 077 && cat > " + secretsFile
	}
	var out lockedBuffer // output and errors arrive at once
	code, err := runSession(ctx, t, remote, app.ExecIO{Stdin: bytes.NewReader(secretsEnvFile(secrets)), Stdout: &out, Stderr: &out})
	if err != nil {
		return fmt.Errorf("injecting secrets into %s: %w", t.Machine, err)
	}
	if code != 0 {
		return fmt.Errorf("injecting secrets into %s: exit code %d: %s", t.Machine, code, bytes.TrimSpace(out.b.Bytes()))
	}
	return nil
}

// lockedBuffer is a bytes.Buffer that takes writes from several goroutines.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

// SSHCommand builds an ssh invocation running remote, a shell command line,
// in the instance, with Cago's own SSH options and key (for Mutagen, which
// runs ssh itself; commands run over runSession).
func SSHCommand(ctx context.Context, inst *limatype.Instance, remote string) (*exec.Cmd, error) {
	sshExe, err := sshutil.NewSSHExe()
	if err != nil {
		return nil, err
	}
	c := inst.Config
	opts, err := sshutil.SSHOpts(ctx, sshExe, inst.Dir, *c.User.Name,
		*c.SSH.LoadDotSSHPubKeys, *c.SSH.ForwardAgent, *c.SSH.ForwardX11, *c.SSH.ForwardX11Trusted)
	if err != nil {
		return nil, err
	}
	// Cygwin-based ssh clients on Windows cannot multiplex when running commands.
	opts = sshutil.SSHOptsRemovingControlPath(opts)
	args := slices.Concat(sshExe.Args, sshutil.SSHArgsFromOpts(opts))
	args = append(args, "-T", "-o", "LogLevel=ERROR", "-p", strconv.Itoa(inst.SSHLocalPort), inst.SSHAddress, "--", wireCommand(remote))
	return exec.CommandContext(ctx, sshExe.Exe, args...), nil //nolint:gosec // ssh with Lima's own options
}

// Exec runs command (a login shell if empty) in workdir and returns its exit
// code, as runSession does.
func (r *Runtime) Exec(ctx context.Context, name domain.MachineName, workdir domain.GuestPath, command []string, stdio app.ExecIO) (int, error) {
	inst, err := r.inspect(ctx, name)
	if err != nil {
		return 0, err
	}
	if inst == nil || inst.Status != limatype.StatusRunning {
		return 0, &app.NotRunningError{Machine: name.String()}
	}
	target, err := targetOf(inst)
	if err != nil {
		return 0, err
	}
	return runSession(ctx, target, remoteScript(workdir, command), stdio)
}

// Stop shuts the VM down gracefully, or else forcibly. It fails if the VM's
// processes are still running afterwards.
func (r *Runtime) Stop(ctx context.Context, name domain.MachineName) error {
	defer r.lock(name)()
	inst, err := r.inspect(ctx, name)
	if err != nil || inst == nil || inst.Status != limatype.StatusRunning {
		return err
	}
	// Lima waits up to 3m10s for the host agent and 3m for the VM. Past that,
	// or if the graceful stop fails or hangs, the VM is stopped forcibly, so a
	// stop always ends and never keeps the Machine's lock.
	err = within(ctx, 7*time.Minute, func(ctx context.Context) error {
		return instance.StopGracefully(ctx, inst, false)
	})
	if err != nil {
		logrus.WithError(err).Warnf("Machine %s did not stop gracefully; stopping it forcibly", name)
		instance.StopForcibly(inst)
		// StopForcibly only logs what it could not do. A Machine whose
		// processes are left must not be reported as stopped.
		if err := confirmStopped(context.WithoutCancel(ctx), inst, 10*time.Second, osutil.ProcessAlive); err != nil {
			return fmt.Errorf("machine %s: %w", name, err)
		}
	}
	return nil
}

// confirmStopped waits up to d for the instance's host agent and driver
// processes to be gone, and names those that are not.
func confirmStopped(ctx context.Context, inst *limatype.Instance, d time.Duration, alive func(pid int) bool) error {
	procs := []struct {
		what string
		pid  int
	}{{"host agent", inst.HostAgentPID}, {"driver", inst.DriverPID}}
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		var left []string
		for _, p := range procs {
			if p.pid > 0 && alive(p.pid) {
				left = append(left, fmt.Sprintf("%s (process %d)", p.what, p.pid))
			}
		}
		if len(left) == 0 {
			return nil
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			return fmt.Errorf("still running after a forced stop: %s", strings.Join(left, ", "))
		}
	}
}

// Delete removes the VM and its disk. A Machine without a VM is a no-op.
func (r *Runtime) Delete(ctx context.Context, name domain.MachineName) error {
	defer r.lock(name)()
	inst, err := r.inspect(ctx, name)
	if err != nil || inst == nil {
		return err
	}
	return instance.Delete(ctx, inst, true)
}

// CreateSnapshot saves the stopped VM's disk under snap.
func (r *Runtime) CreateSnapshot(ctx context.Context, name domain.MachineName, snap domain.SnapshotName) error {
	inst, list, err := r.snapshots(ctx, name)
	if err != nil {
		return err
	}
	if len(withName(list, snap)) > 0 {
		return fmt.Errorf("snapshot %s: %w", snap, domain.ErrExists)
	}
	return r.limaSnapshots().Save(ctx, inst, snap.String())
}

// ApplySnapshot restores the stopped VM's disk from snap.
func (r *Runtime) ApplySnapshot(ctx context.Context, name domain.MachineName, snap domain.SnapshotName) error {
	inst, id, err := r.existingSnapshot(ctx, name, snap)
	if err != nil {
		return err
	}
	if err := r.limaSnapshots().Load(ctx, inst, id); err != nil {
		return err
	}
	// The synced Mounts' copies in the Machine went back in time with the disk;
	// the host's copy is the current one (a Snapshot holds no Mount).
	return mountsync.Forget(mountsync.StateDir(inst.Dir))
}

// DeleteSnapshot removes snap.
func (r *Runtime) DeleteSnapshot(ctx context.Context, name domain.MachineName, snap domain.SnapshotName) error {
	inst, id, err := r.existingSnapshot(ctx, name, snap)
	if err != nil {
		return err
	}
	return r.limaSnapshots().Del(ctx, inst, id)
}

// ListSnapshots lists the VM's Snapshots: none for a Machine never started,
// which has no disk yet, whether or not Cago's QEMU is there to list them.
func (r *Runtime) ListSnapshots(ctx context.Context, name domain.MachineName) ([]domain.Snapshot, error) {
	inst, err := r.inspect(ctx, name)
	if err != nil || inst == nil {
		return nil, err
	}
	if err := r.needCagosQEMU(); err != nil {
		return nil, err
	}
	list, err := r.limaSnapshots().List(ctx, inst)
	if err != nil {
		return nil, err
	}
	var out []domain.Snapshot
	for _, s := range list {
		n, err := domain.ParseSnapshotName(s.Tag)
		if err != nil {
			continue // a snapshot not taken by Cago
		}
		snap := domain.Snapshot{Name: n}
		if s.CreatedAt != nil {
			snap.Created = *s.CreatedAt
		}
		out = append(out, snap)
	}
	return out, nil
}

// snapshots lists the VM's snapshots with qemu-img, so it too needs Cago's
// QEMU where Machines run with it.
func (r *Runtime) snapshots(ctx context.Context, name domain.MachineName) (*limatype.Instance, []driver.Snapshot, error) {
	if err := r.needCagosQEMU(); err != nil {
		return nil, nil, err
	}
	inst, err := r.inspect(ctx, name)
	if err != nil {
		return nil, nil, err
	}
	if inst == nil {
		return nil, nil, fmt.Errorf("machine %s has no VM yet: %w", name, domain.ErrNotFound)
	}
	list, err := r.limaSnapshots().List(ctx, inst)
	return inst, list, err
}

// withName returns the snapshots in list named snap.
func withName(list []driver.Snapshot, snap domain.SnapshotName) []driver.Snapshot {
	var out []driver.Snapshot
	for _, s := range list {
		if n, err := domain.ParseSnapshotName(s.Tag); err == nil && n == snap {
			out = append(out, s)
		}
	}
	return out
}

// existingSnapshot returns the VM and the QEMU ID of its snapshot snap,
// which Lima loads and deletes snapshots by. QEMU lets several snapshots
// share a name (Cago never takes one so): which one is meant is not
// guessed.
func (r *Runtime) existingSnapshot(ctx context.Context, name domain.MachineName, snap domain.SnapshotName) (*limatype.Instance, string, error) {
	inst, list, err := r.snapshots(ctx, name)
	if err != nil {
		return nil, "", err
	}
	named := withName(list, snap)
	switch {
	case len(named) == 0:
		return nil, "", fmt.Errorf("snapshot %s: %w", snap, domain.ErrNotFound)
	case len(named) > 1:
		ids := make([]string, len(named))
		for i, s := range named {
			ids[i] = s.ID
		}
		return nil, "", fmt.Errorf("machine %s has %d snapshots named %s (QEMU IDs %s); remove all but one with qemu-img snapshot -d",
			name, len(named), snap, strings.Join(ids, ", "))
	case named[0].ID == "":
		return nil, "", fmt.Errorf("snapshot %s has no QEMU ID to restore or delete it by", snap)
	}
	return inst, named[0].ID, nil
}
