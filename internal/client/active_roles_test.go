package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestActiveRolesHeaderValue(t *testing.T) {
	tests := []struct {
		name  string
		roles []string
		want  string
	}{
		{name: "unset", roles: nil, want: ""},
		{name: "empty set", roles: []string{}, want: ""},
		{name: "one role", roles: []string{"analyst"}, want: "analyst"},
		{
			name:  "several roles are sorted deterministically",
			roles: []string{"reader", "analyst"},
			want:  "analyst,reader",
		},
		{
			name:  "duplicates collapse",
			roles: []string{"reader", "analyst", "reader"},
			want:  "analyst,reader",
		},
		// The Gravitino documentation matches ALL and NONE before decoding, so
		// they must be sent verbatim rather than percent-encoded.
		{name: "ALL keyword", roles: []string{"ALL"}, want: "ALL"},
		{name: "NONE keyword", roles: []string{"NONE"}, want: "NONE"},
		{
			name:  "non-ASCII role is percent-encoded per the documentation example",
			roles: []string{"vrf_角色"},
			want:  "vrf_%E8%A7%92%E8%89%B2",
		},
		{
			name:  "a comma inside a name stays one entry",
			roles: []string{"a,b"},
			want:  "a%2Cb",
		},
		{
			name:  "a literal percent is escaped",
			roles: []string{"100%"},
			want:  "100%25",
		},
		{
			name:  "a percent escape is not double-decoded",
			roles: []string{"%41LL"},
			want:  "%2541LL",
		},
		{
			name:  "encoded space is part of the name",
			roles: []string{"data analyst"},
			want:  "data%20analyst",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ActiveRolesHeaderValue(tt.roles); got != tt.want {
				t.Fatalf("ActiveRolesHeaderValue(%q) = %q, want %q", tt.roles, got, tt.want)
			}
			// A Terraform set has no order; the same configuration must send the
			// same header on every call.
			if got := ActiveRolesHeaderValue(tt.roles); got != tt.want {
				t.Fatalf("ActiveRolesHeaderValue is not deterministic: %q, want %q", got, tt.want)
			}
		})
	}
}

// headerAuthProvider is an AuthProvider that only proves the active-roles header
// does not replace the authentication header.
type headerAuthProvider struct{}

func (headerAuthProvider) Header(context.Context) (string, string, error) {
	return "Authorization", "Bearer token", nil
}

func TestClientSendsActiveRolesOnEveryRequest(t *testing.T) {
	var seen []string
	var authorization []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get(ActiveRolesHeader))
		authorization = append(authorization, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer server.Close()

	c, err := New(server.URL, headerAuthProvider{}, WithActiveRoles([]string{"reader", "vrf_角色"}))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	ctx := context.Background()
	var result map[string]interface{}
	calls := []struct {
		name string
		call func() error
	}{
		{"create", func() error { return c.Post(ctx, "/metalakes", map[string]string{"name": "m"}, &result) }},
		{"read", func() error { return c.Get(ctx, "/metalakes/m", &result) }},
		{"update", func() error { return c.Put(ctx, "/metalakes/m", map[string]string{"name": "m"}, &result) }},
		{"patch", func() error { return c.Patch(ctx, "/metalakes/m", map[string]string{"inUse": "false"}, &result) }},
		{"delete", func() error { return c.Delete(ctx, "/metalakes/m", &result) }},
	}
	for _, call := range calls {
		if err := call.call(); err != nil {
			t.Fatalf("%s: %v", call.name, err)
		}
	}

	want := "reader,vrf_%E8%A7%92%E8%89%B2"
	if len(seen) != len(calls) {
		t.Fatalf("server saw %d requests, want %d", len(seen), len(calls))
	}
	for i, got := range seen {
		if got != want {
			t.Errorf("%s: %s = %q, want %q", calls[i].name, ActiveRolesHeader, got, want)
		}
		if authorization[i] != "Bearer token" {
			t.Errorf("%s: Authorization = %q, want the auth provider header", calls[i].name, authorization[i])
		}
	}
}

func TestClientSendsNoActiveRolesHeaderWhenUnset(t *testing.T) {
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get(ActiveRolesHeader))
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer server.Close()

	c, err := New(server.URL, nil, WithActiveRoles(nil))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	var result map[string]interface{}
	if err := c.Get(context.Background(), "/metalakes", &result); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if len(seen) != 1 || seen[0] != "" {
		t.Fatalf("%s = %q, want no header", ActiveRolesHeader, seen)
	}
	if _, ok := c.headers[ActiveRolesHeader]; ok {
		t.Fatalf("an empty role set must not register the header: %v", c.headers)
	}
}
