// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/goccy/go-yaml"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

// IdentityRow is one Identity in a list of them, as the identity page and a
// Machine's settings show them.
type IdentityRow struct {
	Name string `json:"name"`
	// Description is free text for people, such as "公司账号"; empty when not set.
	Description string `json:"description"`
}

// IdentityDetail is an Identity's configuration as its page shows it, and
// the Machines bound to it. Secrets are names only: values are never read
// back.
type IdentityDetail struct {
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Git         GitSettings `json:"git"`
	// SSH's keys are host paths, as the host writes them.
	SSH SSHSettings `json:"ssh"`
	// Env is by name.
	Env              []EnvVar        `json:"env"`
	Secrets          []string        `json:"secrets"`
	Mounts           []IdentityMount `json:"mounts"`
	ProvisionScripts []Script        `json:"provisionScripts"`
	StartupScripts   []Script        `json:"startupScripts"`
	// Machines are the Machines bound to it, by name: while there are any,
	// it cannot be deleted.
	Machines []string `json:"machines"`
}

// GitSettings are the git user configured in the Machines; "" for unset.
type GitSettings struct {
	UserName string `json:"userName" yaml:"userName"`
	Email    string `json:"email" yaml:"email"`
}

// SSHSettings say which SSH keys the Machines may use through ssh-agent:
// the private keys at Keys, or, with HostAgent, those of the host's own
// ssh-agent. Not both.
type SSHSettings struct {
	Keys      []string `json:"keys" yaml:"keys"`
	HostAgent bool     `json:"hostAgent" yaml:"hostAgent"`
}

// EnvVar is an environment variable and its value.
type EnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// IdentityMount is one of an Identity's Mounts.
type IdentityMount struct {
	Host     string `json:"host"`
	Target   string `json:"target"`
	Writable bool   `json:"writable"`
	// Sync is set for a synced Mount, unset for a shared one.
	Sync bool `json:"sync"`
}

// Script is a Provision or Startup Script.
type Script struct {
	Content string `json:"content"`
	AsRoot  bool   `json:"asRoot"`
}

// IdentitySettings are the parts of an Identity's configuration the form
// edits, named and nested as in identity.yaml, as MachineSettings are.
// Secrets are not edited as text: SetSecret and DeleteSecret change them,
// and the form shows the names.
type IdentitySettings struct {
	Description string      `json:"description" yaml:"description"`
	Git         GitSettings `json:"git" yaml:"git"`
	SSH         SSHSettings `json:"ssh" yaml:"ssh"`
	Secrets     []string    `json:"secrets" yaml:"secrets"`
}

// IdentityConfig is an Identity's configuration, to edit, as MachineConfig
// is a Machine's.
type IdentityConfig struct {
	YAML     string           `json:"yaml"`
	Settings IdentitySettings `json:"settings"`
	Version  string           `json:"version"`
}

// SecretChange is what setting or deleting a Secret did to the
// configuration it is declared in: the Secrets it declares now, and the
// version it is at, which an editor of it goes on from.
type SecretChange struct {
	Secrets []string `json:"secrets"`
	Version string   `json:"version"`
}

// IdentityService serves the Identities.
type IdentityService struct {
	b      *Backend
	picker FolderPicker
}

// NewIdentityService returns the identity service on b, choosing SSH keys
// with picker.
func NewIdentityService(b *Backend, picker FolderPicker) *IdentityService {
	return &IdentityService{b: b, picker: picker}
}

// List lists the Identities, in cagod's order.
func (s *IdentityService) List(ctx context.Context) ([]IdentityRow, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := c.ListIdentities(ctx, &cagov1.ListIdentitiesRequest{})
	if err != nil {
		return nil, s.b.uiError(err)
	}
	rows := make([]IdentityRow, 0, len(resp.GetIdentities()))
	for _, id := range resp.GetIdentities() {
		rows = append(rows, IdentityRow{Name: id.GetName(), Description: id.GetDescription()})
	}
	return rows, nil
}

