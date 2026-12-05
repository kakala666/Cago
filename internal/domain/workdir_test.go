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
	workspace := guestPath(t, "/work/app")
	tests := []struct {
		name      string
		cwd       string
		workspace domain.GuestPath
		want      string
	}{
		{"the mount root", "D:/code/app", workspace, "/work/app"},
		{"inside a mount", `D:\code\app\src\lib`, workspace, "/work/app/src/lib"},
		{"windows ignores case", `d:\CODE\App\src`, workspace, "/work/app/src"},
		{"a name prefix is not inside", `D:\code\app-old\x`, workspace, "/old/x"},
		{"posix mount", "/home/me/src/pkg", workspace, "/src/pkg"},
		{"outside every mount uses the workspace", `C:\Users\me`, workspace, "/work/app"},
		{"no workspace uses the home", `C:\Users\me`, domain.GuestPath{}, "/home/cago"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cwd, err := domain.ParseHostPath(tt.cwd)
			assert.NilError(t, err)
			assert.Equal(t, domain.GuestWorkdir(cwd, mounts, tt.workspace).String(), tt.want)
		})
	}
}
