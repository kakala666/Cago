// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package store keeps Cago's configuration files in the data directory
// (docs/ARCHITECTURE.md §5):
//
//	machines/<name>/machine.yaml
//	identities/<name>/identity.yaml
//	templates/<name>.yaml
//	tools/<name>.yaml
//	settings.yaml
package store

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kakala666/cago/internal/atomicfile"
	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

// ErrNotFound and ErrExists are the domain's sentinel errors, re-exported for callers.
var (
	ErrNotFound = domain.ErrNotFound
	ErrExists   = domain.ErrExists
)

// NameMismatchError reports a file whose name field differs from its directory
// or file name, e.g. after a directory was copied by hand.
type NameMismatchError struct {
	Dir    string
	InFile string
}

func (e *NameMismatchError) Error() string {
	return fmt.Sprintf("%q is named %q inside its file; the names must match", e.Dir, e.InFile)
}

// Problem is a file that could not be loaded while listing.
type Problem = domain.LoadProblem

// Store reads and writes configuration files under a data directory.
type Store struct {
	root string
}

// Open returns a Store rooted at the absolute directory root. Directories are
// created on demand.
func Open(root string) (*Store, error) {
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("data directory %q must be absolute", root)
	}
	if _, err := domain.ParseHostPath(root); err != nil {
		return nil, err
	}
	return &Store{root: root}, nil
}

const (
	machineFile  = "machine.yaml"
	identityFile = "identity.yaml"
	settingsFile = "settings.yaml"
)

// The files keep what the user wrote (docs/ARCHITECTURE.md §5): a file
// given as text is stored as written, its lines only made to end in "\n";
// a change made by Cago is written into the file in place
// (config.EditMachine), and a new file Cago makes writes only what is set.
// The defaults are filled in when a file is read, not written into it.

// CreateMachine stores a new Machine m and returns the version of its file;
// it fails with ErrExists if the name is taken. text is m as written: the
// machine.yaml it was read from, stored as written, or the Template file
// it was made from, kept but for what m changes in it. With no text, the
// file writes only what m sets beyond the defaults.
func (s *Store) CreateMachine(m domain.Machine, text []byte) (string, error) {
	data, err := config.EditMachine(text, m)
	if err != nil {
		return "", err
	}
	data = config.Normalize(data)
	return written(data, s.create(s.path("machines", m.Name.String()), machineFile, data))
}

// SaveMachine saves m, an existing Machine, and returns the version of its
// file; it fails with ErrNotFound if there is none. text is m as written,
// the machine.yaml it was read from, which replaces the file as written.
// With no text, m is written into the file, which changes only where m
// does.
func (s *Store) SaveMachine(m domain.Machine, text []byte) (string, error) {
	path := s.path("machines", m.Name.String(), machineFile)
	return s.save(path, domain.NotFound(domain.MachineEntry, m.Name.String()), text,
		func(text []byte) ([]byte, error) { return config.EditMachine(text, m) })
}

// LoadMachine reads a Machine.
func (s *Store) LoadMachine(name domain.MachineName) (domain.Machine, error) {
	m, _, err := s.LoadMachineVersion(name)
	return m, err
}

// LoadMachineVersion reads a Machine and the version of its file.
func (s *Store) LoadMachineVersion(name domain.MachineName) (domain.Machine, string, error) {
	m, _, version, err := s.LoadMachineFile(name)
	return m, version, err
}

// LoadMachineFile reads a Machine, its file as written and its version.
func (s *Store) LoadMachineFile(name domain.MachineName) (_ domain.Machine, data []byte, version string, _ error) {
	return loadNamed(domain.MachineEntry, s.path("machines", name.String(), machineFile), name.String(), config.ParseMachine,
		func(m domain.Machine) string { return m.Name.String() })
}

// save writes the file at path, which must exist, and returns its version:
// text as written, if any, else what edit makes of the file. A file edit
// leaves as it was is not written again. Without a file it fails with
// missing.
func (s *Store) save(path string, missing error, text []byte, edit func([]byte) ([]byte, error)) (string, error) {
	current, err := atomicfile.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", missing
	}
	if err != nil {
		return "", err
	}
	base := text
	if base == nil {
		base = current
	}
	data, err := edit(base)
	if err != nil {
		return "", err
	}
	if text == nil && bytes.Equal(data, current) {
		return versionOf(current), nil
	}
	data = config.Normalize(data)
	return written(data, writeAtomic(path, data))
}

// DeleteMachine removes a Machine's directory.
func (s *Store) DeleteMachine(name domain.MachineName) error {
	return removeDir(domain.MachineEntry, s.path("machines", name.String()))
}

