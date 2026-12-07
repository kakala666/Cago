// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/app/apptest"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/runtime/fake"
	"github.com/kakala666/cago/internal/store"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// created is the error of a Store's Create method, without the version.
func created(_ string, err error) error { return err }

type harness struct {
	svc     *app.Service
	runtime *fake.Runtime
	store   *store.Store
	secrets *apptest.Secrets
	dataDir string // the store's root
}

func newHarness(t *testing.T) harness {
	t.Helper()
	return newHarnessOn(t, apptest.Host{})
}

func newHarnessOn(t *testing.T, host apptest.Host) harness {
	t.Helper()
	dataDir := t.TempDir()
	st := must(store.Open(dataDir))
	rt := fake.New()
	secrets := apptest.NewSecrets()
	svc := app.New(app.Deps{
		Store: st, Runtime: rt, Secrets: secrets, Images: apptest.Image{}, Host: host, Catalog: apptest.Catalog{},
	})
	return harness{svc: svc, runtime: rt, store: st, secrets: secrets, dataDir: dataDir}
}

func TestCreateMachine_FromABuiltInTemplate(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	m, err := h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "Work", Template: "claude-code-dev"})

	assert.NilError(t, err)
	assert.Equal(t, m.Name.String(), "work")
	assert.Equal(t, len(m.Tools), 1)
	saved := must(h.store.LoadMachine(m.Name))
	assert.Equal(t, saved.Tools[0].Name.String(), "claude-code")
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusNotCreated,
		"the VM itself is created on first start")
}

func TestCreateMachine_Rejections(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	_, err := h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)

	tests := []struct {
		name string
		req  app.CreateMachineRequest
		is   error
		as   any
	}{
		{"existing name", app.CreateMachineRequest{Name: "WORK"}, domain.ErrExists, nil},
		{"unknown template", app.CreateMachineRequest{Name: "a", Template: "nope"}, domain.ErrNotFound, nil},
		{"unknown identity", app.CreateMachineRequest{Name: "b", Identity: "ghost"}, domain.ErrNotFound, nil},
		{"invalid name", app.CreateMachineRequest{Name: "ls"}, nil, new(*domain.MachineNameError)},
	}
	for _, tt := range tests {
		_, err := h.svc.CreateMachine(t.Context(), tt.req)
		if tt.is != nil {
			assert.Assert(t, errors.Is(err, tt.is), "%s: got %v", tt.name, err)
		} else {
			assert.Assert(t, errors.As(err, tt.as), "%s: got %v", tt.name, err)
		}
	}
}

func createIdentity(t *testing.T, h harness) {
	t.Helper()
	id := domain.Identity{
		Name: must(domain.ParseIdentityName("work")),
		Layer: domain.Layer{
			Env:     map[string]string{"FROM_IDENTITY": "1"},
			Secrets: []string{"ANTHROPIC_API_KEY"},
			Mounts: []domain.Mount{{
				Host:     must(domain.ParseHostPath(`C:\ids\work\claude`)),
				Target:   must(domain.ParseGuestPath("~/.claude")),
				Writable: true,
			}},
		},
	}
	assert.NilError(t, created(h.store.CreateIdentity(id, nil)))
}

func TestStartMachine_AssemblesTheFullSpec(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	createIdentity(t, h)
	assert.NilError(t, h.secrets.SetSecret(t.Context(), domain.FromIdentity, "work", "ANTHROPIC_API_KEY", "sk-ant-test"))
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{
		Name: "work", Template: "claude-code-dev", Identity: "work",
	}))

	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))

	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusRunning)
	spec := h.runtime.LastSpec(m.Name)
	assert.Equal(t, spec.Combined.Env["FROM_IDENTITY"], "1", "the Identity is combined in")
	assert.Equal(t, spec.Combined.Mounts[0].Target.String(), "/home/cago/.claude")
	assert.DeepEqual(t, spec.Secrets, map[string]string{"ANTHROPIC_API_KEY": "sk-ant-test"})
	var tools []string
	for _, r := range spec.Tools {
		tools = append(tools, r.Definition.Name.String())
	}
	assert.DeepEqual(t, tools, []string{"cjk-fonts", "git", "node", "claude-code"})
	assert.Equal(t, spec.Machine.Locale.Language.String(), "zh_CN.UTF-8", "follow-the-host is resolved")
	assert.Equal(t, spec.Machine.Locale.Timezone.String(), "Asia/Shanghai")
	assert.Equal(t, spec.Image.Arch, "x86_64")
}

