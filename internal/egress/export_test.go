// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import "gvisor.dev/gvisor/pkg/tcpip/stack"

// StackForTest is the network's stack, for tests that report its counters.
func (n *Network) StackForTest() *stack.Stack { return n.stack }
