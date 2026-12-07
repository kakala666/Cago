// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"os"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	"github.com/kakala666/cago/internal/config"
)

func TestFormatMachine_Golden(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/machine-full.yaml")
	assert.NilError(t, err)
	m, err := config.ParseMachine(data)
	assert.NilError(t, err)

	out, err := config.FormatMachine(m)

	assert.NilError(t, err)
	golden.Assert(t, string(out), "machine-full.golden.yaml") // refresh with -update; review the diff
}

func TestFormatMachine_RoundTripIsStable(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{
		"apiVersion: cago/v1\nkind: Machine\nname: work\n",
		"apiVersion: cago/v1\nkind: Machine\nname: off\negress: {mode: offline}\nidleStop: 90m\n",
	} {
		m, err := config.ParseMachine([]byte(doc))
		assert.NilError(t, err)
		first, err := config.FormatMachine(m)
		assert.NilError(t, err)
		again, err := config.ParseMachine(first)
		assert.NilError(t, err, "formatted output must parse: %s", first)
		second, err := config.FormatMachine(again)
		assert.NilError(t, err)
		assert.Equal(t, string(second), string(first))
	}
}

func TestFormatIdentity_Golden(t *testing.T) {
	t.Parallel()
	id, err := config.ParseIdentity([]byte(fullIdentity))
	assert.NilError(t, err)

	out, err := config.FormatIdentity(id)

	assert.NilError(t, err)
	golden.Assert(t, string(out), "identity-full.golden.yaml")
	again, err := config.ParseIdentity(out)
	assert.NilError(t, err)
	second, err := config.FormatIdentity(again)
	assert.NilError(t, err)
	assert.Equal(t, string(second), string(out))
}

func TestFormatIdentity_RoundTripIsStable(t *testing.T) {
	t.Parallel()
	for doc, description := range map[string]string{
		"apiVersion: cago/v1\nkind: Identity\nname: work\n":                    "",
		"apiVersion: cago/v1\nkind: Identity\nname: work\ndescription: 公司账号\n": "公司账号",
	} {
		id, err := config.ParseIdentity([]byte(doc))
		assert.NilError(t, err)
		assert.Equal(t, id.Description, description)
		first, err := config.FormatIdentity(id)
		assert.NilError(t, err)
		assert.Equal(t, string(first), doc, "a formatted file reads back as written")
		again, err := config.ParseIdentity(first)
		assert.NilError(t, err, "formatted output must parse: %s", first)
		second, err := config.FormatIdentity(again)
		assert.NilError(t, err)
		assert.Equal(t, string(second), string(first))
	}
}
