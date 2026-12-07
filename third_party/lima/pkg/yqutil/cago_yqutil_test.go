// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package yqutil

import (
	"sync"
	"testing"

	"gotest.tools/v3/assert"
)

// (Cago) cagod validates and evaluates lima.yaml files concurrently, e.g.
// store.Inspect for several Machines at once: under -race this test fails
// if the global logging backend is set without a lock.
func TestConcurrentUse(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				assert.Check(t, ValidateContent([]byte("foo: bar\n")))
				out, err := EvaluateExpressionPlain(".foo", "foo: bar\n", false)
				assert.Check(t, err)
				assert.Check(t, out == "bar\n", "%q", out)
				_, err = EvaluateExpressionPlain(".foo |", "foo: bar\n", false)
				assert.Check(t, err != nil)
			}
		})
	}
	wg.Wait()
}
