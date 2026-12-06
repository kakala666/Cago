// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"net/url"
)

// Settings are Cago's own settings, which belong to no Machine (see
// GLOSSARY.md).
type Settings struct {
	// ImageMirrors are base URLs serving Cago's image releases, tried before
	// GitHub in order (ADR-0006).
	ImageMirrors []string
	// Storage is where the images and the Machines' disks are kept, which
	// take much room; the zero value means the configuration directory.
	Storage HostPath
}

// StorageDir is where the images and the Machines' disks are kept.
func (s Settings) StorageDir(configDir HostPath) HostPath {
	if s.Storage == (HostPath{}) {
		return configDir
	}
	return s.Storage
}

// ImageMirrorError reports an image mirror that is not an http(s) base URL.
type ImageMirrorError struct {
	Input string
}

func (e *ImageMirrorError) Error() string {
	return fmt.Sprintf("invalid image mirror %q: use an http or https base URL, e.g. https://mirror.example/cago/", e.Input)
}

// ParseImageMirror checks an image mirror: an http(s) URL with a host and no
// query or fragment, under which a release's files are found.
func ParseImageMirror(s string) (string, error) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", &ImageMirrorError{Input: s}
	}
	return s, nil
}
