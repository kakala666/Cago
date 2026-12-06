// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/config"
)

func TestParseSettings(t *testing.T) {
	t.Parallel()
	s, err := config.ParseSettings([]byte("apiVersion: cago/v1\nkind: Settings\n" +
		"imageMirrors:\n  - https://mirror.example/cago/\n  - http://10.0.0.2/releases\n"))
	assert.NilError(t, err)
	assert.DeepEqual(t, s.ImageMirrors, []string{"https://mirror.example/cago/", "http://10.0.0.2/releases"})

	out, err := config.FormatSettings(s)
	assert.NilError(t, err)
	again, err := config.ParseSettings(out)
	assert.NilError(t, err, "%s", out)
	assert.DeepEqual(t, again, s)

	_, err = config.ParseSettings([]byte("apiVersion: cago/v1\nkind: Settings\nimageMirrors: [mirror.example]\n"))
	var fieldErr *config.FieldError
	assert.Assert(t, errors.As(err, &fieldErr), "got %v", err)
	assert.Equal(t, fieldErr.Field, "imageMirrors[0]")
}