// startWith creates a Machine, changes it with edit and starts it.
func startWith(t *testing.T, h harness, edit func(*domain.Machine)) (app.MachineSpec, error) {
	t.Helper()
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	edit(&m)
	_, err := h.store.SaveMachine(m, nil)
	assert.NilError(t, err)
	err = h.svc.StartMachine(t.Context(), "work")
	return h.runtime.LastSpec(m.Name), err
}

func toolNames(spec app.MachineSpec) []string {
	var out []string
	for _, r := range spec.Tools {
		out = append(out, r.Definition.Name.String()+"@"+r.Version)
	}
	return out
}

func TestStartMachine_InstallsTheDefaultAndSelectedTools(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	spec, err := startWith(t, h, func(m *domain.Machine) {
		m.Tools = []domain.ToolSelection{
			{Name: must(domain.ParseToolName("bun"))},
			{Name: must(domain.ParseToolName("node")), Version: "22"},
		}
	})
	assert.NilError(t, err)
	assert.DeepEqual(t, toolNames(spec), []string{"cjk-fonts@", "git@", "node@22", "bun@"})
	assert.Equal(t, spec.Image.Kind, domain.GoldenImage)
}

// Shortcuts become ordinary scripts and Tools (ADR-0015): the Identity's git
// user a Provision Script, a CJK language the cjk-fonts Tool.
func TestStartMachine_TurnsShortcutsIntoScriptsAndTools(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	id := domain.Identity{
		Name: must(domain.ParseIdentityName("work")),
		Git:  domain.GitConfig{UserName: "Ann", Email: "ann@example.com"},
	}
	assert.NilError(t, created(h.store.CreateIdentity(id, nil)))
	spec, err := startWith(t, h, func(m *domain.Machine) {
		m.Identity = &id.Name
		m.DefaultTools = false
	})
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(spec.Combined.ProvisionScripts[0].Content, "git config --global user.name 'Ann'"))
	// The host's language is zh_CN.
	assert.DeepEqual(t, toolNames(spec), []string{"cjk-fonts@"})

	spec, err = startWith(t, newHarness(t), func(m *domain.Machine) {
		m.DefaultTools = false
		m.Locale.Language = must(domain.ParseLanguage("en_US"))
	})
	assert.NilError(t, err)
	assert.Equal(t, len(spec.Tools), 0)
	assert.Equal(t, len(spec.Combined.ProvisionScripts), 0)
}

func TestStartMachine_DownloadsFromTheConfiguredMirrorsFirst(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	assert.NilError(t, os.WriteFile(filepath.Join(h.dataDir, "settings.yaml"), []byte(
		"apiVersion: cago/v1\nkind: Settings\nimageMirrors: [https://mirror.example/cago/]\n"), 0o644))
	spec, err := startWith(t, h, func(*domain.Machine) {})
	assert.NilError(t, err)
	assert.DeepEqual(t, spec.Image.Mirrors, []string{"https://mirror.example/cago/release/debian13-golden.qcow2"})

	spec, err = startWith(t, newHarness(t), func(*domain.Machine) {})
	assert.NilError(t, err)
	assert.Equal(t, len(spec.Image.Mirrors), 0, "none configured")
}

func TestStartMachine_BootsTheChosenImage(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	spec, err := startWith(t, h, func(m *domain.Machine) { m.Image = domain.MinimalImage })
	assert.NilError(t, err)
	assert.Equal(t, spec.Image.Kind, domain.MinimalImage)
}

func TestStartMachine_AnOfflineMachineCannotDownloadTools(t *testing.T) {
	t.Parallel()
	offline := func(m *domain.Machine) { m.Egress = domain.OfflineEgress() }

	// The Golden Image holds the default Tools: nothing to download.
	_, err := startWith(t, newHarness(t), offline)
	assert.NilError(t, err)

	for want, edit := range map[string]func(*domain.Machine){
		"bun": func(m *domain.Machine) {
			offline(m)
			m.Tools = []domain.ToolSelection{{Name: must(domain.ParseToolName("bun"))}}
		},
		"cjk-fonts, git, node": func(m *domain.Machine) { offline(m); m.Image = domain.MinimalImage },
	} {
		_, err := startWith(t, newHarness(t), edit)
		var toolsErr *app.OfflineToolsError
		assert.Assert(t, errors.As(err, &toolsErr), "%s: got %v", want, err)
		assert.Equal(t, strings.Join(toolsErr.Tools, ", "), want)
	}

	// The image holds the built-in git, not the user's own.
	h := newHarness(t)
	assert.NilError(t, os.MkdirAll(filepath.Join(h.dataDir, "tools"), 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(h.dataDir, "tools", "git.yaml"), []byte(
		"apiVersion: cago/v1\nkind: Tool\nname: git\ndefault: true\nasRoot: true\nneedsNetwork: true\nscript: build git\n"), 0o644))
	_, err = startWith(t, h, offline)
	var toolsErr *app.OfflineToolsError
	assert.Assert(t, errors.As(err, &toolsErr), "got %v", err)
	assert.DeepEqual(t, toolsErr.Tools, []string{"git"})
}

