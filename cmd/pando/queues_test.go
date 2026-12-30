package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// TestR256_ShutdownWaitsForEveryQueueToHandItsWorkBack asserts that a stopping
// server waits for the slowest queue, and no longer. Returning sooner closes
// the database the queue hands its work back through.
func TestR256_ShutdownWaitsForEveryQueueToHandItsWorkBack(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		core, logs := observer.New(zap.WarnLevel)
		handBack := func(takes time.Duration) func(context.Context) {
			return func(ctx context.Context) {
				<-ctx.Done()
				time.Sleep(takes)
			}
		}
		loops, stop := context.WithCancel(t.Context())
		done := serveQueues(loops, handBack(time.Second), handBack(3*time.Second))
		shutdown, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()

		began := time.Now()
		stop()
		waitForQueues(shutdown, done, zap.New(core))

		require.Equal(t, 3*time.Second, time.Since(began))
		require.Zero(t, logs.Len())
	})
}

// TestR256_ShutdownGivesUpOnAQueueAtItsDeadline asserts that a queue that never
// hands its work back cannot keep the server from stopping, and is reported.
func TestR256_ShutdownGivesUpOnAQueueAtItsDeadline(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		core, logs := observer.New(zap.WarnLevel)
		stuck := make(chan struct{})
		done := serveQueues(t.Context(), func(context.Context) { <-stuck })
		shutdown, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()

		began := time.Now()
		waitForQueues(shutdown, done, zap.New(core))

		require.Equal(t, 15*time.Second, time.Since(began))
		require.Equal(t, 1, logs.Len())
		close(stuck)
	})
}
