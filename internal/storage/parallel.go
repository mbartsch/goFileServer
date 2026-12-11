package storage

import (
	"context"
	"sync"
)

type poolKey struct{}

// WithWorkers lets copies run up to n small-file copies at once (the calling goroutine not counted).
func WithWorkers(ctx context.Context, n int) context.Context {
	return context.WithValue(ctx, poolKey{}, make(chan struct{}, n))
}

// Group runs small jobs on the shared workers when one is free and inline otherwise, so the total stays bounded
// however deep the folder tree is and nothing can deadlock waiting for a worker.
type Group struct {
	sem chan struct{}
	wg  sync.WaitGroup
	mu  sync.Mutex
	err error
}

func NewGroup(ctx context.Context) *Group {
	sem, _ := ctx.Value(poolKey{}).(chan struct{})
	return &Group{sem: sem}
}

// Record notes a failure from work the caller ran itself.
func (g *Group) Record(err error) { g.record(err) }

func (g *Group) record(err error) {
	if err != nil {
		g.mu.Lock()
		if g.err == nil {
			g.err = err
		}
		g.mu.Unlock()
	}
}

// Failed reports whether a job has failed already, so the caller can stop starting new ones.
func (g *Group) Failed() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.err != nil
}

func (g *Group) Go(fn func() error) {
	select {
	case g.sem <- struct{}{}: // a nil sem never matches: everything runs inline
		g.wg.Add(1)
		go func() {
			defer func() { <-g.sem; g.wg.Done() }()
			g.record(fn())
		}()
	default:
		g.record(fn())
	}
}

// Wait waits for every started job and returns the first error.
func (g *Group) Wait() error {
	g.wg.Wait()
	return g.err
}
