package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

// TestCheckIndexesSupported covers the version gate for the Gravitino 1.3.1
// IndexSpec additions: the server version is queried only when an index uses a
// data-skipping type or carries custom properties.
func TestCheckIndexesSupported(t *testing.T) {
	tests := []struct {
		name        string
		server      string
		probeFails  bool
		indexes     []models.Index
		wantErr     string
		wantVersion bool
	}{
		{
			name:        "1.3.0 with a data-skipping type",
			server:      "1.3.0",
			indexes:     []models.Index{{IndexType: "data_skipping_minmax", FieldNames: [][]string{{"id"}}}},
			wantErr:     `index type(s) data_skipping_minmax require Gravitino >= 1.3.1, but the server reports version "1.3.0"`,
			wantVersion: true,
		},
		{
			name:        "1.3.0 with index properties",
			server:      "1.3.0",
			indexes:     []models.Index{{IndexType: "unique_key", Properties: map[string]string{"granularity": "3"}}},
			wantErr:     `the index properties require Gravitino >= 1.3.1, but the server reports version "1.3.0"`,
			wantVersion: true,
		},
		{
			name:   "1.3.0 with both",
			server: "1.3.0",
			indexes: []models.Index{
				{IndexType: "unique_key"},
				{IndexType: "data_skipping_set", Properties: map[string]string{"granularity": "1"}},
			},
			wantErr:     `index type(s) data_skipping_set and the index properties require Gravitino >= 1.3.1`,
			wantVersion: true,
		},
		{
			name:        "1.3.1 with both",
			server:      "1.3.1",
			indexes:     []models.Index{{IndexType: "data_skipping_bloom_filter", Properties: map[string]string{"granularity": "1"}}},
			wantVersion: true,
		},
		{
			name:        "1.3.0 with 1.3.0 indexes only",
			server:      "1.3.0",
			indexes:     []models.Index{{IndexType: "primary_key", FieldNames: [][]string{{"id"}}}},
			wantVersion: false,
		},
		{
			name:        "no indexes",
			server:      "1.3.0",
			wantVersion: false,
		},
		{
			name:        "1.3.1 rejects a 2.0.0 index type",
			server:      "1.3.1",
			indexes:     []models.Index{{IndexType: "data_skipping_text", FieldNames: [][]string{{"payload"}}}},
			wantErr:     `index type(s) data_skipping_text require Gravitino >= 2.0.0, but the server reports version "1.3.1"`,
			wantVersion: true,
		},
		{
			name:   "1.3.1 rejects every 2.0.0 index type, sorted",
			server: "1.3.1",
			indexes: []models.Index{
				{IndexType: "DATA_SKIPPING_USEARCH"},
				{IndexType: "data_skipping_annoy"},
				{IndexType: "data_skipping_vector_similarity"},
			},
			wantErr:     `index type(s) data_skipping_annoy, data_skipping_usearch, data_skipping_vector_similarity require Gravitino >= 2.0.0`,
			wantVersion: true,
		},
		{
			name:        "2.0.0 accepts a 2.0.0 index type",
			server:      "2.0.0",
			indexes:     []models.Index{{IndexType: "data_skipping_text", FieldNames: [][]string{{"payload"}}}},
			wantVersion: true,
		},
		{
			name:   "2.0.0 accepts the 1.3.1 values too",
			server: "2.0.0",
			indexes: []models.Index{
				{IndexType: "data_skipping_set", Properties: map[string]string{"granularity": "1"}},
				{IndexType: "data_skipping_usearch"},
			},
			wantVersion: true,
		},
		{
			name:        "1.3.0 reports the strongest requirement",
			server:      "1.3.0",
			indexes:     []models.Index{{IndexType: "data_skipping_minmax"}, {IndexType: "data_skipping_ngrambfv1", Properties: map[string]string{"granularity": "1"}}},
			wantErr:     `index type(s) data_skipping_ngrambfv1 require Gravitino >= 2.0.0, but the server reports version "1.3.0"`,
			wantVersion: true,
		},
		{
			name:        "a failed version probe fails closed for a 2.0.0 index type",
			probeFails:  true,
			indexes:     []models.Index{{IndexType: "data_skipping_tokenbfv1"}},
			wantErr:     `cannot verify that index type(s) data_skipping_tokenbfv1 are supported by the server`,
			wantVersion: true,
		},
		{
			name:        "an unparsable version fails closed for a 2.0.0 index type",
			server:      "not-a-version",
			indexes:     []models.Index{{IndexType: "data_skipping_tokenbfv1"}},
			wantErr:     `require Gravitino >= 2.0.0, but the server reports version "not-a-version"`,
			wantVersion: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			versionCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/version" {
					t.Errorf("unexpected path %q", r.URL.Path)
				}
				versionCalls++
				if tt.probeFails {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
				fmt.Fprintf(w, `{"code":0,"version":{"version":%q,"compileDate":"2026-01-01","gitCommit":"abc"}}`, tt.server)
			}))
			defer server.Close()

			c, err := New(server.URL, nil)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}

			err = c.CheckIndexesSupported(context.Background(), tt.indexes)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("CheckIndexesSupported() error = %v, want none", err)
			case tt.wantErr != "" && err == nil:
				t.Fatalf("CheckIndexesSupported() = nil, want %q", tt.wantErr)
			case tt.wantErr != "" && !strings.Contains(err.Error(), tt.wantErr):
				t.Errorf("CheckIndexesSupported() error = %q, want it to contain %q", err, tt.wantErr)
			}

			if gotVersion := versionCalls > 0; gotVersion != tt.wantVersion {
				t.Errorf("GET /api/version called = %v, want %v", gotVersion, tt.wantVersion)
			}
		})
	}
}

