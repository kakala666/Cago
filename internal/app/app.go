// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package app holds Cago's use cases. It depends only on the domain and on the
// interfaces declared here; adapters (store, runtime, credential store, ...)
// implement them (docs/ARCHITECTURE.md §2).
package app

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/kakala666/cago/internal/domain"
)

// Status is the run-time state of a Machine's VM.
type Status string

// Machine statuses.
const (
	StatusNotCreated Status = "not-created" // configured, but the VM has never started
	StatusStopped    Status = "stopped"
	StatusRunning    Status = "running"
	StatusBroken     Status = "broken" // the runtime reports a VM it cannot run as is
	// Starting and stopping are the Service's own: a Runtime never reports
	// them. While a start or stop runs, the Runtime may see the VM half up
	// or half down and call it broken; the Service reports these instead.
	StatusStarting Status = "starting"
	StatusStopping Status = "stopping"
)

// MachineSpec is everything a Runtime needs to start a Machine.
type MachineSpec struct {
	Machine  domain.Machine  // Locale resolved: nothing follows the host any more
	Combined domain.Combined // the Machine combined with its Identity
	// Tools are installed before the Provision Scripts (ADR-0014).
	Tools   []domain.ResolvedTool
	Image   domain.Image
	Secrets map[string]string // Secret values, injected at run time only
	// SSH is the bound Identity's: the keys (or the host's agent) the
	// Machine reaches through its ssh-agent.
	SSH domain.SSHConfig
}

// StartStage is a step in starting a Machine.
type StartStage string

// Start stages, in the order a start goes through them; a start skips the
// ones it does not need (the image is downloaded only once, and only Machines
// with synced Mounts sync).
const (
	StageDownloadingImage StartStage = "downloading-image"
	StageBooting          StartStage = "booting"
	StageProvisioning     StartStage = "provisioning" // running the Provision Scripts
	StageSyncing          StartStage = "syncing"      // the first sync of the synced Mounts
)

// StartProgress is how far a start has got. Done and Total count bytes while
// downloading the image and files while syncing; Total is 0 when unknown, and
// both are 0 in the other stages.
type StartProgress struct {
	Stage       StartStage
	Done, Total int64
}

// Runtime runs Machines. Start creates the VM on first use and applies the
// current configuration on every start; it reports its progress to progress,
// never after it returns.
type Runtime interface {
	Start(ctx context.Context, spec MachineSpec, progress func(StartProgress)) error
	Stop(ctx context.Context, name domain.MachineName) error
	Delete(ctx context.Context, name domain.MachineName) error // no error if never created
	Status(ctx context.Context, name domain.MachineName) (Status, error)
	// Exec runs command (an interactive login shell if empty) in a running
	// Machine and returns its exit code.
	Exec(ctx context.Context, name domain.MachineName, workdir domain.GuestPath, command []string, stdio ExecIO) (int, error)
	// Snapshot operations require a stopped Machine; a missing snapshot is
	// domain.ErrNotFound and a duplicate one domain.ErrExists.
	CreateSnapshot(ctx context.Context, name domain.MachineName, snap domain.SnapshotName) error
	ApplySnapshot(ctx context.Context, name domain.MachineName, snap domain.SnapshotName) error
	DeleteSnapshot(ctx context.Context, name domain.MachineName, snap domain.SnapshotName) error
	ListSnapshots(ctx context.Context, name domain.MachineName) ([]domain.Snapshot, error)
	// Ports lists the ports a running Machine has forwarded to the host
	// (none if it is not running).
	Ports(ctx context.Context, name domain.MachineName) ([]PortStatus, error)
	// MountSync reports the sync of a running Machine's synced Mounts
	// (ADR-0013), none if it has none.
	MountSync(ctx context.Context, name domain.MachineName) ([]MountSyncStatus, error)
	// Watch reports the changes of the running Machines' Port Forwards and
	// synced Mounts to changed, one at a time and in order, until ctx is
	// done. A Machine's current ones count as changes when Watch first sees
	// it run.
	Watch(ctx context.Context, changed func(domain.MachineName, MachineChange)) error
	// PruneImages removes downloaded images other than those in keep: each
	// Machine has its own copy of the image it was created from.
	PruneImages(ctx context.Context, keep []string) error
	// MoveStorage moves the images and the Machines' disks from one storage
	// directory to another, while no Machine runs.
	MoveStorage(ctx context.Context, from, to string) error
	// PlanStorageMove says what MoveStorage would do, with the same checks
	// of to, without doing it; it leaves From and To unset.
	PlanStorageMove(ctx context.Context, from, to string) (StorageMovePlan, error)
	// Usage is what the Machine uses of the host: nothing for a Machine
	// without a VM.
	Usage(ctx context.Context, name domain.MachineName) (MachineUsage, error)
}

