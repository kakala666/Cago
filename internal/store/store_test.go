// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/store"
)

func newStore(t *testing.T) (s *store.Store, root string) {
	t.Helper()
	root = t.TempDir()
	var err error
	s, err = store.Open(root)
	assert.NilError(t, err)
	return s, root
}

// created is the error of a Create method, without the version.
func created(_ string, err error) error { return err }

func machine(t *testing.T, name string) domain.Machine {
	t.Helper()
	n, err := domain.ParseMachineName(name)
	assert.NilError(t, err)
	m := domain.NewMachine(n)
	m.DisplayName = "display " + name
	return m
}

func formatted(t *testing.T, m domain.Machine) string {
	t.Helper()
	out, err := config.FormatMachine(m)
	assert.NilError(t, err)
	return string(out)
}

func TestMachines_CreateLoadSaveDelete(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	m := machine(t, "work")

	assert.NilError(t, created(s.CreateMachine(m, nil)))
	_, err := os.Stat(filepath.Join(root, "machines", "work", "machine.yaml"))
	assert.NilError(t, err, "machines/<name>/machine.yaml")

	loaded, err := s.LoadMachine(m.Name)
	assert.NilError(t, err)
	assert.Equal(t, formatted(t, loaded), formatted(t, m))

	m.DisplayName = "changed"
	_, err = s.SaveMachine(m, nil)
	assert.NilError(t, err)
	loaded, err = s.LoadMachine(m.Name)
	assert.NilError(t, err)
	assert.Equal(t, loaded.DisplayName, "changed")

	assert.NilError(t, s.DeleteMachine(m.Name))
	_, err = s.LoadMachine(m.Name)
	assert.Assert(t, errors.Is(err, store.ErrNotFound), "got %v", err)
}

func readFile(t *testing.T, path ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(path...))
	assert.NilError(t, err)
	return string(data)
}

func TestMachines_CreateWritesOnlyWhatIsGiven(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	m := machine(t, "work")
	m.Resources.CPUs = 2

	assert.NilError(t, created(s.CreateMachine(m, nil)))

	assert.Equal(t, readFile(t, root, "machines", "work", "machine.yaml"),
		"apiVersion: cago/v1\nkind: Machine\nname: work\ndisplayName: display work\nresources:\n  cpus: 2\n")
	loaded, err := s.LoadMachine(m.Name)
	assert.NilError(t, err)
	assert.Equal(t, loaded.Resources, m.Resources, "the defaults are filled in when read")
}

const workText = "# my machine\r\napiVersion: cago/v1\r\nkind: Machine\r\nname: 'work'\r\nresources:\r\n  cpus: 2 # enough\r\nmounts:\r\n  - host: 'E:\\src'\r\n    target: /src"

// workFile is workText as it is stored: lines ending in "\n", the last one too.
const workFile = "# my machine\napiVersion: cago/v1\nkind: Machine\nname: 'work'\nresources:\n  cpus: 2 # enough\nmounts:\n  - host: 'E:\\src'\n    target: /src\n"

func TestMachines_TextIsStoredAsWritten(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	m, err := config.ParseMachine([]byte(workText))
	assert.NilError(t, err)

	createdAt, err := s.CreateMachine(m, []byte(workText))
	assert.NilError(t, err)
	assert.Equal(t, readFile(t, root, "machines", "work", "machine.yaml"), workFile)

	edited := strings.Replace(workText, "cpus: 2", "cpus: 3", 1)
	m, err = config.ParseMachine([]byte(edited))
	assert.NilError(t, err)
	saved, err := s.SaveMachine(m, []byte(edited))
	assert.NilError(t, err)
	assert.Assert(t, saved != createdAt)

	loaded, data, version, err := s.LoadMachineFile(m.Name)
	assert.NilError(t, err)
	assert.Equal(t, string(data), strings.Replace(workFile, "cpus: 2", "cpus: 3", 1))
	assert.Equal(t, version, saved)
	assert.Equal(t, loaded.Resources.Memory, domain.DefaultResources().Memory, "read with the defaults")
}

