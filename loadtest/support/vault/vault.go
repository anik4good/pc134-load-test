// Package vault hands run secrets (passwords, tokens, run variables) from the
// web process to the k6 process without ever writing them to the database or
// disk: they stay in memory under a random one-time key, and the queue job
// carries only that key.
package vault

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// Secrets are environment variables for the k6 process (EMAIL, PASSWORD,
// AUTH_TOKEN, LT_VAR_*).
type Secrets map[string]string

type entry struct {
	secrets Secrets
	expires time.Time
}

// Vault is an in-memory, take-once secret store.
type Vault struct {
	mu      sync.Mutex
	ttl     time.Duration
	now     func() time.Time
	entries map[string]entry
}

// New creates a vault whose entries expire after ttl.
func New(ttl time.Duration) *Vault {
	return &Vault{ttl: ttl, now: time.Now, entries: map[string]entry{}}
}

// Put stores secrets and returns the one-time key ("" when there is nothing
// to store).
func (v *Vault) Put(s Secrets) string {
	if len(s) == 0 {
		return ""
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	key := hex.EncodeToString(b)

	v.mu.Lock()
	defer v.mu.Unlock()
	v.sweep()
	v.entries[key] = entry{secrets: s, expires: v.now().Add(v.ttl)}
	return key
}

// Take returns and forgets the secrets stored under key.
func (v *Vault) Take(key string) (Secrets, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.sweep()
	e, ok := v.entries[key]
	if !ok {
		return nil, false
	}
	delete(v.entries, key)
	return e.secrets, true
}

func (v *Vault) sweep() {
	now := v.now()
	for k, e := range v.entries {
		if now.After(e.expires) {
			delete(v.entries, k)
		}
	}
}