// Detail returns the named Identity's configuration and the Machines bound
// to it.
func (s *IdentityService) Detail(ctx context.Context, name string) (IdentityDetail, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return IdentityDetail{}, err
	}
	resp, err := c.GetIdentityConfig(ctx, &cagov1.GetIdentityConfigRequest{Name: name})
	if err != nil {
		return IdentityDetail{}, s.b.uiErrorAbout(err, name)
	}
	id, err := config.ParseIdentity([]byte(resp.GetYaml()))
	if err != nil {
		return IdentityDetail{}, s.b.uiError(err)
	}
	machines, err := c.ListMachines(ctx, &cagov1.ListMachinesRequest{})
	if err != nil {
		return IdentityDetail{}, s.b.uiError(err)
	}
	d := IdentityDetail{
		Name:             id.Name.String(),
		Description:      id.Description,
		Git:              GitSettings{UserName: id.Git.UserName, Email: id.Git.Email},
		SSH:              SSHSettings{Keys: []string{}, HostAgent: id.SSH.HostAgent},
		Env:              []EnvVar{},
		Secrets:          append([]string{}, id.Layer.Secrets...),
		Mounts:           []IdentityMount{},
		ProvisionScripts: scripts(id.Layer.ProvisionScripts),
		StartupScripts:   scripts(id.Layer.StartupScripts),
		Machines:         []string{},
	}
	for _, k := range id.SSH.Keys {
		d.SSH.Keys = append(d.SSH.Keys, k.String())
	}
	for k, v := range id.Layer.Env {
		d.Env = append(d.Env, EnvVar{Name: k, Value: v})
	}
	slices.SortFunc(d.Env, func(a, b EnvVar) int { return cmp.Compare(a.Name, b.Name) })
	for _, m := range id.Layer.Mounts {
		d.Mounts = append(d.Mounts, IdentityMount{Host: m.Host.String(), Target: m.Target.String(), Writable: m.Writable, Sync: m.Sync})
	}
	for _, m := range machines.GetMachines() {
		if m.GetIdentity() == d.Name {
			d.Machines = append(d.Machines, m.GetName())
		}
	}
	slices.Sort(d.Machines)
	return d, nil
}

func scripts(in []domain.Script) []Script {
	out := make([]Script, 0, len(in))
	for _, sc := range in {
		out = append(out, Script{Content: sc.Content, AsRoot: sc.AsRoot})
	}
	return out
}

// Config returns the named Identity's configuration, to edit.
func (s *IdentityService) Config(ctx context.Context, name string) (IdentityConfig, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return IdentityConfig{}, err
	}
	resp, err := c.GetIdentityConfig(ctx, &cagov1.GetIdentityConfigRequest{Name: name})
	if err != nil {
		return IdentityConfig{}, s.b.uiErrorAbout(err, name)
	}
	settings, err := s.YAMLToSettings(resp.GetYaml())
	if err != nil {
		return IdentityConfig{}, err
	}
	return IdentityConfig{YAML: resp.GetYaml(), Settings: settings, Version: resp.GetVersion()}, nil
}

// YAMLToSettings reads the form's part of an identity.yaml text. A text
// cagod would refuse fails with the field and the line it is about.
func (s *IdentityService) YAMLToSettings(text string) (IdentitySettings, error) {
	id, err := config.ParseIdentity([]byte(text))
	if err != nil {
		return IdentitySettings{}, s.b.configError(err, text)
	}
	data, err := config.FormatIdentity(id)
	if err != nil {
		return IdentitySettings{}, s.b.uiError(err)
	}
	var settings IdentitySettings
	if err := yaml.Unmarshal(data, &settings); err != nil {
		return IdentitySettings{}, s.b.uiError(err)
	}
	if settings.Secrets == nil {
		settings.Secrets = []string{}
	}
	return settings, nil
}

