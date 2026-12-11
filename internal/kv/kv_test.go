package kv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ncclone/internal/db"
)

func TestStores(t *testing.T) {
	ctx := context.Background()
	backends := map[string]func(t *testing.T) *Store{
		"db": func(t *testing.T) *Store {
			d, err := db.Open("sqlite", filepath.Join(t.TempDir(), "kv.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { d.Close() })
			if err := d.Migrate(ctx); err != nil {
				t.Fatal(err)
			}
			return New(d)
		},
		"redis": func(t *testing.T) *Store {
			u := os.Getenv("NCCLONE_TEST_REDIS")
			if u == "" {
				t.Skip("NCCLONE_TEST_REDIS not set")
			}
			s, err := NewRedis(u)
			if err != nil {
				t.Fatal(err)
			}
			return s
		},
	}
	for name, mk := range backends {
		t.Run(name, func(t *testing.T) {
			s := mk(t)
			p := "t" + time.Now().Format("150405.000000") + "/" // isolate from leftovers on a shared Redis

			if _, err := s.Get(ctx, p+"a"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("missing: %v", err)
			}
			if err := s.Set(ctx, p+"a", "v", time.Minute); err != nil {
				t.Fatal(err)
			}
			if v, err := s.Get(ctx, p+"a"); err != nil || v != "v" {
				t.Fatalf("get: %q %v", v, err)
			}
			s.Set(ctx, p+"exp", "v", 1100*time.Millisecond)
			time.Sleep(1300 * time.Millisecond)
			if _, err := s.Get(ctx, p+"exp"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("expired: %v", err)
			}
			if err := s.Delete(ctx, p+"a"); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Get(ctx, p+"a"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("deleted: %v", err)
			}

			s.Set(ctx, p+"t", "x", time.Minute)
			if v, err := s.Take(ctx, p+"t"); err != nil || v != "x" {
				t.Fatalf("take: %q %v", v, err)
			}
			if _, err := s.Take(ctx, p+"t"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("second take: %v", err)
			}

			for want := 1; want <= 3; want++ {
				// the later calls pass a long ttl that must be ignored
				ttl := 1500 * time.Millisecond
				if want > 1 {
					ttl = time.Hour
				}
				if n, err := s.Incr(ctx, p+"c", ttl); err != nil || n != want {
					t.Fatalf("incr: %d %v, want %d", n, err, want)
				}
			}
			time.Sleep(1700 * time.Millisecond)
			if n, err := s.Incr(ctx, p+"c", time.Minute); err != nil || n != 1 {
				t.Fatalf("incr after first ttl: %d %v", n, err)
			}
			if err := s.Sweep(ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
}
