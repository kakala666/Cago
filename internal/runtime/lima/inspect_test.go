// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

// stoppedMachine leaves a stopped Machine named name with lima.yaml doc in
// the LIMA_HOME home.
func stoppedMachine(t *testing.T, home, name string, doc []byte) domain.MachineName {
	t.Helper()
	dir := filepath.Join(home, name)
	assert.NilError(t, os.Mkdir(dir, 0o700))
	assert.NilError(t, os.WriteFile(filepath.Join(dir, filenames.LimaYAML), doc, 0o644))
	n, err := domain.ParseMachineName(name)
	assert.NilError(t, err)
	return n
}

// goldenLimaYAML is the translated lima.yaml of the golden test, with its
// Mount's Windows path made an absolute path on this host: Lima rejects a
// lima.yaml whose Mount location is not absolute.
func goldenLimaYAML(t *testing.T) []byte {
	t.Helper()
	doc, err := os.ReadFile(filepath.Join("testdata", "lima-work.golden.yaml"))
	assert.NilError(t, err)
	const windowsMount = `"D:\\code\\app"`
	assert.Assert(t, bytes.Contains(doc, []byte(windowsMount)), "the golden lima.yaml no longer mounts %s", windowsMount)
	return bytes.ReplaceAll(doc, []byte(windowsMount), []byte(strconv.Quote(t.TempDir())))
}

// While Lima creates a Machine's VM, its lima.yaml may be half written (Lima
// writes it in place) or removed again if creating fails: the Machine is
// not created until creating it is done.
func TestInspect_whileCreating(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LIMA_HOME", home)
	doc := goldenLimaYAML(t)
	rt := &Runtime{}
	name := stoppedMachine(t, home, "work", doc[:len(doc)/3])

	created := rt.creating(name)
	inst, err := rt.inspect(t.Context(), name)
	assert.NilError(t, err)
	assert.Check(t, inst == nil, "%+v", inst)
	status, err := rt.Status(t.Context(), name)
	assert.NilError(t, err)
	assert.Equal(t, status, app.StatusNotCreated)

	assert.NilError(t, os.WriteFile(filepath.Join(home, "work", filenames.LimaYAML), doc, 0o644))
	created()
	status, err = rt.Status(t.Context(), name)
	assert.NilError(t, err)
	assert.Equal(t, status, app.StatusStopped)
}

// Several Machines are inspected at once (the list, the UI's status of
// each) while one is started: under -race this fails if parsing lima.yaml
// is not safe for concurrent use.
func TestInspect_concurrently(t *testing.T) {
	home := t.TempDir()
	t.Setenv("LIMA_HOME", home)
	doc := goldenLimaYAML(t)
	names := []domain.MachineName{stoppedMachine(t, home, "work", doc), stoppedMachine(t, home, "play", doc)}
	rt := &Runtime{}

	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for range 10 {
				inst, err := rt.inspect(t.Context(), names[i%2])
				if err == nil && inst != nil {
					err = errors.Join(inst.Errors...)
				}
				assert.Check(t, err)
			}
		})
	}
	wg.Go(func() {
		for range 10 {
			assert.Check(t, rt.writeConfig(t.Context(), filepath.Join(home, "work"), doc))
		}
	})
	wg.Wait()
}