// SettingsToYAML writes settings into the identity.yaml text and returns
// the result, text as written but where the settings change it, as
// MachineService.SettingsToYAML does. A setting cagod would refuse fails
// with its field.
func (s *IdentityService) SettingsToYAML(text string, settings IdentitySettings) (string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		if _, parseErr := config.ParseIdentity([]byte(text)); parseErr != nil {
			err = parseErr
		}
		return "", s.b.configError(err, text)
	}
	form, err := asMap(settings)
	if err != nil {
		return "", s.b.uiError(err)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	merge(doc, form)
	merged, err := yaml.Marshal(doc)
	if err != nil {
		return "", s.b.uiError(err)
	}
	id, err := config.ParseIdentity(merged)
	if err != nil {
		return "", s.b.configError(err, string(merged))
	}
	out, err := config.EditIdentity([]byte(text), id)
	if err != nil {
		return "", s.b.configError(err, text)
	}
	return string(out), nil
}

// Save replaces the named Identity's configuration with the identity.yaml
// text, if it is still at version (code config-changed if not; "" not to
// check), and returns the version it is at now, as MachineService.SaveConfig
// does. The text must name the Identity (code identity-renamed).
func (s *IdentityService) Save(ctx context.Context, name, text, version string) (string, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return "", err
	}
	// The API replaces the Identity the text names: another name would
	// overwrite another Identity.
	local, localErr := config.ParseIdentity([]byte(text))
	if localErr == nil && local.Name.String() != name {
		return "", &ServiceError{
			Code: CodeIdentityRenamed, Message: s.b.printer().T("error.machine-renamed", name),
			Field: "name", Line: config.FieldLine([]byte(text), "name"),
		}
	}
	resp, err := c.ApplyIdentityConfig(ctx, &cagov1.ApplyIdentityConfigRequest{Yaml: text, Version: version})
	if err != nil {
		return "", withLine(s.b.uiErrorAbout(err, name), text, localErr)
	}
	return resp.GetVersion(), nil
}

// Delete deletes the named Identity. One still bound to Machines is not
// deleted (code identity-in-use).
func (s *IdentityService) Delete(ctx context.Context, name string) error {
	c, err := s.b.client(ctx)
	if err != nil {
		return err
	}
	if _, err := c.DeleteIdentity(ctx, &cagov1.DeleteIdentityRequest{Name: name}); err != nil {
		return s.b.uiErrorAbout(err, name)
	}
	return nil
}

// SetSecret stores the value of the Identity's Secret name, adding it or
// replacing the value it had, and declares it in the configuration.
func (s *IdentityService) SetSecret(ctx context.Context, identity, name, value string) (SecretChange, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return SecretChange{}, err
	}
	resp, err := c.SetSecret(ctx, &cagov1.SetSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Identity{Identity: identity}},
		Name:  name, Value: value,
	})
	if err != nil {
		return SecretChange{}, s.b.uiErrorAbout(err, identity)
	}
	return secretChange(resp.GetSecrets(), resp.GetVersion()), nil
}

// DeleteSecret removes the Identity's Secret name, its value and its
// declaration.
func (s *IdentityService) DeleteSecret(ctx context.Context, identity, name string) (SecretChange, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return SecretChange{}, err
	}
	resp, err := c.DeleteSecret(ctx, &cagov1.DeleteSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Identity{Identity: identity}},
		Name:  name,
	})
	if err != nil {
		return SecretChange{}, s.b.uiErrorAbout(err, name)
	}
	return secretChange(resp.GetSecrets(), resp.GetVersion()), nil
}

func secretChange(names []string, version string) SecretChange {
	return SecretChange{Secrets: append([]string{}, names...), Version: version}
}

// ChooseSSHKey asks the user for an SSH private key with the system's
// dialog, opened where current, the key's path so far, is, or else in the
// user's .ssh folder. It returns "" when the user cancels.
func (s *IdentityService) ChooseSSHKey(_ context.Context, current string) (string, error) {
	start := ""
	if current != "" {
		start = filepath.Dir(current)
	} else if home, err := os.UserHomeDir(); err == nil {
		start = home
		if st, err := os.Stat(filepath.Join(home, ".ssh")); err == nil && st.IsDir() {
			start = filepath.Join(home, ".ssh")
		}
	}
	path, err := s.picker.ChooseFile(s.b.printer().T("identity.choose-ssh-key"), start)
	if err != nil {
		return "", s.b.uiError(err)
	}
	return path, nil
}
