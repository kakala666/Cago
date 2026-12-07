// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"io/fs"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func hostPath(t *testing.T, s string) domain.HostPath {
	t.Helper()
	p, err := domain.ParseHostPath(s)
	assert.NilError(t, err)
	return p
}

// links resolves paths as a file system where the given folders exist,
// some of them links to others; a path under none of them does not exist.
func links(existing map[string]string) func(string) (string, error) {
	return func(p string) (string, error) {
		if target, ok := existing[p]; ok {
			return target, nil
		}
		return "", fs.ErrNotExist
	}
}

func TestCheckStorageMove(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, storage, target string
		resolve               func(string) (string, error)
		want                  domain.StorageMoveReason // "" for none
	}{
		{"elsewhere", `C:\Users\me\.cago`, `D:\CagoData`, nil, ""},
		{"the same", `C:\Users\me\.cago`, `c:/users/ME/.cago/`, nil, domain.StorageMoveSame},
		{"inside", `C:\Users\me\.cago`, `C:\Users\Me\.cago\lima\x`, nil, domain.StorageMoveInside},
		{"beside, with a common prefix", `C:\Users\me\.cago`, `C:\Users\me\.cago2`, nil, ""},
		{"above it", `/home/me/.cago`, `/home/me`, nil, ""},
		{"POSIX is case-sensitive", `/home/me/.cago`, `/home/me/.CAGO/x`, nil, ""},
		{
			"through a link to it", `/home/me/.cago`, `/data/cago/new`,
			links(map[string]string{"/home/me/.cago": "/home/me/.cago", "/data/cago": "/home/me/.cago"}),
			domain.StorageMoveInside,
		},
		{
			"a link to where it is", `/home/me/.cago`, `/data/cago`,
			links(map[string]string{"/home/me/.cago": "/home/me/.cago", "/data/cago": "/home/me/.cago"}),
			domain.StorageMoveSame,
		},
		{
			"the storage itself a link", `D:\Cago`, `E:\Real\Sub`,
			links(map[string]string{`D:\Cago`: `E:\Real`, `E:\Real`: `E:\Real`}),
			domain.StorageMoveInside,
		},
		{
			"a link elsewhere", `/home/me/.cago`, `/data/cago`,
			links(map[string]string{"/home/me/.cago": "/home/me/.cago", "/data/cago": "/mnt/big"}),
			"",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := domain.CheckStorageMove(hostPath(t, tc.storage), hostPath(t, tc.target), tc.resolve)
			if tc.want == "" {
				assert.NilError(t, err)
				return
			}
			var moveErr *domain.StorageMoveError
			assert.Assert(t, errors.As(err, &moveErr), "got %v", err)
			assert.Equal(t, moveErr.Reason, tc.want)
			// As the user gave them, not as resolved.
			assert.Equal(t, moveErr.Storage.String(), hostPath(t, tc.storage).String())
			assert.Equal(t, moveErr.Target.String(), hostPath(t, tc.target).String())
		})
	}
}