// MachineUsage is what a Machine uses of the host.
type MachineUsage struct {
	// Started is when the running VM started; zero when it does not run.
	Started time.Time
	// Disk is the space, in bytes, the Machine's files take on the host's
	// disk, its Snapshots included: Snapshots share their data with the
	// disk, so none has a size of its own. It may exceed the disk's
	// configured size.
	Disk int64
}

// MountSyncStatus is the sync of one Mount as it is.
type MountSyncStatus struct {
	Target   string // the Mount's target inside the Machine
	State    string // what it is doing
	Progress string // the files being copied, while some are
	// Conflicts are paths changed on both sides; neither was overwritten.
	Conflicts []string
	// Problems are paths that could not be read or written.
	Problems []string
	Error    string // the last error, e.g. reaching the Machine
}

// PortStatus is one of a running Machine's Port Forwards as it is: Host is
// where it really listens, which may differ from the port asked for when
// that one was taken. Error is set when it could not listen at all.
type PortStatus struct {
	Protocol string // "tcp" or "udp"
	Guest    string // address in the Machine, e.g. "0.0.0.0:3000"
	Host     string // address on the host, e.g. "127.0.0.1:3000"
	Error    string
}

// PortChange is a change of one of a running Machine's Port Forwards: it
// listens on the host (or failed to, with Port.Error set), or it is Removed.
type PortChange struct {
	Port    PortStatus
	Removed bool
}

// MachineChange is a change of a running Machine that the Runtime reports
// while it watches: one of its Port Forwards, or the sync of one of its
// synced Mounts. Exactly one is set.
type MachineChange struct {
	Port *PortChange
	Sync *MountSyncStatus
}

// ExecIO connects a command to the caller's terminal or streams.
type ExecIO struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// TTY allocates a terminal (interactive use). Its output and errors
	// then both arrive on Stdout, as on any terminal.
	TTY bool
	// Term is the terminal's type, for TERM in the Machine; empty means
	// DefaultTerm. Only with TTY, as are Size and Resize.
	Term string
	// Size is the terminal's size when the command starts.
	Size TerminalSize
	// Resize delivers the terminal's later sizes. Only the latest matters:
	// the sender keeps at most one waiting, replacing an older one, so a
	// size that changed while the Machine was starting is taken as the
	// command starts. Nil if the size never changes.
	Resize <-chan TerminalSize
}

// DefaultTerm is the terminal type when the caller has none.
const DefaultTerm = "xterm-256color"

// TerminalSize is a terminal's size in characters.
type TerminalSize struct {
	Columns, Rows uint32
}

// Terminal sizes past which a size is taken as nonsense; a missing
// dimension is the classic 80×24's.
const (
	maxTerminalSide = 4096
	defaultColumns  = 80
	defaultRows     = 24
)

// Normalized is s with a missing (0) dimension at its default and an
// oversized one capped.
func (s TerminalSize) Normalized() TerminalSize {
	side := func(v, def uint32) uint32 {
		if v == 0 {
			return def
		}
		return min(v, maxTerminalSide)
	}
	return TerminalSize{Columns: side(s.Columns, defaultColumns), Rows: side(s.Rows, defaultRows)}
}