func TestMachines_SaveChangesTheFileInPlace(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	m, err := config.ParseMachine([]byte(workFile))
	assert.NilError(t, err)
	v0, err := s.CreateMachine(m, []byte(workFile))
	assert.NilError(t, err)

	same, err := s.SaveMachine(m, nil)
	assert.NilError(t, err)
	assert.Equal(t, same, v0, "nothing changed, the same file")

	m.AutoStart = true
	_, err = s.SaveMachine(m, nil)
	assert.NilError(t, err)
	assert.Equal(t, readFile(t, root, "machines", "work", "machine.yaml"), workFile+"autoStart: true\n")
}

func TestIdentitiesAndSettings_KeepTheirText(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	text := "apiVersion: cago/v1\nkind: Identity\nname: me\n# who I am\ngit:\n  userName: Me # mine\n"
	id, err := config.ParseIdentity([]byte(text))
	assert.NilError(t, err)
	assert.NilError(t, created(s.CreateIdentity(id, []byte(text))))
	id.Layer.Secrets = []string{"TOKEN"}
	assert.NilError(t, created(s.SaveIdentity(id, nil)))
	assert.Equal(t, readFile(t, root, "identities", "me", "identity.yaml"), text+"secrets:\n  - TOKEN\n")

	settings := "apiVersion: cago/v1\nkind: Settings\n# none yet\n"
	parsed, err := config.ParseSettings([]byte(settings))
	assert.NilError(t, err)
	assert.NilError(t, created(s.SaveSettings(parsed, []byte(settings))))
	_, data, _, err := s.LoadSettingsFile()
	assert.NilError(t, err)
	assert.Equal(t, string(data), settings)
}

func TestSettings_WithoutAFileIsItsHeader(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	_, data, version, err := s.LoadSettingsFile()
	assert.NilError(t, err)
	assert.Equal(t, string(data), "apiVersion: cago/v1\nkind: Settings\n")
	_, v, err := s.LoadSettingsVersion()
	assert.NilError(t, err)
	assert.Equal(t, version, v)

	assert.NilError(t, created(s.SaveSettings(domain.Settings{ImageMirrors: []string{"https://a.example/"}}, nil)))
	assert.Equal(t, readFile(t, root, "settings.yaml"), "apiVersion: cago/v1\nkind: Settings\nimageMirrors:\n  - https://a.example/\n")
}

func TestMachines_CreateFailsIfItExists(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)
	assert.NilError(t, created(s.CreateMachine(machine(t, "work"), nil)))
	_, err := s.CreateMachine(machine(t, "work"), nil)
	assert.Assert(t, errors.Is(err, store.ErrExists), "got %v", err)
}

func TestMachines_MissingOnesAreNotFound(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)
	name := machine(t, "ghost").Name
	_, err := s.LoadMachine(name)
	assert.Assert(t, errors.Is(err, store.ErrNotFound), "load: %v", err)
	_, err = s.SaveMachine(machine(t, "ghost"), nil)
	assert.Assert(t, errors.Is(err, store.ErrNotFound), "save must not create")
	assert.Assert(t, errors.Is(s.DeleteMachine(name), store.ErrNotFound), "delete")
}

func TestMachines_ListSkipsBrokenFilesButReportsThem(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	for _, n := range []string{"zeta", "alpha"} {
		assert.NilError(t, created(s.CreateMachine(machine(t, n), nil)))
	}
	broken := filepath.Join(root, "machines", "broken")
	assert.NilError(t, os.MkdirAll(broken, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(broken, "machine.yaml"), []byte("apiVersion: cago/v1\nkind: Machine\nname: broken\ncpu: 4\n"), 0o644))

	machines, problems := s.ListMachines()

	var names []string
	for _, m := range machines {
		names = append(names, m.Name.String())
	}
	assert.DeepEqual(t, names, []string{"alpha", "zeta"})
	assert.Equal(t, len(problems), 1)
	assert.Equal(t, problems[0].Name, "broken")
	assert.ErrorContains(t, problems[0].Err, "cpu")
}

