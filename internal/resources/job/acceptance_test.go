package job_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/provider"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func jobTestAccProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"gravitino": providerserver.NewProtocol6WithError(provider.New("test")()),
	}
}

// TestAccJobResource_Create runs a create through Terraform Core against a mock
// that answers the spec's JobResponse. It fails hard ("Provider produced
// inconsistent result after apply" / "Provider returned invalid result object
// after apply") if any planned attribute is not reproduced exactly in state.
//
// The mock is stateful about the job run: POST /jobs/runs stores it and
// GET /jobs/runs/{jobId} returns it, so the post-apply refresh and plan see the
// same job.
func TestAccJobResource_Create(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/metalakes/ml/jobs/runs":
			_, _ = w.Write([]byte(jobResponseExample))
		case r.Method == http.MethodGet && r.URL.Path == "/api/metalakes/ml/jobs/runs/job-12345":
			// Refresh: a terminal job is returned unchanged and Delete must not
			// try to cancel it.
			_, _ = w.Write([]byte(jobResponseExample))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: jobTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_job" "this" {
  metalake     = "ml"
  job_template = "test_run_get"
  job_conf     = { arg1 = "value1", arg2 = "value2" }
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_job.this", "id", "ml.job-12345"),
					resource.TestCheckResourceAttr("gravitino_job.this", "job_id", "job-12345"),
					resource.TestCheckResourceAttr("gravitino_job.this", "status", "succeeded"),
					resource.TestCheckResourceAttr("gravitino_job.this", "job_template", "test_run_get"),
					resource.TestCheckResourceAttr("gravitino_job.this", "metalake", "ml"),
					resource.TestCheckResourceAttr("gravitino_job.this", "job_conf.arg1", "value1"),
					resource.TestCheckResourceAttr("gravitino_job.this", "job_conf.arg2", "value2"),
					resource.TestCheckResourceAttr("gravitino_job.this", "audit.creator", "anonymous"),
					resource.TestCheckResourceAttr("gravitino_job.this", "audit.create_time", "2025-08-12T02:14:28Z"),
				),
			},
		},
	})
}

// TestAccJobResource_IncludeOutput drives the opt-in output path through
// Terraform Core. The run itself takes no output parameter, so the resource
// reads the job back once with includeOutput=true; the mock answers the output
// request and the plain refresh (Delete reads the job without output), which
// proves stdout/stderr and the nested runtime template are valid planned and
// applied state.
func TestAccJobResource_IncludeOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/metalakes/ml/jobs/runs":
			_, _ = w.Write([]byte(jobResponseV2Example))
		case r.Method == http.MethodGet && r.URL.Path == "/api/metalakes/ml/jobs/runs/job-12345":
			if r.URL.Query().Get("includeOutput") == "true" {
				_, _ = w.Write([]byte(jobResponseWithOutputExample))
				return
			}
			_, _ = w.Write([]byte(jobResponseV2Example))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: jobTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_job" "this" {
  metalake         = "ml"
  job_template     = "test_run_get"
  include_output   = true
  output_max_lines = 2
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_job.this", "include_output", "true"),
					resource.TestCheckResourceAttr("gravitino_job.this", "output_max_lines", "2"),
					resource.TestCheckResourceAttr("gravitino_job.this", "stdout.#", "2"),
					resource.TestCheckResourceAttr("gravitino_job.this", "stdout.0", "Hello from the job"),
					resource.TestCheckResourceAttr("gravitino_job.this", "stdout.1", "done"),
					resource.TestCheckResourceAttr("gravitino_job.this", "stderr.#", "1"),
					resource.TestCheckResourceAttr("gravitino_job.this", "stderr.0", "warning: something"),
					resource.TestCheckResourceAttr("gravitino_job.this", "runtime_job_template.name", "test_run_get"),
					resource.TestCheckResourceAttr("gravitino_job.this", "runtime_job_template.job_type", "shell"),
					resource.TestCheckResourceAttr("gravitino_job.this", "runtime_job_template.executable",
						"https://repo.example.com/jobs/test-job.sh"),
					resource.TestCheckResourceAttr("gravitino_job.this", "runtime_job_template.arguments.0", "value1"),
					resource.TestCheckResourceAttr("gravitino_job.this", "runtime_job_template.audit.creator", "anonymous"),
				),
			},
		},
	})
}

// TestAccJobResource_UpdateIncludeOutput changes the output preference of an
// existing run through Terraform Core. It proves the update plan sees the three
// output-dependent computed attributes as unknown (so a fetched value cannot
// contradict the plan) and that the update re-reads the run instead of starting
// a new one.
func TestAccJobResource_UpdateIncludeOutput(t *testing.T) {
	runs := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/metalakes/ml/jobs/runs":
			runs++
			_, _ = w.Write([]byte(jobResponseV2Example))
		case r.Method == http.MethodGet && r.URL.Path == "/api/metalakes/ml/jobs/runs/job-12345":
			if r.URL.Query().Get("includeOutput") == "true" {
				_, _ = w.Write([]byte(jobResponseWithOutputExample))
				return
			}
			_, _ = w.Write([]byte(jobResponseV2Example))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: jobTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_job" "this" {
  metalake     = "ml"
  job_template = "test_run_get"
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_job.this", "include_output", "false"),
					resource.TestCheckNoResourceAttr("gravitino_job.this", "stdout.0"),
				),
			},
			{
				Config: `
resource "gravitino_job" "this" {
  metalake       = "ml"
  job_template   = "test_run_get"
  include_output = true
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_job.this", "include_output", "true"),
					resource.TestCheckResourceAttr("gravitino_job.this", "stdout.#", "2"),
					resource.TestCheckResourceAttr("gravitino_job.this", "stdout.0", "Hello from the job"),
					resource.TestCheckResourceAttr("gravitino_job.this", "stderr.0", "warning: something"),
					func(_ *terraform.State) error {
						if runs != 1 {
							return fmt.Errorf("changing include_output started %d runs, want the original one", runs)
						}
						return nil
					},
				),
			},
		},
	})
}
