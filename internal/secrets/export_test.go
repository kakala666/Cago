// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package secrets

import (
	"maps"
	"slices"
	"sync"

	"github.com/zalando/go-keyring"
)

// MemoryBackend is an in-memory credential store for tests.
type MemoryBackend struct {
	mu sync.Mutex
	m  map[string]string
}

func NewMemoryBackend() *MemoryBackend { return &MemoryBackend{m: map[string]string{}} }

func (b *MemoryBackend) Get(s, u string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	v, ok := b.m[s+":"+u]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (b *MemoryBackend) Set(s, u, v string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.m[s+":"+u] = v
	return nil
}

func (b *MemoryBackend) Delete(s, u string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.m[s+":"+u]; !ok {
		return keyring.ErrNotFound
	}
	delete(b.m, s+":"+u)
	return nil
}

// Keys returns the stored "service:user" keys, i.e. the Windows credential targets.
func (b *MemoryBackend) Keys() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Sorted(maps.Keys(b.m))
}

func NewKeyringWithBackend(b *MemoryBackend, namespace string) *Keyring {
	return &Keyring{b: b, service: namespace}
}