// The Identity's SSH keys (or its use of the host's agent) reach the runtime,
// which serves them to the Machine through an ssh-agent.
func TestStartMachine_PassesTheIdentitysSSHConfig(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	key := must(domain.ParseHostPath(`C:\Users\me\.ssh\id_ed25519`))
	assert.NilError(t, created(h.store.CreateIdentity(domain.Identity{
		Name: must(domain.ParseIdentityName("git")),
		SSH:  domain.SSHConfig{Keys: []domain.HostPath{key}},
	}, nil)))
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work", Identity: "git"}))
	plain := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "plain"}))

	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
	assert.NilError(t, h.svc.StartMachine(t.Context(), "plain"))

	assert.DeepEqual(t, h.runtime.LastSpec(m.Name).SSH.Keys, []domain.HostPath{key})
	assert.Assert(t, !h.runtime.LastSpec(plain.Name).SSH.HostAgent && len(h.runtime.LastSpec(plain.Name).SSH.Keys) == 0)
}

func TestStartMachine_RefusesWhenASecretIsMissing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	createIdentity(t, h)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work", Identity: "work"}))

	err := h.svc.StartMachine(t.Context(), "work")

	var missing *app.MissingSecretError
	assert.Assert(t, errors.As(err, &missing), "got %v", err)
	assert.Equal(t, missing.Name, "ANTHROPIC_API_KEY")
	assert.Equal(t, missing.Origin, domain.FromIdentity)
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusNotCreated, "nothing was started")
}

func TestStartMachine_RefusesWhenTheHostLacksMemory(t *testing.T) {
	t.Parallel()
	h := newHarnessOn(t, apptest.Host{FreeMemory: must(domain.ParseSize("3GiB"))})
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"})) // 4GiB by default

	err := h.svc.StartMachine(t.Context(), "work")

	var short *app.InsufficientMemoryError
	assert.Assert(t, errors.As(err, &short), "got %v", err)
	assert.Equal(t, short.Machine, "work")
	assert.Equal(t, short.Needed.String(), "4GiB")
	assert.Equal(t, short.Available.String(), "3GiB")
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusNotCreated, "nothing was started")
}

func TestStartMachine_StartsWhenTheHostHasMemory(t *testing.T) {
	t.Parallel()
	h := newHarnessOn(t, apptest.Host{FreeMemory: must(domain.ParseSize("5GiB"))})
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))

	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusRunning)
}

func TestStartMachine_DoesNotCheckMemoryOfARunningMachine(t *testing.T) {
	t.Parallel()
	h := newHarnessOn(t, apptest.Host{FreeMemory: must(domain.ParseSize("1GiB"))})
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.runtime.Start(t.Context(), app.MachineSpec{Machine: m}, func(app.StartProgress) {}))

	// It already has its memory; starting it again refreshes its Secrets.
	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
}

func TestStartMachine_UnknownFreeMemoryIsNotChecked(t *testing.T) {
	t.Parallel()
	h := newHarness(t) // apptest.Host{} cannot tell how much memory is free
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
}

func TestStopAndDeleteMachine(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	m := must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))

	assert.NilError(t, h.svc.StopMachine(t.Context(), "work"))
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusStopped)

	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
	assert.NilError(t, h.svc.DeleteMachine(t.Context(), "work"), "a running Machine is stopped, then deleted")
	assert.Equal(t, must(h.runtime.Status(t.Context(), m.Name)), app.StatusNotCreated)
	_, err := h.store.LoadMachine(m.Name)
	assert.Assert(t, errors.Is(err, domain.ErrNotFound))

	assert.Assert(t, errors.Is(h.svc.StopMachine(t.Context(), "work"), domain.ErrNotFound))
	assert.Assert(t, errors.Is(h.svc.DeleteMachine(t.Context(), "work"), domain.ErrNotFound))
}

