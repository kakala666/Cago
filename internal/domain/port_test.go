// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestParsePort(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 22, 8080, 65535} {
		p, err := domain.ParsePort(n)
		assert.NilError(t, err)
		assert.Equal(t, p.Number(), uint16(n))
	}
	for _, n := range []int{0, -1, 65536, 1 << 20} {
		_, err := domain.ParsePort(n)
		var portErr *domain.PortError
		assert.Assert(t, errors.As(err, &portErr), "expected *PortError for %d, got %v", n, err)
	}
}

func TestNewPortForward_HostPortDefaultsToGuestPort(t *testing.T) {
	t.Parallel()
	pf, err := domain.NewPortForward(3000, 0, false)
	assert.NilError(t, err)
	assert.Equal(t, pf.Guest.Number(), uint16(3000))
	assert.Equal(t, pf.Host.Number(), uint16(3000))
	assert.Assert(t, !pf.LAN)

	pf, err = domain.NewPortForward(3000, 13000, true)
	assert.NilError(t, err)
	assert.Equal(t, pf.Host.Number(), uint16(13000))
	assert.Assert(t, pf.LAN)
}

func TestValidatePortForwards_RejectsTheSameHostPortTwice(t *testing.T) {
	t.Parallel()
	forward := func(guest, host int, lan bool) domain.PortForward {
		pf, err := domain.NewPortForward(guest, host, lan)
		assert.NilError(t, err)
		return pf
	}
	assert.NilError(t, domain.ValidatePortForwards([]domain.PortForward{
		forward(3000, 0, false), forward(3000, 3001, false), forward(5432, 0, true),
	}))
	for name, rules := range map[string][]domain.PortForward{
		"both local":        {forward(3000, 8080, false), forward(4000, 8080, false)},
		"local and LAN":     {forward(3000, 8080, false), forward(4000, 8080, true)},
		"default collision": {forward(8080, 0, false), forward(9090, 8080, false)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var portErr *domain.PortForwardConflictError
			assert.Assert(t, errors.As(domain.ValidatePortForwards(rules), &portErr))
			assert.Equal(t, portErr.HostPort.Number(), uint16(8080))
		})
	}
}

func TestNewHostAccess_DeduplicatesAndSorts(t *testing.T) {
	t.Parallel()
	access, err := domain.NewHostAccess([]int{11434, 5432, 11434})
	assert.NilError(t, err)
	var got []uint16
	for _, p := range access.Ports() {
		got = append(got, p.Number())
	}
	assert.DeepEqual(t, got, []uint16{5432, 11434})

	_, err = domain.NewHostAccess([]int{0})
	var portErr *domain.PortError
	assert.Assert(t, errors.As(err, &portErr))
}