func TestMachines_FileNameMustMatchDirectory(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	dir := filepath.Join(root, "machines", "copy")
	assert.NilError(t, os.MkdirAll(dir, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "machine.yaml"), []byte("apiVersion: cago/v1\nkind: Machine\nname: original\n"), 0o644))

	_, err := s.LoadMachine(machine(t, "copy").Name)

	var mismatch *store.NameMismatchError
	assert.Assert(t, errors.As(err, &mismatch), "got %v", err)
	assert.Equal(t, mismatch.Dir, "copy")
	assert.Equal(t, mismatch.InFile, "original")
}

func TestMachines_SaveLeavesNoTemporaryFiles(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	m := machine(t, "work")
	assert.NilError(t, created(s.CreateMachine(m, nil)))
	_, err := s.SaveMachine(m, nil)
	assert.NilError(t, err)

	entries, err := os.ReadDir(filepath.Join(root, "machines", "work"))
	assert.NilError(t, err)
	assert.Equal(t, len(entries), 1, "only machine.yaml, got %v", entries)
}

func identity(t *testing.T, name string) domain.Identity {
	t.Helper()
	n, err := domain.ParseIdentityName(name)
	assert.NilError(t, err)
	return domain.Identity{Name: n, Git: domain.GitConfig{UserName: name}}
}

func TestIdentities_CreateLoadListDelete(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)
	assert.NilError(t, created(s.CreateIdentity(identity(t, "work"), nil)))
	assert.NilError(t, created(s.CreateIdentity(identity(t, "personal"), nil)))
	assert.Assert(t, errors.Is(created(s.CreateIdentity(identity(t, "work"), nil)), store.ErrExists))

	loaded, err := s.LoadIdentity(identity(t, "work").Name)
	assert.NilError(t, err)
	assert.Equal(t, loaded.Git.UserName, "work")

	ids, problems := s.ListIdentities()
	assert.Equal(t, len(problems), 0)
	assert.Equal(t, len(ids), 2)
	assert.Equal(t, ids[0].Name.String(), "personal")

	assert.NilError(t, s.DeleteIdentity(identity(t, "work").Name))
	_, err = s.LoadIdentity(identity(t, "work").Name)
	assert.Assert(t, errors.Is(err, store.ErrNotFound))
}

func TestTemplatesAndTools(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	tplName, err := domain.ParseTemplateName("team-dev")
	assert.NilError(t, err)
	tpl := domain.TemplateFromMachine(machine(t, "work"), tplName, "team")

	assert.NilError(t, s.SaveTemplate(tpl))
	loaded, err := s.LoadTemplate(tplName)
	assert.NilError(t, err)
	assert.Equal(t, loaded.Description, domain.Description{English: "team"})
	tpls, problems := s.ListTemplates()
	assert.Equal(t, len(tpls), 1)
	assert.Equal(t, len(problems), 0)
	assert.NilError(t, s.DeleteTemplate(tplName))
	assert.Assert(t, errors.Is(s.DeleteTemplate(tplName), store.ErrNotFound))

	toolsDir := filepath.Join(root, "tools")
	assert.NilError(t, os.MkdirAll(toolsDir, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(toolsDir, "aider.yaml"), []byte(
		"apiVersion: cago/v1\nkind: Tool\nname: aider\nscript: pipx install aider-chat\n"), 0o644))
	assert.NilError(t, os.WriteFile(filepath.Join(toolsDir, "notes.txt"), []byte("ignored"), 0o644))
	tools, problems := s.ListTools()
	assert.Equal(t, len(problems), 0)
	assert.Equal(t, len(tools), 1)
	assert.Equal(t, tools[0].Name.String(), "aider")
}

// A Template's file comes back as written, leaving out what it does not set.
func TestLoadTemplateFile(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	text := "apiVersion: cago/v1\nkind: Template\nname: offline\n# no network\negress:\n  mode: offline\n"
	dir := filepath.Join(root, "templates")
	assert.NilError(t, os.MkdirAll(dir, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "offline.yaml"), []byte(text), 0o644))
	name, err := domain.ParseTemplateName("offline")
	assert.NilError(t, err)

	tpl, data, err := s.LoadTemplateFile(name)

	assert.NilError(t, err)
	assert.Equal(t, string(data), text)
	assert.Equal(t, tpl.Machine.Egress.Mode(), domain.EgressOffline)

	ghost, err := domain.ParseTemplateName("ghost")
	assert.NilError(t, err)
	_, _, err = s.LoadTemplateFile(ghost)
	assert.Assert(t, errors.Is(err, store.ErrNotFound))
}