func TestUpdateMachine_ValidatesTheChange(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))

	err := h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Resources.Disk = must(domain.ParseSize("50GiB"))
		return nil
	})
	var resErr *domain.ResourcesError
	assert.Assert(t, errors.As(err, &resErr), "the disk can only grow, got %v", err)

	assert.NilError(t, h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Resources.CPUs = 2
		return nil
	}))
	assert.Equal(t, must(h.store.LoadMachine(must(domain.ParseMachineName("work")))).Resources.CPUs, 2)

	err = h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Tools = []domain.ToolSelection{{Name: must(domain.ParseToolName("gemini-cli"))}}
		return nil
	})
	var unknown *domain.UnknownToolError
	assert.Assert(t, errors.As(err, &unknown), "tools are checked against the catalog, got %v", err)
}

func TestListMachines_IncludesStatus(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "beta"}))
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "alpha"}))
	assert.NilError(t, h.svc.StartMachine(t.Context(), "beta"))

	list, problems, err := h.svc.ListMachines(t.Context())

	assert.NilError(t, err)
	assert.Equal(t, len(problems), 0)
	var got []string
	for _, s := range list {
		got = append(got, s.Machine.Name.String()+"="+string(s.Status))
	}
	assert.DeepEqual(t, got, []string{"alpha=not-created", "beta=running"})
}

// Each Machine is listed with the Tools it gets at start, so a client can
// find the Machines with a Tool.
func TestListMachines_IncludesTools(t *testing.T) {
	t.Parallel()
	h := newHarness(t) // the host's language is Chinese
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.UpdateMachine(t.Context(), "work", func(m *domain.Machine) error {
		m.Tools = []domain.ToolSelection{{Name: must(domain.ParseToolName("claude-code"))}}
		return nil
	}))

	list, _, err := h.svc.ListMachines(t.Context())

	assert.NilError(t, err)
	assert.Equal(t, len(list), 1)
	assert.DeepEqual(t, list[0].Tools, []string{"cjk-fonts", "git", "node", "claude-code"})
}

// statusOf is the named Machine's status as ListMachines lists it.
func statusOf(t *testing.T, svc *app.Service, name string) app.Status {
	t.Helper()
	list, _, err := svc.ListMachines(t.Context())
	assert.NilError(t, err)
	for _, s := range list {
		if s.Machine.Name.String() == name {
			return s.Status
		}
	}
	assert.Assert(t, false, "%s is not listed", name)
	return ""
}

// While a Machine starts or stops, the Runtime may see it half up or half
// down (Lima reports it broken): ListMachines says what is going on instead.
func TestListMachines_ReportsAStartOrStopInProgress(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	var during app.Status
	h.runtime.Meanwhile(func() { during = statusOf(t, h.svc, "work") })

	assert.NilError(t, h.svc.StartMachine(ctx, "work"))
	assert.Equal(t, during, app.StatusStarting)
	assert.Equal(t, statusOf(t, h.svc, "work"), app.StatusRunning)

	assert.NilError(t, h.svc.StopMachine(ctx, "work"))
	assert.Equal(t, during, app.StatusStopping)
	assert.Equal(t, statusOf(t, h.svc, "work"), app.StatusStopped)

	h.runtime.Meanwhile(nil)
	assert.NilError(t, h.svc.StartMachine(ctx, "work"))
	h.runtime.Meanwhile(func() { during = statusOf(t, h.svc, "work") })
	assert.NilError(t, h.svc.DeleteMachine(ctx, "work"))
	assert.Equal(t, during, app.StatusStopping, "a delete stops a running Machine first")
}

func TestListMachines_AFailedStartIsNoLongerInProgress(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	var during app.Status
	h.runtime.Meanwhile(func() { during = statusOf(t, h.svc, "work") })
	h.runtime.FailStart(errors.New("qemu exited"))

	assert.ErrorContains(t, h.svc.StartMachine(ctx, "work"), "qemu exited")

	assert.Equal(t, during, app.StatusStarting)
	assert.Equal(t, statusOf(t, h.svc, "work"), app.StatusNotCreated)
}

func TestListMachines_AStartThatPanicsIsNoLongerInProgress(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	h.runtime.Meanwhile(func() { panic("runtime bug") })

	func() {
		defer func() { assert.Equal(t, recover(), "runtime bug") }()
		_ = h.svc.StartMachine(ctx, "work")
	}()

	h.runtime.Meanwhile(nil)
	assert.Equal(t, statusOf(t, h.svc, "work"), app.StatusNotCreated)
}

