// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"

	"github.com/kakala666/cago/internal/domain"
)

type identityFile struct {
	APIVersion  string   `yaml:"apiVersion"`
	Kind        string   `yaml:"kind"`
	Name        string   `yaml:"name"`
	Description string   `yaml:"description,omitempty"`
	Git         *gitFile `yaml:"git,omitempty"`
	SSH         *sshFile `yaml:"ssh,omitempty"`
	LayerFile   `yaml:",inline"`
}

type gitFile struct {
	UserName string `yaml:"userName,omitempty"`
	Email    string `yaml:"email,omitempty"`
}

type sshFile struct {
	Keys      []string `yaml:"keys,omitempty"`
	HostAgent bool     `yaml:"hostAgent,omitempty"`
}

// ParseIdentity parses and validates an identity.yaml document.
func ParseIdentity(data []byte) (domain.Identity, error) {
	var f identityFile
	if err := decode(data, "Identity", &f); err != nil {
		return domain.Identity{}, err
	}
	name, err := domain.ParseIdentityName(f.Name)
	if err != nil {
		return domain.Identity{}, fieldErr("name", err)
	}
	id := domain.Identity{Name: name, Description: f.Description}
	if f.Git != nil {
		id.Git = domain.GitConfig{UserName: f.Git.UserName, Email: f.Git.Email}
	}
	if f.SSH != nil {
		if len(f.SSH.Keys) > 0 && f.SSH.HostAgent {
			return domain.Identity{}, fieldErr("ssh", &ProblemError{Reason: "ssh-exclusive", msg: "use either keys or hostAgent, not both"})
		}
		id.SSH.HostAgent = f.SSH.HostAgent
		for i, k := range f.SSH.Keys {
			key, err := domain.ParseHostPath(k)
			if err != nil {
				return domain.Identity{}, fieldErr(fmt.Sprintf("ssh.keys[%d]", i), err)
			}
			id.SSH.Keys = append(id.SSH.Keys, key)
		}
	}
	if id.Layer, err = parseLayer(f.LayerFile); err != nil {
		return domain.Identity{}, err
	}
	if err := id.Validate(); err != nil {
		return domain.Identity{}, err
	}
	return id, nil
}