// Store keeps configuration files. Each file of a Machine, an Identity and
// the settings has a version: an opaque string that changes whenever the
// file does, edits by hand included. The Load*Version methods return it with
// what they read, and the Create and Save methods the version of what they
// wrote.
//
// The files are the user's: the defaults are filled in when one is read,
// not written into it. The Create and Save methods take text, the
// configuration as the user wrote it, which they store as written; with
// no text (nil), Create writes only what is set and Save writes the
// change into the file, leaving the rest of it as it was. CreateMachine's
// text may also be the Template file the Machine was made from.
type Store interface {
	CreateMachine(m domain.Machine, text []byte) (string, error)
	SaveMachine(m domain.Machine, text []byte) (string, error)
	LoadMachine(name domain.MachineName) (domain.Machine, error)
	LoadMachineVersion(name domain.MachineName) (domain.Machine, string, error)
	// LoadMachineFile also returns the file as written.
	LoadMachineFile(name domain.MachineName) (domain.Machine, []byte, string, error)
	DeleteMachine(name domain.MachineName) error
	ListMachines() ([]domain.Machine, []domain.LoadProblem)
	CreateIdentity(id domain.Identity, text []byte) (string, error)
	SaveIdentity(id domain.Identity, text []byte) (string, error)
	LoadIdentity(name domain.IdentityName) (domain.Identity, error)
	LoadIdentityVersion(name domain.IdentityName) (domain.Identity, string, error)
	LoadIdentityFile(name domain.IdentityName) (domain.Identity, []byte, string, error)
	DeleteIdentity(name domain.IdentityName) error
	ListIdentities() ([]domain.Identity, []domain.LoadProblem)
	LoadTemplate(name domain.TemplateName) (domain.Template, error)
	// LoadTemplateFile reads a user Template and its file as written.
	LoadTemplateFile(name domain.TemplateName) (domain.Template, []byte, error)
	ListTemplates() ([]domain.Template, []domain.LoadProblem)
	// LoadSettings reads Cago's own settings, the defaults if there are none.
	LoadSettings() (domain.Settings, error)
	LoadSettingsVersion() (domain.Settings, string, error)
	// LoadSettingsFile also returns the file as written; without one, its
	// header.
	LoadSettingsFile() (domain.Settings, []byte, string, error)
	SaveSettings(s domain.Settings, text []byte) (string, error)
	// ConfigDir is the configuration directory the store keeps its files in.
	ConfigDir() domain.HostPath
	// ListTools lists the user's own Tool definitions (ADR-0014).
	ListTools() ([]domain.ToolDefinition, []domain.LoadProblem)
	// SnapshotNotes reads the notes of a Machine's Snapshots, by Snapshot
	// name; they may include notes of Snapshots gone since.
	SnapshotNotes(name domain.MachineName) (map[domain.SnapshotName]string, error)
	// SetSnapshotNote sets the note of a Snapshot of an existing Machine;
	// an empty one removes it. They go with the Machine when it is deleted.
	SetSnapshotNote(name domain.MachineName, snap domain.SnapshotName, note string) error
}

// SecretStore keeps Secret values in the host credential store. owner is the
// name of the Identity or Machine the Secret belongs to; a missing value is
// domain.ErrNotFound.
type SecretStore interface {
	Secret(ctx context.Context, origin domain.SecretOrigin, owner, name string) (string, error)
	SetSecret(ctx context.Context, origin domain.SecretOrigin, owner, name, value string) error
	DeleteSecret(ctx context.Context, origin domain.SecretOrigin, owner, name string) error
}

// ImageResolver provides the image new and existing Machines boot from.
type ImageResolver interface {
	Image(ctx context.Context, kind domain.ImageKind) (domain.Image, error)
}

// Host reports host settings that Machines may follow.
type Host interface {
	Language() domain.Language
	Timezone() domain.Timezone
	HomeDir() domain.HostPath
	// AvailableMemory is the memory the host can give a starting Machine
	// without swapping; false if the platform cannot tell.
	AvailableMemory() (domain.Size, bool)
	// Check runs the Host Checks: whether the host has what Machines need
	// to run, and how to fix what it lacks.
	Check(ctx context.Context) []domain.HostCheck
}

// Catalog provides the built-in Templates and Tools.
type Catalog interface {
	Templates() ([]domain.Template, error)
	// TemplateFile reads a built-in Template and its file as written;
	// domain.ErrNotFound if there is none of that name.
	TemplateFile(name domain.TemplateName) (domain.Template, []byte, error)
	Tools() ([]domain.ToolDefinition, error)
}

// Deps are the Service's collaborators.
type Deps struct {
	Store   Store
	Runtime Runtime
	Secrets SecretStore
	Images  ImageResolver
	Host    Host
	Catalog Catalog
}

// Service implements the use cases.
type Service struct {
	d      Deps
	events events
	// settingsMu serializes the changes of settings.yaml: a storage move
	// must not lose settings saved while it runs, and a save checks the
	// version it was read at and writes in one step.
	settingsMu sync.Mutex
	// configs serializes the changes of each Machine's and Identity's
	// configuration, for the same reason.
	configs keyedMutex
	// busy is what each Machine is doing: its starts and stops in progress.
	busy busy
}

// New returns a Service.
func New(d Deps) *Service {
	return &Service{d: d, events: events{subs: map[*Subscription]struct{}{}}}
}

// keyedMutex is a mutex per key.
type keyedMutex struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

// lock locks key's mutex and returns its unlock.
func (k *keyedMutex) lock(key string) (unlock func()) {
	k.mu.Lock()
	if k.locks == nil {
		k.locks = map[string]*sync.Mutex{}
	}
	l := k.locks[key]
	if l == nil {
		l = &sync.Mutex{}
		k.locks[key] = l
	}
	k.mu.Unlock()
	l.Lock()
	return l.Unlock
}