// Two starts of one Machine may overlap (the Runtime runs them one after
// the other): it is starting until both have ended.
func TestListMachines_OverlappingStartsEndTogether(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	ctx := t.Context()
	must(h.svc.CreateMachine(ctx, app.CreateMachineRequest{Name: "work"}))
	inner := make(chan app.Status, 1)
	first := true
	h.runtime.Meanwhile(func() {
		if first {
			first = false
			assert.NilError(t, h.svc.StartMachine(ctx, "work"))
			inner <- statusOf(t, h.svc, "work")
		}
	})

	assert.NilError(t, h.svc.StartMachine(ctx, "work"))

	assert.Equal(t, <-inner, app.StatusStarting, "the first start has not ended yet")
	assert.Equal(t, statusOf(t, h.svc, "work"), app.StatusRunning)
}

// The download cache keeps only what new Machines would download: both
// kinds of image, from the mirrors and from their own location.
func TestPruneImages_KeepsWhatNewMachinesWouldDownload(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	assert.NilError(t, os.WriteFile(filepath.Join(h.dataDir, "settings.yaml"), []byte(
		"apiVersion: cago/v1\nkind: Settings\nimageMirrors: [https://mirror.example/cago]\n"), 0o644))

	assert.NilError(t, h.svc.PruneImages(t.Context()))

	assert.DeepEqual(t, h.runtime.KeptImages(), []string{
		"https://mirror.example/cago/release/debian13-golden.qcow2",
		"https://images.example.invalid/release/debian13-golden.qcow2",
		"https://mirror.example/cago/release/debian13-minimal.qcow2",
		"https://images.example.invalid/release/debian13-minimal.qcow2",
	})
}

func TestMoveStorage(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	big := filepath.Join(t.TempDir(), "CagoData")

	assert.NilError(t, h.svc.MoveStorage(t.Context(), big))

	assert.DeepEqual(t, h.runtime.Moves(), [][2]string{{h.dataDir, big}})
	settings := must(h.store.LoadSettings())
	assert.Equal(t, settings.Storage.String(), big)

	// Back into the configuration directory: the default again.
	assert.NilError(t, h.svc.MoveStorage(t.Context(), h.dataDir))
	assert.DeepEqual(t, h.runtime.Moves(), [][2]string{{h.dataDir, big}, {big, h.dataDir}})
	assert.Equal(t, must(h.store.LoadSettings()).Storage, domain.HostPath{})

	// Where it already is, or inside it: refused.
	var moveErr *domain.StorageMoveError
	assert.Assert(t, errors.As(h.svc.MoveStorage(t.Context(), h.dataDir), &moveErr))
	assert.Equal(t, moveErr.Reason, domain.StorageMoveSame)
	assert.Assert(t, errors.As(h.svc.MoveStorage(t.Context(), filepath.Join(h.dataDir, "lima", "x")), &moveErr))
	assert.Equal(t, moveErr.Reason, domain.StorageMoveInside)
	assert.Equal(t, moveErr.Storage.String(), h.dataDir)
	assert.Equal(t, len(h.runtime.Moves()), 2)

	var pathErr *domain.HostPathError
	assert.Assert(t, errors.As(h.svc.MoveStorage(t.Context(), "relative"), &pathErr))
}

func TestMoveStorage_RefusesWhileMachinesRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))

	err := h.svc.MoveStorage(t.Context(), filepath.Join(t.TempDir(), "CagoData"))

	var running *app.MachinesRunningError
	assert.Assert(t, errors.As(err, &running), "got %v", err)
	assert.DeepEqual(t, running.Machines, []string{"work"})
	assert.Equal(t, len(h.runtime.Moves()), 0)
}

// A Machine starting or stopping holds its disk as one running does.
func TestMoveStorage_RefusesWhileMachinesStartOrStop(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	must(h.svc.CreateMachine(t.Context(), app.CreateMachineRequest{Name: "work"}))
	to := filepath.Join(t.TempDir(), "CagoData")
	var errs []error
	h.runtime.Meanwhile(func() { errs = append(errs, h.svc.MoveStorage(t.Context(), to)) })

	assert.NilError(t, h.svc.StartMachine(t.Context(), "work"))
	assert.NilError(t, h.svc.StopMachine(t.Context(), "work"))

	assert.Equal(t, len(errs), 2)
	for i, want := range []app.Status{app.StatusStarting, app.StatusStopping} {
		busy, ok := errors.AsType[*app.MachinesRunningError](errs[i])
		assert.Assert(t, ok, "while %s: got %v", want, errs[i])
		assert.DeepEqual(t, busy.Machines, []string{"work"})
	}
	assert.Equal(t, len(h.runtime.Moves()), 0)
}
