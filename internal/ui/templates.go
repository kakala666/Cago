// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"cmp"
	"context"
	"slices"

	"github.com/goccy/go-yaml"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

// TemplateRow is one Template in the list of them.
type TemplateRow struct {
	Name    string `json:"name"`
	BuiltIn bool   `json:"builtIn"`
	// Description and DescriptionZh are as TemplateConfig's.
	Description   string `json:"description"`
	DescriptionZh string `json:"descriptionZh"`
	// Tools are the Tools it selects, by name.
	Tools []string `json:"tools"`
}

// TemplateList is the Templates, and the files that could not be read as
// one.
type TemplateList struct {
	Templates []TemplateRow `json:"templates"`
	Problems  []LoadProblem `json:"problems"`
}

// LoadProblem is a user's file that could not be read: its name and why, as
// cagod says it.
type LoadProblem struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

func loadProblems(in []*cagov1.LoadProblem) []LoadProblem {
	out := make([]LoadProblem, 0, len(in))
	for _, p := range in {
		out = append(out, LoadProblem{Name: p.GetName(), Message: p.GetMessage()})
	}
	return out
}

// TemplateConfig is a Template's whole configuration, as the template page
// shows it.
type TemplateConfig struct {
	Name    string `json:"name"`
	BuiltIn bool   `json:"builtIn"`
	// Description is in English, or the only text a user's file has;
	// DescriptionZh is in Chinese, "" when there is none (then show
	// Description).
	Description   string `json:"description"`
	DescriptionZh string `json:"descriptionZh"`
	// YAML is the Template's file as written: what it does not set is not
	// in it.
	YAML string `json:"yaml"`
	// SetFields are the fields the Template sets, as machine.yaml paths
	// ("resources.cpus", "egress.mode", "tools"), sorted; the rest of
	// Machine are the defaults.
	SetFields []string `json:"setFields"`
	// Machine is the configuration a Machine made from it gets.
	Machine TemplateMachine `json:"machine"`
}

// TemplateMachine is the configuration of a Machine made from a Template,
// shaped as a Machine's details.
type TemplateMachine struct {
	// Identity is the Identity the Template suggests, "" for none.
	Identity     string       `json:"identity,omitempty"`
	Resources    Resources    `json:"resources"`
	Image        ImageKind    `json:"image"`
	Egress       Egress       `json:"egress"`
	HostAccess   []int        `json:"hostAccess"`
	DefaultTools bool         `json:"defaultTools"`
	Tools        []ToolChoice `json:"tools"`
	// Ports are the Port Forward rules, by port in the Machine.
	Ports []PortForward `json:"ports"`
	// Mounts are the Template's own, without the suggested Identity's.
	Mounts []Mount `json:"mounts"`
}

// NewMachineConfig is a new Machine's configuration made from a Template,
// for the new-machine wizard to fill its form with.
type NewMachineConfig struct {
	// YAML is the whole machine.yaml, naming the Machine, ready to create
	// it from.
	YAML     string          `json:"yaml"`
	Settings MachineSettings `json:"settings"`
	// DroppedIdentity is the Identity the Template suggests, left out
	// because there is none of that name here; "" when none was.
	DroppedIdentity string `json:"droppedIdentity,omitempty"`
}

// TemplateService serves the Templates.
type TemplateService struct {
	b        *Backend
	machines *MachineService
}

// NewTemplateService returns the template service on b.
func NewTemplateService(b *Backend) *TemplateService {
	return &TemplateService{b: b, machines: &MachineService{b: b}}
}

// List lists the built-in and the user's Templates, in cagod's order.
func (s *TemplateService) List(ctx context.Context) (TemplateList, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return TemplateList{}, err
	}
	resp, err := c.ListTemplates(ctx, &cagov1.ListTemplatesRequest{})
	if err != nil {
		return TemplateList{}, s.b.uiError(err)
	}
	out := TemplateList{
		Templates: make([]TemplateRow, 0, len(resp.GetTemplates())),
		Problems:  loadProblems(resp.GetProblems()),
	}
	for _, t := range resp.GetTemplates() {
		out.Templates = append(out.Templates, TemplateRow{
			Name: t.GetName(), BuiltIn: t.GetBuiltIn(),
			Description: t.GetDescription(), DescriptionZh: t.GetDescriptionZh(),
			Tools: append([]string{}, t.GetTools()...),
		})
	}
	return out, nil
}

// Config returns the named Template's configuration: a user's, or else the
// built-in one, as the list of Templates has them.
func (s *TemplateService) Config(ctx context.Context, name string) (TemplateConfig, error) {
	tpl, resp, err := s.template(ctx, name)
	if err != nil {
		return TemplateConfig{}, err
	}
	set, err := setFields(resp.GetYaml())
	if err != nil {
		return TemplateConfig{}, s.b.uiError(err)
	}
	return TemplateConfig{
		Name: tpl.Name.String(), BuiltIn: resp.GetBuiltIn(),
		Description: tpl.Description.English, DescriptionZh: tpl.Description.Chinese,
		YAML: resp.GetYaml(), SetFields: set, Machine: s.templateMachine(tpl.Machine),
	}, nil
}

