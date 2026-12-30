package idphttp_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/trypando/pando/internal/adapter/identity/idphttp"
)

// TestR043_ARedirectFromHTTPSToPlainHTTPIsRefused asserts that the client
// refuses that redirect wherever it comes in a chain.
func TestR043_ARedirectFromHTTPSToPlainHTTPIsRefused(t *testing.T) {
	plain := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(plain.Close)
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/first" {
			http.Redirect(w, r, "/second", http.StatusFound)
			return
		}
		http.Redirect(w, r, plain.URL, http.StatusFound)
	}))
	t.Cleanup(secure.Close)

	_, err := get(idphttp.Client(secure.Client()), secure.URL+"/first")
	require.ErrorIs(t, err, idphttp.ErrPlainHTTP)
}

// TestTheRedirectLimitStillHolds asserts that a loop of redirects ends, since
// setting CheckRedirect takes net/http's own limit away.
func TestTheRedirectLimitStillHolds(t *testing.T) {
	asked := 0
	loop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		http.Redirect(w, r, "/again", http.StatusFound)
	}))
	t.Cleanup(loop.Close)

	_, err := get(idphttp.Client(nil), loop.URL)
	require.ErrorContains(t, err, "stopped after 10 redirects")
	require.Equal(t, 10, asked)
}

// TestAClientsOwnRedirectRuleIsKept asserts that the client's own rule still
// decides on a redirect this one allows.
func TestAClientsOwnRedirectRuleIsKept(t *testing.T) {
	srv := httptest.NewServer(http.RedirectHandler("/elsewhere", http.StatusFound))
	t.Cleanup(srv.Close)
	own := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	status, err := get(idphttp.Client(own), srv.URL)
	require.NoError(t, err)
	require.Equal(t, http.StatusFound, status)
}

func get(c *http.Client, url string) (int, error) {
	resp, err := c.Get(url)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, resp.Body.Close()
}
