package main

import (
	"context"
	"sync"

	"go.uber.org/zap"
)

// serveQueues runs each queue until ctx ends. The channel it returns closes
// once every one has handed back what it was running (R-256).
func serveQueues(ctx context.Context, queues ...func(context.Context)) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		for _, serve := range queues {
			wg.Go(func() { serve(ctx) })
		}
		wg.Wait()
	}()
	return done
}

// waitForQueues returns once the queues have handed back their work, or when
// ctx ends. Handing back needs the database, so the server does not close it
// before this returns.
func waitForQueues(ctx context.Context, done <-chan struct{}, logger *zap.Logger) {
	select {
	case <-done:
	case <-ctx.Done():
		logger.Warn("deploys or detections were still running at shutdown; they start again once this server is recorded as stopped")
	}
}