// TestCheckMinimumVersion covers the permissive existence gate used by the
// resources and data sources that a later Gravitino release introduced. An
// unknown version is treated as current, matching AtLeast.
func TestCheckMinimumVersion(t *testing.T) {
	tests := []struct {
		name        string
		server      string
		probe       bool
		major       int
		minor       int
		patch       int
		wantErr     string
		wantVersion bool
	}{
		{
			name:  "unknown version is permissive",
			major: 1, minor: 2, patch: 0,
		},
		{
			name:   "1.1.1 rejects the 1.2.0 function API",
			server: "1.1.1",
			probe:  true,
			major:  1, minor: 2, patch: 0,
			wantErr:     `the gravitino_function resource requires Gravitino >= 1.2.0, but the server reports version "1.1.1"`,
			wantVersion: true,
		},
		{
			name:   "1.2.0 accepts the 1.2.0 function API",
			server: "1.2.0",
			probe:  true,
			major:  1, minor: 2, patch: 0,
			wantVersion: true,
		},
		{
			name:   "1.3.0 accepts the 1.3.0 view API",
			server: "1.3.0",
			probe:  true,
			major:  1, minor: 3, patch: 0,
			wantVersion: true,
		},
		{
			name:   "1.2.1 rejects the 1.3.0 view API",
			server: "1.2.1",
			probe:  true,
			major:  1, minor: 3, patch: 0,
			wantErr:     `the gravitino_view resource requires Gravitino >= 1.3.0, but the server reports version "1.2.1"`,
			wantVersion: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			versionCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/version" {
					t.Errorf("unexpected path %q", r.URL.Path)
				}
				versionCalls++
				w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
				fmt.Fprintf(w, `{"code":0,"version":{"version":%q,"compileDate":"2026-01-01","gitCommit":"abc"}}`, tt.server)
			}))
			defer server.Close()

			c, err := New(server.URL, nil)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			if tt.probe {
				if err := c.DetectServerVersion(context.Background()); err != nil {
					t.Fatalf("DetectServerVersion() error = %v", err)
				}
			}

			feature := "the gravitino_function resource"
			if tt.minor == 3 {
				feature = "the gravitino_view resource"
			}
			err = c.CheckMinimumVersion(tt.major, tt.minor, tt.patch, feature)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("CheckMinimumVersion() error = %v, want none", err)
			case tt.wantErr != "" && err == nil:
				t.Fatalf("CheckMinimumVersion() = nil, want %q", tt.wantErr)
			case tt.wantErr != "" && !strings.Contains(err.Error(), tt.wantErr):
				t.Errorf("CheckMinimumVersion() error = %q, want it to contain %q", err, tt.wantErr)
			}

			if gotVersion := versionCalls > 0; gotVersion != tt.wantVersion {
				t.Errorf("GET /api/version called = %v, want %v", gotVersion, tt.wantVersion)
			}
		})
	}
}

