// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

// Not parallel: it changes the defaults of every file read meanwhile.
func TestDefaultsAreFilledInWhenRead(t *testing.T) {
	name, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	m := domain.NewMachine(name)
	m.Resources.CPUs = 2
	text, err := EditMachine(nil, m)
	assert.NilError(t, err)

	more, err := domain.ParseSize("16GiB")
	assert.NilError(t, err)
	before := newMachine
	t.Cleanup(func() { newMachine = before })
	newMachine = func(n domain.MachineName) domain.Machine {
		m := domain.NewMachine(n)
		m.Resources.Memory = more
		return m
	}

	read, err := ParseMachine(text)

	assert.NilError(t, err)
	assert.Equal(t, read.Resources.Memory, more, "a default left out of the file follows the defaults")
	assert.Equal(t, read.Resources.CPUs, 2)
}
