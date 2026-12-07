// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// StateOfStatus and StateOfEvent are how the list and the events tell a
// Machine's state.
var (
	StateOfStatus = stateOf[cagov1.MachineStatus]
	StateOfEvent  = stateOf[cagov1.MachineState]
)