// NewMachine returns the configuration of a new Machine named machine made
// from the named Template, as creating it from the Template would make it;
// template "" is a blank Machine, with the defaults. An Identity the
// Template suggests that this host does not have is left out, and
// DroppedIdentity names it. An invalid name fails with field "name".
func (s *TemplateService) NewMachine(ctx context.Context, template, machine string) (NewMachineConfig, error) {
	name, err := domain.ParseMachineName(machine)
	if err != nil {
		return NewMachineConfig{}, s.b.localError(err, "name")
	}
	m := domain.NewMachine(name)
	// The new file is made from the Template's, keeping what it writes as
	// it writes it; without one, it writes only the name.
	var text []byte
	if template != "" {
		tpl, resp, err := s.template(ctx, template)
		if err != nil {
			return NewMachineConfig{}, err
		}
		m, text = tpl.Instantiate(name), []byte(resp.GetYaml())
	}
	var out NewMachineConfig
	if m.Identity != nil {
		missing, err := s.identityMissing(ctx, m.Identity.String())
		if err != nil {
			return NewMachineConfig{}, err
		}
		if missing {
			out.DroppedIdentity, m.Identity = m.Identity.String(), nil
		}
	}
	data, err := config.EditMachine(text, m)
	if err != nil {
		return NewMachineConfig{}, s.b.uiError(err)
	}
	out.YAML = string(data)
	if out.Settings, err = s.machines.YAMLToSettings(out.YAML); err != nil {
		return NewMachineConfig{}, err
	}
	return out, nil
}

// template reads and parses the named Template.
func (s *TemplateService) template(ctx context.Context, name string) (domain.Template, *cagov1.GetTemplateConfigResponse, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return domain.Template{}, nil, err
	}
	resp, err := c.GetTemplateConfig(ctx, &cagov1.GetTemplateConfigRequest{Name: name})
	if err != nil {
		return domain.Template{}, nil, s.b.uiErrorAbout(err, name)
	}
	tpl, err := config.ParseTemplate([]byte(resp.GetYaml()))
	if err != nil {
		return domain.Template{}, nil, s.b.configError(err, resp.GetYaml())
	}
	return tpl, resp, nil
}

// identityMissing reports whether there is no Identity of that name.
func (s *TemplateService) identityMissing(ctx context.Context, name string) (bool, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return false, err
	}
	_, err = c.GetIdentityConfig(ctx, &cagov1.GetIdentityConfigRequest{Name: name})
	switch {
	case status.Code(err) == codes.NotFound:
		return true, nil
	case err != nil:
		return false, s.b.uiErrorAbout(err, name)
	}
	return false, nil
}

// templateMachine is a Template's Machine configuration, shaped as a
// Machine's details.
func (s *TemplateService) templateMachine(m domain.Machine) TemplateMachine {
	out := TemplateMachine{
		Resources: Resources{
			CPUs: m.Resources.CPUs, Memory: m.Resources.Memory.String(), Disk: m.Resources.Disk.String(),
		},
		Image:        ImageKind(cmp.Or(m.Image, domain.GoldenImage)),
		Egress:       Egress{Mode: EgressMode(m.Egress.Mode())},
		HostAccess:   []int{},
		DefaultTools: m.DefaultTools,
		Tools:        []ToolChoice{},
		Ports:        s.machines.portForwards(m.PortForwards, nil),
		Mounts:       mounts(nil, m.Layer),
	}
	if m.Identity != nil {
		out.Identity = m.Identity.String()
	}
	if p, ok := m.Egress.Proxy(); ok {
		out.Egress.Proxy = p.String()
	}
	for _, p := range m.HostAccess.Ports() {
		out.HostAccess = append(out.HostAccess, int(p.Number()))
	}
	for _, t := range m.Tools {
		out.Tools = append(out.Tools, ToolChoice{Name: t.Name.String(), Version: t.Version})
	}
	return out
}

// setFields lists the Machine fields a Template file sets: those of
// resources, egress and locale one by one, the others whole.
func setFields(text string) ([]string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, err
	}
	out := []string{}
	for key, v := range doc {
		switch key {
		case "apiVersion", "kind", "name", "description":
			continue
		}
		if sub, ok := v.(map[string]any); ok && key != "env" {
			for k := range sub {
				out = append(out, key+"."+k)
			}
			continue
		}
		out = append(out, key)
	}
	slices.Sort(out)
	return out, nil
}