// TestCheckRemovedIn covers the upper-bound gate used by a resource or data
// source whose endpoint Gravitino 2.0.0 removed. An unknown version stays
// permissive, and a version detected earlier is reused without a second probe.
func TestCheckRemovedIn(t *testing.T) {
	tests := []struct {
		name        string
		server      string
		detect      bool
		failProbe   bool
		wantErr     string
		wantVersion bool
	}{
		{
			name:        "unknown version is permissive",
			wantVersion: true,
		},
		{
			name:        "a failing version probe is permissive",
			failProbe:   true,
			wantVersion: true,
		},
		{
			name:        "1.3.1 still serves the endpoint",
			server:      "1.3.1",
			detect:      true,
			wantVersion: true,
		},
		{
			name:        "2.0.0 removed it",
			server:      "2.0.0",
			detect:      true,
			wantErr:     `the gravitino_policy_association resource is not available on Gravitino >= 2.0.0, which removed it; the server reports version "2.0.0". Policies are selected through tags there: use gravitino_tag_policy_association to attach a policy to a tag, together with gravitino_tag_association to attach the tag to metadata objects.`,
			wantVersion: true,
		},
		{
			name:        "2.1.0 removed it",
			server:      "2.1.0",
			detect:      true,
			wantErr:     `not available on Gravitino >= 2.0.0`,
			wantVersion: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			versionCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/version" {
					t.Errorf("unexpected path %q", r.URL.Path)
				}
				versionCalls++
				if tt.failProbe {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
				fmt.Fprintf(w, `{"code":0,"version":{"version":%q,"compileDate":"2026-01-01","gitCommit":"abc"}}`, tt.server)
			}))
			defer server.Close()

			c, err := New(server.URL, nil)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			if tt.detect {
				if err := c.DetectServerVersion(context.Background()); err != nil {
					t.Fatalf("DetectServerVersion() error = %v", err)
				}
			}

			err = c.CheckRemovedIn(context.Background(), 2, 0, 0, "the gravitino_policy_association resource",
				"Policies are selected through tags there: use gravitino_tag_policy_association to attach a policy to a tag, "+
					"together with gravitino_tag_association to attach the tag to metadata objects.")
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("CheckRemovedIn() error = %v, want none", err)
			case tt.wantErr != "" && err == nil:
				t.Fatalf("CheckRemovedIn() = nil, want %q", tt.wantErr)
			case tt.wantErr != "" && !strings.Contains(err.Error(), tt.wantErr):
				t.Errorf("CheckRemovedIn() error = %q, want it to contain %q", err, tt.wantErr)
			}

			if got := versionCalls > 0; got != tt.wantVersion {
				t.Errorf("GET /api/version called = %v, want %v", got, tt.wantVersion)
			}
			if tt.detect && versionCalls != 1 {
				t.Errorf("GET /api/version called %d times, want 1 (the detected version must be reused)", versionCalls)
			}
		})
	}
}

// TestGetVersion
func TestGetVersion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"code":    0,
			"version": map[string]string{"version": "1.3.0", "compileDate": "28/06/2026", "gitCommit": "abc"},
		})
	}))
	defer server.Close()

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	got, err := c.GetVersion(context.Background())
	if err != nil {
		t.Fatalf("GetVersion() error = %v", err)
	}
	if got.Code != 0 {
		t.Fatalf("Code = %d, want 0", got.Code)
	}
	if got.Version.Version != "1.3.0" {
		t.Fatalf("Version.Version = %q, want 1.3.0", got.Version.Version)
	}
	if got.Version.CompileDate != "28/06/2026" {
		t.Fatalf("Version.CompileDate = %q", got.Version.CompileDate)
	}
}
