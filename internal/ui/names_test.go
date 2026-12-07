// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

func TestCheckName(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})
	taken := []string{"work", "work-2", "shell-1"}
	tests := []struct {
		input      string
		name       string // the name stored, when valid
		problem    string
		suggestion string
	}{
		{input: "dev", name: "dev"},
		// Capitals are made lowercase, not refused.
		{input: "MyDev", name: "mydev"},
		{input: "", problem: "empty"},
		{input: "my dev_box", problem: "invalid-char", suggestion: "my-dev-box"},
		{input: "My.Dev!", problem: "invalid-char", suggestion: "my-dev"},
		{input: "2fast", problem: "must-start-with-letter", suggestion: "m-2fast"},
		{input: "-dev", problem: "must-start-with-letter", suggestion: "dev"},
		{input: "dev-", problem: "ends-with-hyphen", suggestion: "dev"},
		{input: strings.Repeat("a", 31) + "-b", problem: "too-long", suggestion: strings.Repeat("a", 31)},
		{input: "Shell", problem: "reserved", suggestion: "shell-2"},
		{input: "stop", problem: "reserved", suggestion: "stop-1"},
		{input: "Work", problem: "taken", suggestion: "work-3"},
		// Fixed one problem after another, until none is left.
		{input: "_Delete_", problem: "invalid-char", suggestion: "delete-1"},
		// Nothing of it is usable.
		{input: "我的机器", problem: "invalid-char"},
	}
	for _, tt := range tests {
		got := s.CheckName(tt.input, taken)

		assert.Equal(t, got.Name, tt.name, tt.input)
		assert.Equal(t, got.Problem, tt.problem, tt.input)
		assert.Equal(t, got.Suggestion, tt.suggestion, tt.input)
		assert.Equal(t, got.Message == "", tt.problem == "", "%s: message %q", tt.input, got.Message)
	}
}

func TestCheckName_Messages(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.Chinese), &picker{})

	assert.Equal(t, s.CheckName("stop", nil).Message, "“stop”是保留字，不能用作名称。")
	assert.Equal(t, s.CheckName("work", []string{"work"}).Message, "work 已存在。")
	assert.Equal(t, s.CheckName("dev-", nil).Message, "名称不能以“-”结尾。")
}
