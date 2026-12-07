// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

// Which characters count is controlchar's rule and tested there.
func TestCheckText_RefusesWhatBreaksALine(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"", "公司账号"} {
		assert.NilError(t, domain.CheckText("description", ok))
	}
	for _, bad := range []string{"a\nb", "a" + string(rune(0x202e)) + "b"} {
		err := domain.CheckText("description", bad)
		var cc *domain.ControlCharError
		assert.Assert(t, errors.As(err, &cc), "%q", bad)
		assert.Equal(t, cc.Field, "description")
	}
}