// ListMachines loads every Machine, sorted by name. Files that cannot be
// loaded are reported as problems instead of failing the whole list.
func (s *Store) ListMachines() (machines []domain.Machine, problems []Problem) {
	return listDirs(s.path("machines"), func(dir string) (domain.Machine, error) {
		name, err := domain.ParseMachineName(dir)
		if err != nil {
			return domain.Machine{}, err
		}
		return s.LoadMachine(name)
	}, func(m domain.Machine) string { return m.Name.String() })
}

// CreateIdentity stores a new Identity id and returns the version of its
// file; it fails with ErrExists if the name is taken. text, if any, is id
// as written, stored as written; with none, the file writes only what id
// sets.
func (s *Store) CreateIdentity(id domain.Identity, text []byte) (string, error) {
	data, err := config.EditIdentity(text, id)
	if err != nil {
		return "", err
	}
	data = config.Normalize(data)
	return written(data, s.create(s.path("identities", id.Name.String()), identityFile, data))
}

// SaveIdentity saves an existing Identity and returns the version of its
// file, as SaveMachine does.
func (s *Store) SaveIdentity(id domain.Identity, text []byte) (string, error) {
	path := s.path("identities", id.Name.String(), identityFile)
	return s.save(path, domain.NotFound(domain.IdentityEntry, id.Name.String()), text,
		func(text []byte) ([]byte, error) { return config.EditIdentity(text, id) })
}

// LoadIdentity reads an Identity.
func (s *Store) LoadIdentity(name domain.IdentityName) (domain.Identity, error) {
	id, _, err := s.LoadIdentityVersion(name)
	return id, err
}

// LoadIdentityVersion reads an Identity and the version of its file.
func (s *Store) LoadIdentityVersion(name domain.IdentityName) (domain.Identity, string, error) {
	id, _, version, err := s.LoadIdentityFile(name)
	return id, version, err
}

// LoadIdentityFile reads an Identity, its file as written and its version.
func (s *Store) LoadIdentityFile(name domain.IdentityName) (_ domain.Identity, data []byte, version string, _ error) {
	return loadNamed(domain.IdentityEntry, s.path("identities", name.String(), identityFile), name.String(), config.ParseIdentity,
		func(id domain.Identity) string { return id.Name.String() })
}

// DeleteIdentity removes an Identity's directory, including the directories
// Cago manages for it.
func (s *Store) DeleteIdentity(name domain.IdentityName) error {
	return removeDir(domain.IdentityEntry, s.path("identities", name.String()))
}

// ListIdentities loads every Identity, sorted by name.
func (s *Store) ListIdentities() (identities []domain.Identity, problems []Problem) {
	return listDirs(s.path("identities"), func(dir string) (domain.Identity, error) {
		name, err := domain.ParseIdentityName(dir)
		if err != nil {
			return domain.Identity{}, err
		}
		return s.LoadIdentity(name)
	}, func(id domain.Identity) string { return id.Name.String() })
}

// SaveTemplate creates or replaces a user Template.
func (s *Store) SaveTemplate(t domain.Template) error {
	data, err := config.FormatTemplate(t)
	if err != nil {
		return err
	}
	dir := s.path("templates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, t.Name.String()+".yaml"), data)
}

// LoadTemplate reads a user Template.
func (s *Store) LoadTemplate(name domain.TemplateName) (domain.Template, error) {
	t, _, err := s.LoadTemplateFile(name)
	return t, err
}

// LoadTemplateFile reads a user Template and its file as written.
func (s *Store) LoadTemplateFile(name domain.TemplateName) (domain.Template, []byte, error) {
	t, data, _, err := loadNamed(domain.TemplateEntry, s.path("templates", name.String()+".yaml"), name.String(), config.ParseTemplate,
		func(t domain.Template) string { return t.Name.String() })
	if err != nil {
		return domain.Template{}, nil, err
	}
	return t, data, nil
}

// DeleteTemplate removes a user Template.
func (s *Store) DeleteTemplate(name domain.TemplateName) error {
	err := os.Remove(s.path("templates", name.String()+".yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return domain.NotFound(domain.TemplateEntry, name.String())
	}
	return err
}

// ListTemplates loads every user Template, sorted by name.
func (s *Store) ListTemplates() (templates []domain.Template, problems []Problem) {
	return listFiles(domain.TemplateEntry, s.path("templates"), config.ParseTemplate, func(t domain.Template) string { return t.Name.String() })
}

// ConfigDir is the configuration directory the store keeps its files in.
func (s *Store) ConfigDir() domain.HostPath {
	p, err := domain.ParseHostPath(s.root)
	if err != nil {
		panic(err) // unreachable: Open validated the absolute root
	}
	return p
}

// SaveSettings saves settings and returns the version of settings.yaml, as
// SaveMachine does; without a settings.yaml, one is made.
func (s *Store) SaveSettings(settings domain.Settings, text []byte) (string, error) {
	path := s.path(settingsFile)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		data, err := config.EditSettings(text, settings)
		if err != nil {
			return "", err
		}
		data = config.Normalize(data)
		return written(data, writeAtomic(path, data))
	}
	return s.save(path, fmt.Errorf("%s: %w", settingsFile, ErrNotFound), text,
		func(text []byte) ([]byte, error) { return config.EditSettings(text, settings) })
}

// LoadSettings reads settings.yaml; without one, the settings are the
// defaults.
func (s *Store) LoadSettings() (domain.Settings, error) {
	settings, _, err := s.LoadSettingsVersion()
	return settings, err
}

// LoadSettingsVersion reads settings.yaml and its version; without one, the
// settings are the defaults, and the version that of an empty file.
func (s *Store) LoadSettingsVersion() (domain.Settings, string, error) {
	settings, _, version, err := s.LoadSettingsFile()
	return settings, version, err
}

// LoadSettingsFile reads settings.yaml, as written, and its version;
// without one, the settings are the defaults, the file only its header and
// the version that of an empty file.
func (s *Store) LoadSettingsFile() (_ domain.Settings, data []byte, version string, _ error) {
	path := s.path(settingsFile)
	data, err := atomicfile.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		header, err := config.EditSettings(nil, domain.Settings{})
		return domain.Settings{}, header, versionOf(nil), err
	}
	if err != nil {
		return domain.Settings{}, nil, "", err
	}
	settings, err := config.ParseSettings(data)
	if err != nil {
		return domain.Settings{}, nil, "", fmt.Errorf("%s: %w", path, err)
	}
	return settings, data, versionOf(data), nil
}