func TestOpen_RequiresAnAbsoluteRoot(t *testing.T) {
	t.Parallel()
	_, err := store.Open("relative/dir")
	assert.Assert(t, err != nil)
}

func TestEmptyStoreListsNothing(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)
	machines, problems := s.ListMachines()
	assert.Equal(t, len(machines)+len(problems), 0)
	tools, problems := s.ListTools()
	assert.Equal(t, len(tools)+len(problems), 0)
}

func TestSettings(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	settings, err := s.LoadSettings()
	assert.NilError(t, err, "no settings.yaml means the defaults")
	assert.Equal(t, len(settings.ImageMirrors), 0)

	assert.NilError(t, os.WriteFile(filepath.Join(root, "settings.yaml"), []byte(
		"apiVersion: cago/v1\nkind: Settings\nimageMirrors: [https://mirror.example/cago/]\n"), 0o644))
	settings, err = s.LoadSettings()
	assert.NilError(t, err)
	assert.DeepEqual(t, settings.ImageMirrors, []string{"https://mirror.example/cago/"})

	assert.NilError(t, os.WriteFile(filepath.Join(root, "settings.yaml"), []byte("kind: Nonsense\n"), 0o644))
	_, err = s.LoadSettings()
	assert.ErrorContains(t, err, "settings.yaml")
}

func TestVersions_ChangeWithTheFile(t *testing.T) {
	t.Parallel()
	s, root := newStore(t)
	m := machine(t, "work")
	v0, err := s.CreateMachine(m, nil)
	assert.NilError(t, err)

	_, v1, err := s.LoadMachineVersion(m.Name)
	assert.NilError(t, err)
	assert.Assert(t, v1 != "")
	assert.Equal(t, v1, v0, "Create returns the version of what it wrote")
	_, again, err := s.LoadMachineVersion(m.Name)
	assert.NilError(t, err)
	assert.Equal(t, again, v1, "the same file, the same version")

	m.DisplayName = "changed"
	saved, err := s.SaveMachine(m, nil)
	assert.NilError(t, err)
	assert.Assert(t, saved != v1)
	_, loaded, err := s.LoadMachineVersion(m.Name)
	assert.NilError(t, err)
	assert.Equal(t, loaded, saved, "Save returns the version of what it wrote")

	path := filepath.Join(root, "machines", "work", "machine.yaml")
	data, err := os.ReadFile(path)
	assert.NilError(t, err)
	assert.NilError(t, os.WriteFile(path, append(data, "# edited by hand\n"...), 0o644))
	_, edited, err := s.LoadMachineVersion(m.Name)
	assert.NilError(t, err)
	assert.Assert(t, edited != saved, "an edit by hand changes it too")

	id := identity(t, "team")
	icreated, err := s.CreateIdentity(id, nil)
	assert.NilError(t, err)
	_, iv, err := s.LoadIdentityVersion(id.Name)
	assert.NilError(t, err)
	assert.Equal(t, iv, icreated)
	id.Git.Email = "a@example.com"
	isaved, err := s.SaveIdentity(id, nil)
	assert.NilError(t, err)
	assert.Assert(t, isaved != iv)

	_, sv, err := s.LoadSettingsVersion()
	assert.NilError(t, err)
	assert.Assert(t, sv != "", "no settings.yaml has a version too")
	ssaved, err := s.SaveSettings(domain.Settings{ImageMirrors: []string{"https://mirror.example/cago/"}}, nil)
	assert.NilError(t, err)
	assert.Assert(t, ssaved != sv)
	_, sloaded, err := s.LoadSettingsVersion()
	assert.NilError(t, err)
	assert.Equal(t, sloaded, ssaved)
}
