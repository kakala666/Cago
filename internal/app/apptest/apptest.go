// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package apptest provides small in-memory implementations of the app
// interfaces for tests. The Runtime fake lives in internal/runtime/fake.
package apptest

import (
	"context"
	"fmt"
	"maps"
	"sync"

	"github.com/kakala666/cago/internal/domain"
)

// Secrets is an in-memory credential store keyed by "origin/owner/name".
type Secrets struct {
	mu   sync.Mutex
	m    map[string]string
	fail error
}

// NewSecrets returns an empty Secrets.
func NewSecrets() *Secrets { return &Secrets{m: map[string]string{}} }

// Fail makes every later operation fail with err, as when the host
// credential store cannot be reached.
func (s *Secrets) Fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = err
}

func key(origin domain.SecretOrigin, owner, name string) string {
	return fmt.Sprintf("%s/%s/%s", origin, owner, name)
}

// Secret returns a stored value or domain.ErrNotFound.
func (s *Secrets) Secret(_ context.Context, origin domain.SecretOrigin, owner, name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return "", s.fail
	}
	v, ok := s.m[key(origin, owner, name)]
	if !ok {
		return "", domain.ErrNotFound
	}
	return v, nil
}

// SetSecret stores a value.
func (s *Secrets) SetSecret(_ context.Context, origin domain.SecretOrigin, owner, name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return s.fail
	}
	s.m[key(origin, owner, name)] = value
	return nil
}

// DeleteSecret removes a value or returns domain.ErrNotFound.
func (s *Secrets) DeleteSecret(_ context.Context, origin domain.SecretOrigin, owner, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return s.fail
	}
	k := key(origin, owner, name)
	if _, ok := s.m[k]; !ok {
		return domain.ErrNotFound
	}
	delete(s.m, k)
	return nil
}

// All returns a copy of every stored "origin/owner/name" → value.
func (s *Secrets) All() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.m)
}

// Image always returns the same test image.
type Image struct{}

// Image returns a fixed x86_64 image of the kind asked for.
func (Image) Image(_ context.Context, kind domain.ImageKind) (domain.Image, error) {
	return domain.Image{
		Location: "https://images.example.invalid/release/debian13-" + string(kind) + ".qcow2",
		Path:     "release/debian13-" + string(kind) + ".qcow2",
		Arch:     "x86_64", Digest: "sha256:00", Kind: kind,
	}, nil
}

// Host is a host in China using Chinese, with home C:\Users\me,
// FreeMemory available (zero: unknown) and Checks as its Host Checks.
type Host struct {
	FreeMemory domain.Size
	Checks     []domain.HostCheck
}

// Check returns Checks.
func (h Host) Check(context.Context) []domain.HostCheck { return h.Checks }

// AvailableMemory returns FreeMemory, unknown if zero.
func (h Host) AvailableMemory() (domain.Size, bool) { return h.FreeMemory, h.FreeMemory.Bytes() > 0 }

// Language returns zh_CN.UTF-8.
func (Host) Language() domain.Language { return must(domain.ParseLanguage("zh_CN")) }

// Timezone returns Asia/Shanghai.
func (Host) Timezone() domain.Timezone { return must(domain.ParseTimezone("Asia/Shanghai")) }

// HomeDir returns C:/Users/me.
func (Host) HomeDir() domain.HostPath { return must(domain.ParseHostPath("C:/Users/me")) }

// Catalog has the Tools below and one Template, claude-code-dev.
type Catalog struct{}

// Templates returns the test Template, which adds the claude-code Tool.
func (Catalog) Templates() ([]domain.Template, error) {
	m := domain.NewMachine(domain.MachineName{})
	m.Tools = []domain.ToolSelection{{Name: must(domain.ParseToolName("claude-code"))}}
	return []domain.Template{{
		Name:        must(domain.ParseTemplateName("claude-code-dev")),
		Description: domain.Description{English: "Claude Code development", Chinese: "Claude Code 开发环境"},
		Machine:     m,
	}}, nil
}

// TemplateYAML is the file of the test Template, as TemplateFile returns it.
const TemplateYAML = `apiVersion: cago/v1
kind: Template
name: claude-code-dev
description:
  en: Claude Code development
  zh: Claude Code 开发环境
tools:
  - claude-code
`

// TemplateFile returns the test Template with its file, TemplateYAML.
func (c Catalog) TemplateFile(name domain.TemplateName) (domain.Template, []byte, error) {
	templates, _ := c.Templates()
	for _, t := range templates {
		if t.Name == name {
			return t, []byte(TemplateYAML), nil
		}
	}
	return domain.Template{}, nil, fmt.Errorf("template %s: %w", name, domain.ErrNotFound)
}

// Tools returns three default Tools, cjk-fonts, git and node (versions 24 and
// 22), and two optional ones, bun and claude-code (which requires node and
// has an update); all download what the image lacks.
func (Catalog) Tools() ([]domain.ToolDefinition, error) {
	return []domain.ToolDefinition{
		{Name: must(domain.ParseToolName("bun")), NeedsNetwork: true, Script: "install bun"},
		{
			Name: must(domain.ParseToolName("cjk-fonts")), Description: domain.Description{English: "CJK fonts", Chinese: "中日韩字体"},
			Default: true, AsRoot: true, NeedsNetwork: true, Script: "install fonts",
		},
		{
			Name: must(domain.ParseToolName("claude-code")), NeedsNetwork: true, Script: "npm i -g claude",
			Requires: []domain.ToolName{must(domain.ParseToolName("node"))}, Update: "npm i -g claude@latest",
		},
		{Name: must(domain.ParseToolName("git")), Default: true, AsRoot: true, NeedsNetwork: true, Script: "install git"},
		{
			Name: must(domain.ParseToolName("node")), Versions: []string{"24", "22"}, Default: true,
			AsRoot: true, NeedsNetwork: true, Script: "install node $VERSION",
		},
	}, nil
}

// must unwraps fixture values, which never fail.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
