// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	assert.NilError(t, os.WriteFile(path, []byte(content), 0o644))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	assert.NilError(t, err)
	return string(data)
}

// Across drives a rename fails, so the tree is copied and then removed.
func TestCopyTree(t *testing.T) {
	t.Parallel()
	from := filepath.Join(t.TempDir(), "lima")
	writeFile(t, filepath.Join(from, "work", "disk"), "disk data")
	writeFile(t, filepath.Join(from, "_config", "user"), "key")
	to := filepath.Join(t.TempDir(), "new", "lima")

	assert.NilError(t, copyTree(from, to))

	assert.Equal(t, readFile(t, filepath.Join(to, "work", "disk")), "disk data")
	assert.Equal(t, readFile(t, filepath.Join(to, "_config", "user")), "key")
	assert.Equal(t, readFile(t, filepath.Join(from, "work", "disk")), "disk data", "the original stays until it is removed")
}

func TestMoveStorage(t *testing.T) {
	t.Parallel()
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "CagoData")
	writeFile(t, filepath.Join(from, "lima", "work", "disk"), "disk data")
	writeFile(t, filepath.Join(from, "images", "download", "x"), "image")
	writeFile(t, filepath.Join(from, "settings.yaml"), "stays")

	assert.NilError(t, moveStorage(from, to))

	assert.Equal(t, readFile(t, filepath.Join(to, "lima", "work", "disk")), "disk data")
	assert.Equal(t, readFile(t, filepath.Join(to, "images", "download", "x")), "image")
	for _, gone := range []string{"lima", "images"} {
		_, err := os.Stat(filepath.Join(from, gone))
		assert.Assert(t, os.IsNotExist(err), "%s is still there", gone)
	}
	assert.Equal(t, readFile(t, filepath.Join(from, "settings.yaml")), "stays", "only the storage moves")

	// Nothing to move yet (no Machine ever started): fine.
	assert.NilError(t, moveStorage(t.TempDir(), filepath.Join(t.TempDir(), "empty")))

	// Never over what is already there.
	taken := t.TempDir()
	writeFile(t, filepath.Join(taken, "lima", "other"), "someone's")
	writeFile(t, filepath.Join(to, "lima", "work", "disk"), "disk data")
	assert.ErrorContains(t, moveStorage(to, taken), "already")
	assert.Equal(t, readFile(t, filepath.Join(to, "lima", "work", "disk")), "disk data", "nothing moved")
}

// A folder that is the storage's, or inside it, through a link: the copy
// would go into what it copies.
func TestMoveStorage_RefusesThroughLinks(t *testing.T) {
	t.Parallel()
	from := t.TempDir()
	writeFile(t, filepath.Join(from, "lima", "work", "disk"), "disk data")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(from, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}

	for _, to := range []string{link, filepath.Join(link, "lima", "new")} {
		err := moveStorage(from, to)
		var moveErr *domain.StorageMoveError
		assert.Assert(t, errors.As(err, &moveErr), "%s: got %v", to, err)
		assert.Equal(t, moveErr.Target.String(), to)
	}
	assert.Equal(t, readFile(t, filepath.Join(from, "lima", "work", "disk")), "disk data", "nothing moved")
	_, err := os.Stat(filepath.Join(from, "lima", "new"))
	assert.Assert(t, os.IsNotExist(err), "nothing made")
}
