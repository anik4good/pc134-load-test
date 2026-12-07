package vault

import (
	"testing"
	"time"
)

func TestTakeIsOneTime(t *testing.T) {
	v := New(time.Minute)
	key := v.Put(Secrets{"PASSWORD": "pw"})
	if len(key) != 64 {
		t.Fatalf("key length %d", len(key))
	}
	s, ok := v.Take(key)
	if !ok || s["PASSWORD"] != "pw" {
		t.Fatalf("take = %v %v", s, ok)
	}
	if _, ok := v.Take(key); ok {
		t.Fatal("second take should fail")
	}
}

func TestEntriesExpire(t *testing.T) {
	v := New(time.Minute)
	now := time.Now()
	v.now = func() time.Time { return now }
	key := v.Put(Secrets{"A": "b"})
	now = now.Add(2 * time.Minute)
	if _, ok := v.Take(key); ok {
		t.Fatal("expired entry should be gone")
	}
}

func TestEmptySecretsNeedNoKey(t *testing.T) {
	if key := New(time.Minute).Put(nil); key != "" {
		t.Fatalf("key = %q", key)
	}
}
