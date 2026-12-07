package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

// queryRecorder is a jobs endpoint that records the query string of the last
// request and answers with an empty job payload.
type queryRecorder struct {
	path  string
	query url.Values
	calls int
}

func newJobsServer(t *testing.T, recorder *queryRecorder) *client.Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.calls++
		recorder.path = r.URL.Path
		recorder.query = r.URL.Query()
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(`{"code":0,"jobs":[],"job":{"jobId":"job-12345"}}`))
	}))
	t.Cleanup(server.Close)

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	return c
}

// assertQuery compares the issued query with the expected parameters, so a
// renamed or missing parameter fails instead of silently widening the filter.
func assertQuery(t *testing.T, got url.Values, want map[string]string) {
	t.Helper()

	names := make([]string, 0, len(got))
	for name := range got {
		names = append(names, name)
	}
	sort.Strings(names)

	expected := make([]string, 0, len(want))
	for name, value := range want {
		expected = append(expected, name)
		if got := got.Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	sort.Strings(expected)

	if len(names) != len(expected) {
		t.Fatalf("query parameters = %v, want %v", names, expected)
	}
	for i := range names {
		if names[i] != expected[i] {
			t.Fatalf("query parameters = %v, want %v", names, expected)
		}
	}
}

func TestListJobsQuery(t *testing.T) {
	tests := []struct {
		name string
		opts *models.JobListOptions
		want map[string]string
	}{
		{
			name: "nil options send no parameter",
			opts: nil,
		},
		{
			name: "zero options send no parameter",
			opts: &models.JobListOptions{},
		},
		{
			name: "every filter and sort uses the jobs.yaml name",
			opts: &models.JobListOptions{
				JobTemplateName: "test_run_get",
				QueuedAfter:     "2026-08-18T00:00:00Z",
				StartedAfter:    "2026-08-18T01:00:00Z",
				FinishedAfter:   "2026-08-18T02:00:00Z",
				SortBy:          "startedAt",
				SortOrder:       "asc",
			},
			want: map[string]string{
				"jobTemplateName": "test_run_get",
				"queuedAfter":     "2026-08-18T00:00:00Z",
				"startedAfter":    "2026-08-18T01:00:00Z",
				"finishedAfter":   "2026-08-18T02:00:00Z",
				"sortBy":          "startedAt",
				"sortOrder":       "asc",
			},
		},
		{
			name: "only the configured fields are sent",
			opts: &models.JobListOptions{SortBy: "finishedAt", SortOrder: "desc"},
			want: map[string]string{"sortBy": "finishedAt", "sortOrder": "desc"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &queryRecorder{}
			c := newJobsServer(t, recorder)

			if _, err := c.ListJobs(context.Background(), "test_metalake", tt.opts); err != nil {
				t.Fatalf("ListJobs() error = %v", err)
			}
			if recorder.path != "/api/metalakes/test_metalake/jobs/runs" {
				t.Fatalf("path = %q", recorder.path)
			}
			assertQuery(t, recorder.query, tt.want)
		})
	}
}

func TestGetJobOutputQuery(t *testing.T) {
	tests := []struct {
		name   string
		output *models.JobOutputOptions
		want   map[string]string
	}{
		{
			name:   "nil output sends no parameter",
			output: nil,
		},
		{
			name:   "output without caps only opts in",
			output: &models.JobOutputOptions{},
			want:   map[string]string{"includeOutput": "true"},
		},
		{
			name:   "caps are sent as integers",
			output: &models.JobOutputOptions{MaxLines: 100, MaxBytes: 4096},
			want: map[string]string{
				"includeOutput":  "true",
				"outputMaxLines": "100",
				"outputMaxBytes": "4096",
			},
		},
		{
			name:   "non-positive caps are left to the server",
			output: &models.JobOutputOptions{MaxLines: -1},
			want:   map[string]string{"includeOutput": "true"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &queryRecorder{}
			c := newJobsServer(t, recorder)

			if _, err := c.GetJob(context.Background(), "test_metalake", "job-12345", tt.output); err != nil {
				t.Fatalf("GetJob() error = %v", err)
			}
			if recorder.path != "/api/metalakes/test_metalake/jobs/runs/job-12345" {
				t.Fatalf("path = %q", recorder.path)
			}
			assertQuery(t, recorder.query, tt.want)
		})
	}
}
