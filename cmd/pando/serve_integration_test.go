//go:build integration

package main

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/trypando/pando/internal/core/spec"
	"github.com/trypando/pando/internal/core/state"
)

// heldDetection is a database with one app whose detection is queued, and whose
// repository host answers nothing. fetching receives when a server asks it.
func heldDetection(t *testing.T) (db *state.DB, dsn, appID string, fetching <-chan struct{}) {
	t.Helper()
	db, dsn = connectedURL(t)
	asked := make(chan struct{}, 8)
	host := &http.Server{ReadHeaderTimeout: time.Minute, Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		<-r.Context().Done()
	})}
	// Not on loopback, which a fetch may never reach.
	ln, err := net.Listen("tcp", net.JoinHostPort(hostAddress(t), "0"))
	require.NoError(t, err)
	go func() { _ = host.Serve(ln) }()
	t.Cleanup(func() { _ = host.Close() })

	users := state.NewUsers(db)
	require.NoError(t, users.EnsureLocalAdapter(t.Context()))
	owner, err := users.Create(t.Context(), state.LocalAdapterID, "owner", "", "Owner", "", false)
	require.NoError(t, err)
	app, err := state.NewApps(db).Create(t.Context(), "notes", "notes", owner.ID, owner.ID,
		spec.Source{Type: spec.SourceGit, URL: "http://" + ln.Addr().String() + "/notes.git"})
	require.NoError(t, err)
	_, err = state.NewDetections(db).Queue(t.Context(), app.ID)
	require.NoError(t, err)
	return db, dsn, app.ID, asked
}

// hostAddress is an address of this machine other than loopback.
func hostAddress(t *testing.T) string {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	require.NoError(t, err)
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	t.Skip("this machine has no private address to serve a repository from")
	return ""
}

// serverEnv configures serve to use dsn and addr, and to keep its files in a
// directory of the test's.
func serverEnv(t *testing.T, dsn, addr string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PANDO_DATABASE_URL", dsn)
	t.Setenv("PANDO_SERVER_ADDR", addr)
	t.Setenv("PANDO_SERVER_WORK_DIR", dir)
	t.Setenv("PANDO_SERVER_TOKEN_KEY_PATH", filepath.Join(dir, "token.key"))
	t.Setenv("PANDO_SERVER_CLUSTER_DIR", filepath.Join(dir, "cluster"))
}

// requireQueued asserts that the app's detection waits for the next server:
// not failed, and claimed by nobody.
func requireQueued(t *testing.T, db *state.DB, appID string) {
	t.Helper()
	detections := state.NewDetections(db)
	got, err := detections.Get(t.Context(), appID)
	require.NoError(t, err)
	require.Equal(t, state.DetectionRunning, got.Status, "%s", got.Body)
	claimed, err := detections.Claim(t.Context(), 1)
	require.NoError(t, err)
	require.Equal(t, []string{appID}, claimed)
}

// TestR256_AStoppedServerHandsItsDetectionBack asserts that the server waits
// for its queues before it closes the database they hand their work back
// through.
func TestR256_AStoppedServerHandsItsDetectionBack(t *testing.T) {
	db, dsn, appID, fetching := heldDetection(t)
	serverEnv(t, dsn, "127.0.0.1:0")

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, "") }()
	select {
	case <-fetching:
	case err := <-done:
		t.Fatalf("the server ended before it fetched the source: %v", err)
	case <-time.After(time.Minute):
		t.Fatal("the source was never fetched")
	}
	stop()

	require.NoError(t, <-done)
	requireQueued(t, db, appID)
}

// TestR256_AServerWhosePortIsTakenHandsItsDetectionBack asserts the same of a
// server that cannot listen, which says so.
func TestR256_AServerWhosePortIsTakenHandsItsDetectionBack(t *testing.T) {
	db, dsn, appID, _ := heldDetection(t)
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = taken.Close() }()
	serverEnv(t, dsn, taken.Addr().String())

	require.ErrorContains(t, serve(t.Context(), ""), "address already in use")
	requireQueued(t, db, appID)
}
