package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// specSecretProviderListExample is the verbatim
// components/examples/SecretProviderListResponse of the Gravitino v2.0.0
// secrets.yaml.
const specSecretProviderListExample = `{
	"code": 0,
	"providers": [
		{
			"name": "memory",
			"type": "memory"
		}
	]
}`

func TestListSecretProviders(t *testing.T) {
	var gotPath string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(specSecretProviderListExample))
	}))
	defer server.Close()

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	got, err := c.ListSecretProviders(context.Background(), "my metalake")
	if err != nil {
		t.Fatalf("ListSecretProviders() error = %v", err)
	}

	if want := "/api/metalakes/my metalake/secrets/providers"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
	if got.Code != 0 {
		t.Errorf("Code = %d, want 0", got.Code)
	}
	if len(got.Providers) != 1 || got.Providers[0].Name != "memory" || got.Providers[0].Type != "memory" {
		t.Errorf("Providers = %+v, want the memory provider", got.Providers)
	}
}

func TestListSecretProvidersPropagatesHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":1001,"type":"AuthorizationException","message":"denied"}`))
	}))
	defer server.Close()

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	got, err := c.ListSecretProviders(context.Background(), "ml")
	if err == nil {
		t.Fatal("expected an error for HTTP 403")
	}
	if got != nil {
		t.Errorf("result = %+v, want nil on error", got)
	}
}
