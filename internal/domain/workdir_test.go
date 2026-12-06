// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestGuestWorkdir(t *testing.T) {
	t.Parallel()
	mounts := []domain.Mount{
		mount(t, "D:/code/app", "/work/app", true),
		mount(t, "D:/code/app-old", "/old", true),
		mount(t, "/home/me/src", "/src", true),
	}
	workdir := guestPath(t, "/work/app")
	tests := []struct {
		name    string
		cwd     string
		workdir domain.GuestPath
		want    string
	}{
		{"the mount root", "D:/code/app", workdir, "/work/app"},
		{"inside a mount", `D:\code\app\src\lib`, workdir, "/work/app/src/lib"},
		{"windows ignores case", `d:\CODE\App\src`, workdir, "/work/app/src"},
		{"a name prefix is not inside", `D:\code\app-old\x`, workdir, "/old/x"},
		{"posix mount", "/home/me/src/pkg", workdir, "/src/pkg"},
		{"outside every mount uses the workdir", `C:\Users\me`, workdir, "/work/app"},
		{"no workdir uses the home", `C:\Users\me`, domain.GuestPath{}, "/home/cago"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cwd, err := domain.ParseHostPath(tt.cwd)
			assert.NilError(t, err)
			assert.Equal(t, domain.GuestWorkdir(cwd, mounts, tt.workdir).String(), tt.want)
		})
	}
}
