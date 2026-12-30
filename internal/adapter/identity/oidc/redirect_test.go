package oidc_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/trypando/pando/internal/adapter/api"
	"github.com/trypando/pando/internal/adapter/identity/oidc"
	"github.com/trypando/pando/internal/errs"
)

// TestR043_OIDCDiscoveryIsNotReadOverPlainHTTPAfterARedirect asserts that an
// https issuer whose server redirects to plain http is refused: the discovery
// document names the keys every sign-in is checked against.
func TestR043_OIDCDiscoveryIsNotReadOverPlainHTTPAfterARedirect(t *testing.T) {
	var issuer string
	asked := false
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = true
		at := "http://" + r.Host
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": at + "/auth",
			"token_endpoint": at + "/token", "jwks_uri": at + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	}))
	t.Cleanup(plain.Close)
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(secure.Close)
	issuer = secure.URL
	a := oidc.New().WithHTTPClient(&http.Client{Transport: secure.Client().Transport})
	raw, _ := json.Marshal(map[string]any{"issuer": issuer, "client_id": "c", "client_secret": "s"})
	require.NoError(t, a.Configure(context.Background(), raw))
	err := a.HealthCheck(context.Background())
	require.Error(t, err)
	require.Contains(t, errs.As(err).Message, "plain http")
	_, err = a.Begin(context.Background(), api.BeginRequest{Endpoints: api.Endpoints{CallbackURL: "https://pando.example.com/cb"}, State: "s"})
	require.Error(t, err)
	require.False(t, asked, "nothing is asked for over plain http")
}
