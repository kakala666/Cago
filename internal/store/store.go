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

// CreateMachine stores a new Machine and returns the version of its file;
// it fails with ErrExists if the name is taken.
func (s *Store) CreateMachine(m domain.Machine) (string, error) {
	data, err := config.FormatMachine(m)
	if err != nil {
		return "", err
	}
	return written(data, s.create(s.path("machines", m.Name.String()), machineFile, data))
}

// SaveMachine updates an existing Machine and returns the version of its
// file; it fails with ErrNotFound if there is none.
func (s *Store) SaveMachine(m domain.Machine) (string, error) {
	data, err := config.FormatMachine(m)
	if err != nil {
		return "", err
	}
	return written(data, s.update(s.path("machines", m.Name.String()), machineFile, data))
}

// LoadMachine reads a Machine.
func (s *Store) LoadMachine(name domain.MachineName) (domain.Machine, error) {
	m, _, err := s.LoadMachineVersion(name)
	return m, err
}

// LoadMachineVersion reads a Machine and the version of its file.
func (s *Store) LoadMachineVersion(name domain.MachineName) (domain.Machine, string, error) {
	return loadNamed(s.path("machines", name.String(), machineFile), name.String(), config.ParseMachine,
		func(m domain.Machine) string { return m.Name.String() })
}

// DeleteMachine removes a Machine's directory.
func (s *Store) DeleteMachine(name domain.MachineName) error {
	return removeDir(s.path("machines", name.String()))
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

// CreateIdentity stores a new Identity and returns the version of its
// file; it fails with ErrExists if the name is taken.
func (s *Store) CreateIdentity(id domain.Identity) (string, error) {
	data, err := config.FormatIdentity(id)
	if err != nil {
		return "", err
	}
	return written(data, s.create(s.path("identities", id.Name.String()), identityFile, data))
}

// SaveIdentity updates an existing Identity and returns the version of its
// file.
func (s *Store) SaveIdentity(id domain.Identity) (string, error) {
	data, err := config.FormatIdentity(id)
	if err != nil {
		return "", err
	}
	return written(data, s.update(s.path("identities", id.Name.String()), identityFile, data))
}

// LoadIdentity reads an Identity.
func (s *Store) LoadIdentity(name domain.IdentityName) (domain.Identity, error) {
	id, _, err := s.LoadIdentityVersion(name)
	return id, err
}

// LoadIdentityVersion reads an Identity and the version of its file.
func (s *Store) LoadIdentityVersion(name domain.IdentityName) (domain.Identity, string, error) {
	return loadNamed(s.path("identities", name.String(), identityFile), name.String(), config.ParseIdentity,
		func(id domain.Identity) string { return id.Name.String() })
}

// DeleteIdentity removes an Identity's directory, including the directories
// Cago manages for it.
func (s *Store) DeleteIdentity(name domain.IdentityName) error {
	return removeDir(s.path("identities", name.String()))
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
	var data []byte
	t, _, err := loadNamed(s.path("templates", name.String()+".yaml"), name.String(),
		func(b []byte) (domain.Template, error) {
			data = b
			return config.ParseTemplate(b)
		},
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
		return fmt.Errorf("template %s: %w", name, ErrNotFound)
	}
	return err
}

// ListTemplates loads every user Template, sorted by name.
func (s *Store) ListTemplates() (templates []domain.Template, problems []Problem) {
	return listFiles(s.path("templates"), config.ParseTemplate, func(t domain.Template) string { return t.Name.String() })
}

// ConfigDir is the configuration directory the store keeps its files in.
func (s *Store) ConfigDir() domain.HostPath {
	p, err := domain.ParseHostPath(s.root)
	if err != nil {
		panic(err) // unreachable: Open validated the absolute root
	}
	return p
}

// SaveSettings writes settings.yaml and returns its version.
func (s *Store) SaveSettings(settings domain.Settings) (string, error) {
	data, err := config.FormatSettings(settings)
	if err != nil {
		return "", err
	}
	return written(data, writeAtomic(s.path(settingsFile), data))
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
	path := s.path(settingsFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.Settings{}, versionOf(nil), nil
	}
	if err != nil {
		return domain.Settings{}, "", err
	}
	settings, err := config.ParseSettings(data)
	if err != nil {
		return domain.Settings{}, "", fmt.Errorf("%s: %w", path, err)
	}
	return settings, versionOf(data), nil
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
	return listFiles(s.path("tools"), config.ParseTool, func(d domain.ToolDefinition) string { return d.Name.String() })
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

// update rewrites file in an existing dir.
func (s *Store) update(dir, file string, data []byte) error {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %w", filepath.Base(dir), ErrNotFound)
	}
	return writeAtomic(filepath.Join(dir, file), data)
}

// writeAtomic writes data to a temporary file next to path and renames it
// over path, so readers never see a partially written file.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// loadNamed reads and parses the file at path, which must be named want, and
// returns it with its version.
func loadNamed[T any](path, want string, parse func([]byte) (T, error), nameOf func(T) string) (_ T, version string, _ error) {
	var zero T
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return zero, "", fmt.Errorf("%s: %w", want, ErrNotFound)
	}
	if err != nil {
		return zero, "", err
	}
	v, err := parse(data)
	if err != nil {
		return zero, "", fmt.Errorf("%s: %w", path, err)
	}
	if got := nameOf(v); got != want {
		return zero, "", &NameMismatchError{Dir: want, InFile: got}
	}
	return v, versionOf(data), nil
}

func removeDir(dir string) error {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %w", filepath.Base(dir), ErrNotFound)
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

func listFiles[T any](dir string, parse func([]byte) (T, error), nameOf func(T) string) (items []T, problems []Problem) {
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
		v, _, err := loadNamed(filepath.Join(dir, e.Name()), base, parse, nameOf)
		if err != nil {
			problems = append(problems, Problem{Name: base, Err: err})
			continue
		}
		items = append(items, v)
	}
	slices.SortFunc(items, func(a, b T) int { return cmp.Compare(nameOf(a), nameOf(b)) })
	return items, problems
}
