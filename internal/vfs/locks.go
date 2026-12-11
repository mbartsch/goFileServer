package vfs

import (
	"context"
	"errors"
	"slices"
	"sync"

	"ncclone/internal/users"
)

// metaLock serializes changes to shares, favorites, mounts and group folders. Storage ids start at 1.
const metaLock int64 = 0

var errBusy = errors.New("the folder keeps changing; try again")

// lockTable holds one lock per storage, so a slow or hung backend only delays requests that use that storage.
// A lock is a channel of size 1 so a waiter can give up when its request is cancelled.
// shortcut: per node; distributed servers need a shared lock (same limit as before).
type lockTable struct {
	mu sync.Mutex
	m  map[int64]chan struct{}
}

func (t *lockTable) ch(id int64) chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[int64]chan struct{}{}
	}
	c := t.m[id]
	if c == nil {
		c = make(chan struct{}, 1)
		t.m[id] = c
	}
	return c
}

// lock takes the given locks in ascending id order (so two requests can never wait on each other).
func (s *Service) lock(ctx context.Context, ids ...int64) (func(), error) {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	for i, id := range ids {
		select {
		case s.locks.ch(id) <- struct{}{}:
		case <-ctx.Done():
			s.unlock(ids[:i])
			return nil, ctx.Err()
		}
	}
	return func() { s.unlock(ids) }, nil
}

func (s *Service) unlock(ids []int64) {
	for _, id := range ids {
		<-s.locks.ch(id)
	}
}

// lockStorage is the hook the files layer uses to hold one storage while it removes old trash and versions.
func (s *Service) lockStorage(ctx context.Context, sid int64) (func(), error) {
	return s.lock(ctx, sid)
}

// storagesOf returns the storages the view paths live in. A path that does not exist yet counts as its nearest existing folder.
func (s *Service) storagesOf(ctx context.Context, u *users.User, paths ...string) ([]int64, error) {
	roots, err := s.roots(ctx, u)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, p := range paths {
		for {
			n, err := s.statWithRoots(ctx, u, p, roots)
			if err == nil {
				ids = append(ids, n.Entry.StorageID)
				break
			}
			if p == "" {
				return nil, err
			}
			p = parent(p)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// lockPaths locks the storages behind the view paths. The storages are found first without a lock, then locked,
// then found again: if a move or mount change shifted them in between, it starts over.
func (s *Service) lockPaths(ctx context.Context, u *users.User, paths ...string) (func(), error) {
	u, err := s.principal(ctx, u)
	if err != nil {
		return nil, err
	}
	for try := 0; try < 4; try++ {
		ids, err := s.storagesOf(ctx, u, paths...)
		if err != nil {
			return nil, err
		}
		unlock, err := s.lock(ctx, ids...)
		if err != nil {
			return nil, err
		}
		again, err := s.storagesOf(ctx, u, paths...)
		if err == nil && slices.Equal(ids, again) {
			return unlock, nil
		}
		unlock()
		if err != nil {
			return nil, err
		}
	}
	return nil, errBusy
}

// lockFile locks the storage of the file with this ID.
func (s *Service) lockFile(ctx context.Context, id int64) (func(), error) {
	e, err := s.Files.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.lock(ctx, e.StorageID)
}
