// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/i18n"
)

func TestSettingsShow(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	_, err := r.client.ApplySettings(t.Context(), &cagov1.ApplySettingsRequest{
		Yaml: "apiVersion: cago/v1\nkind: Settings\nimageMirrors:\n  - https://mirror.example/cago/\n",
	})
	assert.NilError(t, err)
	got, err := r.client.GetSettings(t.Context(), &cagov1.GetSettingsRequest{})
	assert.NilError(t, err)

	res := r.run(t, "", i18n.English, "settings", "show")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, got.GetYaml()+"# The storage in effect: "+got.GetStorageDir()+"\n")

	res = r.run(t, "", i18n.Chinese, "settings", "show")
	assert.Equal(t, res.stdout, got.GetYaml()+"# 生效的存放位置："+got.GetStorageDir()+"\n")
}

func addMirror(mirror string) func(string) string {
	return func(doc string) string { return doc + "imageMirrors:\n  - " + mirror + "\n" }
}

func TestSettingsEdit(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	var edited string
	r.edit = func(doc string) string {
		edited = doc + "# the office's first\nimageMirrors:\n  - 'https://mirror.example/cago/' # fast\n"
		return edited
	}

	res := r.run(t, "", i18n.English, "settings", "edit")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, "Saved the settings.\n")

	got, err := r.client.GetSettings(t.Context(), &cagov1.GetSettingsRequest{})
	assert.NilError(t, err)
	assert.Equal(t, got.GetYaml(), edited, "saved as written")
}

func TestSettingsEdit_Unchanged(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.edit = func(doc string) string { return doc }

	res := r.run(t, "", i18n.Chinese, "settings", "edit")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, "没有修改。\n")
}

// moveStorage is an edit that puts the storage elsewhere.
func moveStorage(doc string) string {
	return doc + "storage: " + filepath.ToSlash(filepath.Join(os.TempDir(), "elsewhere")) + "\n"
}

// keptSettings returns what `cago settings edit` kept of the user's edits.
func keptSettings(t *testing.T, res result) string {
	t.Helper()
	path := keptFile.FindString(res.stdout)
	assert.Assert(t, strings.Contains(filepath.Base(path), "cago-settings-"), res.stdout)
	t.Cleanup(func() { _ = os.Remove(path) })
	kept, err := os.ReadFile(path)
	assert.NilError(t, err, "the edits are kept: %s", res.stdout)
	return string(kept)
}

func TestSettingsEdit_InvalidIsKeptWithTheReason(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		lang i18n.Lang
		edit func(string) string
		want []string
	}{
		{
			name: "mirror", lang: i18n.English, edit: addMirror("ftp://mirror.example/"),
			want: []string{"imageMirrors[0]: Invalid image mirror ftp://mirror.example/: use an http or https base URL"},
		},
		{
			name: "mirror in Chinese", lang: i18n.Chinese, edit: addMirror("ftp://mirror.example/"),
			want: []string{"imageMirrors[0]：镜像站地址 ftp://mirror.example/ 无效"},
		},
		{
			name: "syntax", lang: i18n.English, edit: func(doc string) string { return doc + "imageMirrors: [\n" },
			want: []string{"The YAML is not valid: "},
		},
		{
			name: "storage", lang: i18n.English, edit: moveStorage,
			want: []string{"storage: The storage is in ", "cago storage move DIR"},
		},
		{
			name: "storage in Chinese", lang: i18n.Chinese, edit: moveStorage,
			want: []string{"storage：存放位置在 ", "cago storage move 目录"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			before, err := r.client.GetSettings(t.Context(), &cagov1.GetSettingsRequest{})
			assert.NilError(t, err)
			r.edit = tc.edit

			res := r.run(t, "", tc.lang, "settings", "edit")

			assert.Equal(t, res.code, 1)
			for _, w := range tc.want {
				assert.Assert(t, strings.Contains(res.stderr, w), res.stderr)
			}
			assert.Equal(t, keptSettings(t, res), tc.edit(before.GetYaml()))
			after, err := r.client.GetSettings(t.Context(), &cagov1.GetSettingsRequest{})
			assert.NilError(t, err)
			assert.Equal(t, after.GetYaml(), before.GetYaml())
		})
	}
}

func TestSettingsEdit_RefusesToOverwriteAChangeMadeMeanwhile(t *testing.T) {
	t.Parallel()
	for lang, want := range map[i18n.Lang]string{
		i18n.English: "Not saved: the settings were changed elsewhere while you edited them",
		i18n.Chinese: "没有保存：在你编辑期间，设置在别处被修改过",
	} {
		r := newRig(t)
		r.whileEditing = func(string) {
			_, err := r.client.ApplySettings(t.Context(), &cagov1.ApplySettingsRequest{
				Yaml: "apiVersion: cago/v1\nkind: Settings\nimageMirrors:\n  - https://other.example/\n",
			})
			assert.NilError(t, err)
		}
		r.edit = addMirror("https://mirror.example/cago/")

		res := r.run(t, "", lang, "settings", "edit")

		assert.Equal(t, res.code, 1)
		assert.Assert(t, strings.Contains(res.stderr, want), res.stderr)
		assert.Assert(t, strings.Contains(keptSettings(t, res), "https://mirror.example/cago/"))
		got, err := r.client.GetSettings(t.Context(), &cagov1.GetSettingsRequest{})
		assert.NilError(t, err)
		assert.Assert(t, strings.Contains(got.GetYaml(), "https://other.example/"), "the other change stays: %s", got.GetYaml())
	}
}

// oldCagod is a cagod from before the settings API (M1).
type oldCagod struct{ cagov1.CagoServiceClient }

func (oldCagod) GetSettings(context.Context, *cagov1.GetSettingsRequest, ...grpc.CallOption) (*cagov1.GetSettingsResponse, error) {
	return nil, status.Error(codes.Unimplemented, "unknown method GetSettings for service cago.v1.CagoService")
}

func TestSettings_OnAnOlderCagodSaysSo(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.client = oldCagod{r.client}
	for lang, want := range map[i18n.Lang]string{
		i18n.English: "cagod is too old for this command",
		i18n.Chinese: "cagod 版本过旧",
	} {
		for _, sub := range []string{"show", "edit"} {
			res := r.run(t, "", lang, "settings", sub)
			assert.Equal(t, res.code, 1)
			assert.Assert(t, strings.Contains(res.stderr, want), res.stderr)
		}
	}
}
