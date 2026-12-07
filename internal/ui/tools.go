// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"cmp"
	"context"
	"slices"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// ToolRow is one Tool in the list of them.
type ToolRow struct {
	Name    string `json:"name"`
	BuiltIn bool   `json:"builtIn"`
	// Description is in English, or the only text a user's file has;
	// DescriptionZh is in Chinese, "" when there is none (then show
	// Description).
	Description   string `json:"description"`
	DescriptionZh string `json:"descriptionZh"`
	// Default is set for a Tool installed unless the Machine opts out.
	Default bool `json:"default"`
	// Preinstalled is set for a Tool the Golden Image has, at its default
	// version.
	Preinstalled bool `json:"preinstalled"`
	// Updatable is set for a Tool updated at every start.
	Updatable bool `json:"updatable"`
	// Versions are those to choose from, the default first; none for a Tool
	// without versions.
	Versions []string `json:"versions"`
	// Requires are the Tools it needs, which come with it.
	Requires []string `json:"requires"`
}

// ToolList is the Tools, and the files that could not be read as one.
type ToolList struct {
	Tools    []ToolRow     `json:"tools"`
	Problems []LoadProblem `json:"problems"`
}

// ToolDetail is a Tool as its page shows it: its row, and the Machines that
// get it when they next start.
type ToolDetail struct {
	ToolRow
	// Machines are the Machines that get it, by name.
	Machines []ToolMachine `json:"machines"`
	// Unresolved are the Machines whose Tools could not be worked out, as
	// one selecting a Tool no longer defined, by name.
	Unresolved []string `json:"unresolved"`
}

// ToolMachine is a Machine that gets a Tool, the version it gets and why.
type ToolMachine struct {
	Machine string `json:"machine"`
	Version string `json:"version,omitempty"`
	// Source is the main reason, the first of Sources.
	Source  ToolSource   `json:"source"`
	Sources []ToolSource `json:"sources"`
}

// ToolService serves the Tools.
type ToolService struct {
	b        *Backend
	machines *MachineService
}

// NewToolService returns the tool service on b.
func NewToolService(b *Backend) *ToolService {
	return &ToolService{b: b, machines: &MachineService{b: b}}
}

// List lists the Tools Machines can install, in cagod's order.
func (s *ToolService) List(ctx context.Context) (ToolList, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return ToolList{}, err
	}
	resp, err := c.ListTools(ctx, &cagov1.ListToolsRequest{})
	if err != nil {
		return ToolList{}, s.b.uiError(err)
	}
	out := ToolList{Tools: make([]ToolRow, 0, len(resp.GetTools())), Problems: loadProblems(resp.GetProblems())}
	for _, t := range resp.GetTools() {
		out.Tools = append(out.Tools, toolRow(t))
	}
	return out, nil
}

// Detail returns the named Tool and the Machines that get it.
func (s *ToolService) Detail(ctx context.Context, name string) (ToolDetail, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return ToolDetail{}, err
	}
	resp, err := c.ListTools(ctx, &cagov1.ListToolsRequest{})
	if err != nil {
		return ToolDetail{}, s.b.uiError(err)
	}
	i := slices.IndexFunc(resp.GetTools(), func(t *cagov1.ToolSummary) bool { return t.GetName() == name })
	if i < 0 {
		return ToolDetail{}, &ServiceError{Code: "not-found", Message: s.b.printer().T("error.not-found.tool", name)}
	}
	machines, err := c.ListMachines(ctx, &cagov1.ListMachinesRequest{})
	if err != nil {
		return ToolDetail{}, s.b.uiError(err)
	}
	d := ToolDetail{ToolRow: toolRow(resp.GetTools()[i]), Machines: []ToolMachine{}, Unresolved: []string{}}
	for _, m := range machines.GetMachines() {
		tools, uiErr := s.machines.installedTools(ctx, c, m.GetName())
		switch {
		case uiErr == nil:
		case uiErr.Code == CodeCagodUnavailable || uiErr.Code == CodeCanceled:
			return ToolDetail{}, uiErr
		case uiErr.Code == "not-found":
			continue // deleted since it was listed
		default:
			d.Unresolved = append(d.Unresolved, m.GetName())
			continue
		}
		for _, t := range tools {
			if t.Name == name {
				d.Machines = append(d.Machines, ToolMachine{
					Machine: m.GetName(), Version: t.Version, Source: t.Source, Sources: t.Sources,
				})
			}
		}
	}
	slices.SortFunc(d.Machines, func(a, b ToolMachine) int { return cmp.Compare(a.Machine, b.Machine) })
	slices.Sort(d.Unresolved)
	return d, nil
}

func toolRow(t *cagov1.ToolSummary) ToolRow {
	return ToolRow{
		Name: t.GetName(), BuiltIn: t.GetBuiltIn(),
		Description: t.GetDescription(), DescriptionZh: t.GetDescriptionZh(),
		Default: t.GetDefault(), Preinstalled: t.GetPreinstalled(), Updatable: t.GetUpdatable(),
		Versions: append([]string{}, t.GetVersions()...), Requires: append([]string{}, t.GetRequires()...),
	}
}
