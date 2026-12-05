// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package config reads and writes Cago's YAML configuration files
// (machine.yaml, identity.yaml) and converts them to and from domain values.
package config

import (
	"errors"
	"fmt"

	"github.com/goccy/go-yaml"
)

// APIVersion is the only configuration format version this build reads and writes.
const APIVersion = "cago/v1"

// HeaderError reports a file with a missing or unsupported apiVersion or the wrong kind.
type HeaderError struct {
	APIVersion string
	Kind       string
	WantKind   string
}

func (e *HeaderError) Error() string {
	if e.APIVersion != APIVersion {
		return fmt.Sprintf("unsupported apiVersion %q (want %q)", e.APIVersion, APIVersion)
	}
	return fmt.Sprintf("unexpected kind %q (want %q)", e.Kind, e.WantKind)
}

// FieldError reports an invalid value, naming the field it came from
// (e.g. "egress.proxy" or "mounts[0].host"). Err is usually a domain error.
type FieldError struct {
	Field string
	Err   error
}

func (e *FieldError) Error() string { return e.Field + ": " + e.Err.Error() }

func (e *FieldError) Unwrap() error { return e.Err }

func fieldErr(field string, err error) error {
	return &FieldError{Field: field, Err: err}
}

type header struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
}

// decode checks the header, then decodes data strictly into v.
func decode(data []byte, wantKind string, v any) error {
	var h header
	if err := yaml.Unmarshal(data, &h); err != nil {
		return syntaxErr(err)
	}
	if h.APIVersion != APIVersion || h.Kind != wantKind {
		return &HeaderError{APIVersion: h.APIVersion, Kind: h.Kind, WantKind: wantKind}
	}
	if err := yaml.UnmarshalWithOptions(data, v, yaml.DisallowUnknownField()); err != nil {
		return syntaxErr(err)
	}
	return nil
}

// errSyntax marks YAML syntax and structure errors.
var errSyntax = errors.New("invalid configuration file")

// syntaxErr formats a YAML error with its line and column but without the
// annotated source excerpt, which could print a secret from a nearby line.
func syntaxErr(err error) error {
	return fmt.Errorf("%w: %s", errSyntax, yaml.FormatError(err, false, false))
}
