package saml_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/trypando/pando/internal/adapter/api"
	"github.com/trypando/pando/internal/adapter/identity/saml"
	"github.com/trypando/pando/internal/errs"
)

// TestR043_SAMLMetadataIsNotReadOverPlainHTTPAfterARedirect asserts that an
// https metadata URL whose server redirects to plain http is refused. The
// metadata carries the certificate every sign-in is checked against, so whoever
// can change a plain http answer could otherwise sign in as anyone.
func TestR043_SAMLMetadataIsNotReadOverPlainHTTPAfterARedirect(t *testing.T) {
	attacker := newSigningIdP(t)
	asked := false
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked = true
		_, _ = w.Write([]byte(attacker.metadata()))
	}))
	t.Cleanup(plain.Close)
	redirect := func(to string) *saml.Adapter {
		secure := httptest.NewTLSServer(http.RedirectHandler(to, http.StatusFound))
		t.Cleanup(secure.Close)
		a := saml.New().WithHTTPClient(&http.Client{Transport: secure.Client().Transport})
		raw, _ := json.Marshal(map[string]any{"idp_metadata_url": secure.URL + "/md"})
		require.NoError(t, a.Configure(context.Background(), raw))
		return a
	}

	a := redirect(plain.URL)
	_, err := a.Begin(context.Background(), api.BeginRequest{Endpoints: endpoints, State: "s"})
	require.Error(t, err, "a sign-in was started from metadata read over plain http")
	err = a.HealthCheck(context.Background())
	require.Error(t, err)
	require.Contains(t, errs.As(err).Message, "plain http")
	require.False(t, asked, "nothing is asked for over plain http")

	// A redirect that stays on https is followed.
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(attacker.metadata()))
	}))
	t.Cleanup(secure.Close)
	require.NoError(t, redirect(secure.URL).HealthCheck(context.Background()))
}
