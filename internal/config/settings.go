// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"

	"github.com/kakala666/cago/internal/domain"
)

// SettingsFile is settings.yaml (kind: Settings): Cago's own settings.
type SettingsFile struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	// ImageMirrors are base URLs serving Cago's image releases, tried before
	// GitHub.
	ImageMirrors []string `yaml:"imageMirrors,omitempty"`
}

// ParseSettings parses and validates a settings file.
func ParseSettings(data []byte) (domain.Settings, error) {
	var f SettingsFile
	if err := decode(data, "Settings", &f); err != nil {
		return domain.Settings{}, err
	}
	var s domain.Settings
	for i, m := range f.ImageMirrors {
		mirror, err := domain.ParseImageMirror(m)
		if err != nil {
			return domain.Settings{}, fieldErr(fmt.Sprintf("imageMirrors[%d]", i), err)
		}
		s.ImageMirrors = append(s.ImageMirrors, mirror)
	}
	return s, nil
}

// FormatSettings renders settings as a settings file.
func FormatSettings(s domain.Settings) ([]byte, error) {
	return encode(SettingsFile{APIVersion: APIVersion, Kind: "Settings", ImageMirrors: s.ImageMirrors})
}
