// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package api holds cagod's API definition (cago/v1/cago.proto) and the
// generated code in gen/.
package api

//go:generate go tool -modfile=../hack/tools/buf/go.mod buf lint
//go:generate go tool -modfile=../hack/tools/buf/go.mod buf generate