// versionOf is the version of a configuration file with content data: a hash
// of it, so it changes whenever the file does, edits by hand included.
func versionOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

// written is the version of a file written with data, unless writing it
// failed with err.
func written(data []byte, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return versionOf(data), nil
}

// ListTools lists the user's Tool definitions in tools/, by name.
func (s *Store) ListTools() (tools []domain.ToolDefinition, problems []Problem) {
	return listFiles(domain.ToolEntry, s.path("tools"), config.ParseTool, func(d domain.ToolDefinition) string { return d.Name.String() })
}

func (s *Store) path(elem ...string) string {
	return filepath.Join(append([]string{s.root}, elem...)...)
}

// create makes dir (failing if it exists, which also serializes concurrent
// creations) and writes file into it.
func (s *Store) create(dir, file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s: %w", filepath.Base(dir), ErrExists)
		}
		return err
	}
	return writeAtomic(filepath.Join(dir, file), data)
}

// writeAtomic replaces the file at path, so readers never see it partially
// written.
func writeAtomic(path string, data []byte) error {
	return atomicfile.Write(path, data, 0o600)
}

// loadNamed reads and parses the file at path, which must be named want, and
// returns it with the file as written and its version. Without a file, the
// entry of kind named want is not found.
func loadNamed[T any](kind domain.EntryKind, path, want string, parse func([]byte) (T, error), nameOf func(T) string) (_ T, data []byte, version string, _ error) {
	var zero T
	data, err := atomicfile.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return zero, nil, "", domain.NotFound(kind, want)
	}
	if err != nil {
		return zero, nil, "", err
	}
	v, err := parse(data)
	if err != nil {
		return zero, nil, "", fmt.Errorf("%s: %w", path, err)
	}
	if got := nameOf(v); got != want {
		return zero, nil, "", &NameMismatchError{Dir: want, InFile: got}
	}
	return v, data, versionOf(data), nil
}

// removeDir removes dir, the directory of an entry of kind.
func removeDir(kind domain.EntryKind, dir string) error {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return domain.NotFound(kind, filepath.Base(dir))
	}
	return os.RemoveAll(dir)
}

func listDirs[T any](parent string, load func(dir string) (T, error), nameOf func(T) string) (items []T, problems []Problem) {
	entries, err := os.ReadDir(parent)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, []Problem{{Name: parent, Err: err}}
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		v, err := load(e.Name())
		if err != nil {
			problems = append(problems, Problem{Name: e.Name(), Err: err})
			continue
		}
		items = append(items, v)
	}
	slices.SortFunc(items, func(a, b T) int { return cmp.Compare(nameOf(a), nameOf(b)) })
	return items, problems
}

func listFiles[T any](kind domain.EntryKind, dir string, parse func([]byte) (T, error), nameOf func(T) string) (items []T, problems []Problem) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, []Problem{{Name: dir, Err: err}}
	}
	for _, e := range entries {
		base, isYAML := strings.CutSuffix(e.Name(), ".yaml")
		if e.IsDir() || !isYAML {
			continue
		}
		v, _, _, err := loadNamed(kind, filepath.Join(dir, e.Name()), base, parse, nameOf)
		if err != nil {
			problems = append(problems, Problem{Name: base, Err: err})
			continue
		}
		items = append(items, v)
	}
	slices.SortFunc(items, func(a, b T) int { return cmp.Compare(nameOf(a), nameOf(b)) })
	return items, problems
}
