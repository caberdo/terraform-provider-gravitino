package job_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"
	res "github.com/gravitino/terraform-provider-gravitino/internal/resources/job"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourcetest"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// jobResponseExample is the exact `JobResponse` example of the Gravitino v1.3.0
// jobs spec (docs/open-api/jobs.yaml, components/examples/JobResponse).
const jobResponseExample = `{
  "code": 0,
  "job": {
    "jobId": "job-12345",
    "jobTemplateName": "test_run_get",
    "status": "succeeded",
    "audit": {
      "createTime": "2025-08-12T02:14:28.205023Z",
      "creator": "anonymous"
    }
  }
}`

// noSuchMetalakeExceptionExample is a real Gravitino 404 payload: an HTTP 404
// carrying application code 1003. It guards against detecting "not found" from
// the payload's `code` field instead of the HTTP status.
const noSuchMetalakeExceptionExample = `{
  "code": 1003,
  "type": "NoSuchMetalakeException",
  "message": "Failed to operate job(s) [job-12345] operation [GET] under metalake [test_metalake], reason [NoSuchMetalakeException]",
  "stack": [
    "org.apache.gravitino.exceptions.NoSuchMetalakeException: Metalake test_metalake does not exist",
    "..."
  ]
}`

const jobsRunsPath = "/api/metalakes/test_metalake/jobs/runs"

func newJobResource(t *testing.T, serverURL string) *res.JobResource {
	t.Helper()
	c, err := client.New(serverURL, nil)
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}
	r := res.New().(*res.JobResource)
	r.SetClient(c)
	return r
}

func jobSchema(t *testing.T, r resource.Resource) schema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func jobRaw(t *testing.T, s schema.Schema, model res.JobResourceModel) tftypes.Value {
	t.Helper()
	obj, diags := types.ObjectValueFrom(context.Background(), s.Type().(types.ObjectType).AttributeTypes(), model)
	if diags.HasError() {
		t.Fatalf("failed to build object from model: %v", diags)
	}
	raw, err := obj.ToTerraformValue(context.Background())
	if err != nil {
		t.Fatalf("failed to convert object to terraform value: %v", err)
	}
	return raw
}

// jobPlanModel is the plan Terraform hands to Create: the configured attributes
// are known, every computed attribute is unknown.
func jobPlanModel(jobConf types.Map) res.JobResourceModel {
	return res.JobResourceModel{
		ID:                 types.StringUnknown(),
		Metalake:           types.StringValue("test_metalake"),
		JobTemplate:        types.StringValue("test_run_get"),
		JobConf:            jobConf,
		IncludeOutput:      types.BoolValue(false),
		OutputMaxLines:     types.Int64Null(),
		OutputMaxBytes:     types.Int64Null(),
		JobID:              types.StringUnknown(),
		Status:             types.StringUnknown(),
		QueuedAt:           types.StringUnknown(),
		StartedAt:          types.StringUnknown(),
		FinishedAt:         types.StringUnknown(),
		RuntimeJobTemplate: types.ObjectUnknown(models.JobTemplateAttrTypes),
		Stdout:             types.ListUnknown(types.StringType),
		Stderr:             types.ListUnknown(types.StringType),
		Audit:              types.ObjectUnknown(res.AuditAttrTypes),
	}
}

func jobStateModel(status string) res.JobResourceModel {
	return res.JobResourceModel{
		ID:                 types.StringValue("test_metalake.job-12345"),
		Metalake:           types.StringValue("test_metalake"),
		JobTemplate:        types.StringValue("test_run_get"),
		JobConf:            types.MapNull(types.StringType),
		IncludeOutput:      types.BoolValue(false),
		OutputMaxLines:     types.Int64Null(),
		OutputMaxBytes:     types.Int64Null(),
		JobID:              types.StringValue("job-12345"),
		Status:             types.StringValue(status),
		QueuedAt:           types.StringNull(),
		StartedAt:          types.StringNull(),
		FinishedAt:         types.StringNull(),
		RuntimeJobTemplate: types.ObjectNull(models.JobTemplateAttrTypes),
		Stdout:             types.ListNull(types.StringType),
		Stderr:             types.ListNull(types.StringType),
		Audit:              types.ObjectNull(res.AuditAttrTypes),
	}
}

func jobNullModel() res.JobResourceModel {
	return res.JobResourceModel{
		ID:                 types.StringNull(),
		Metalake:           types.StringNull(),
		JobTemplate:        types.StringNull(),
		JobConf:            types.MapNull(types.StringType),
		IncludeOutput:      types.BoolNull(),
		OutputMaxLines:     types.Int64Null(),
		OutputMaxBytes:     types.Int64Null(),
		JobID:              types.StringNull(),
		Status:             types.StringNull(),
		QueuedAt:           types.StringNull(),
		StartedAt:          types.StringNull(),
		FinishedAt:         types.StringNull(),
		RuntimeJobTemplate: types.ObjectNull(models.JobTemplateAttrTypes),
		Stdout:             types.ListNull(types.StringType),
		Stderr:             types.ListNull(types.StringType),
		Audit:              types.ObjectNull(res.AuditAttrTypes),
	}
}

// jobResponseWithStatus builds a spec-shaped JobResponse whose status can be
// varied, so terminal and in-flight jobs can be told apart.
func jobResponseWithStatus(status string) string {
	return `{"code":0,"job":{"jobId":"job-12345","jobTemplateName":"test_run_get","status":"` + status +
		`","audit":{"createTime":"2025-08-12T02:14:28.205023Z","creator":"anonymous"}}}`
}

func assertJSONEqual(t *testing.T, want string, got []byte) {
	resourcetest.AssertJSONEqualUnordered(t, want, got)
}

// TestJobResourceModelMatchesSchema keeps the Terraform model and the nested
// audit object in lockstep with the schema.
func TestJobResourceModelMatchesSchema(t *testing.T) {
	resp := &resource.SchemaResponse{}
	res.New().Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", resp.Diagnostics)
	}
	modeltest.AssertSchemaMatches(t, res.JobResourceModel{}, resp.Schema.Attributes, resp.Schema.Blocks)

	audit, ok := resp.Schema.Attributes["audit"].(schema.ObjectAttribute)
	if !ok {
		t.Fatalf("audit attribute = %T, want schema.ObjectAttribute", resp.Schema.Attributes["audit"])
	}
	modeltest.AssertAttributesMatch(t, models.AuditTFSDK{}, modeltest.Keys(audit.AttributeTypes))

	runtimeTemplate, ok := resp.Schema.Attributes["runtime_job_template"].(schema.ObjectAttribute)
	if !ok {
		t.Fatalf("runtime_job_template attribute = %T, want schema.ObjectAttribute",
			resp.Schema.Attributes["runtime_job_template"])
	}
	modeltest.AssertAttributesMatch(t, models.JobTemplateTFSDK{}, modeltest.Keys(runtimeTemplate.AttributeTypes))
}

func TestJobResource_Schema(t *testing.T) {
	r := res.New()

	metaResp := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{}, metaResp)
	if metaResp.TypeName != "gravitino_job" {
		t.Fatalf("expected gravitino_job, got %s", metaResp.TypeName)
	}

	s := jobSchema(t, r)
	for _, name := range []string{
		"id", "metalake", "job_template", "job_conf", "include_output",
		"output_max_lines", "output_max_bytes", "job_id", "status", "queued_at",
		"started_at", "finished_at", "runtime_job_template", "stdout", "stderr", "audit",
	} {
		if _, ok := s.Attributes[name]; !ok {
			t.Errorf("missing attribute %s", name)
		}
	}

	// The pre-v1.3.0 job attributes must be gone: a job is a run of a template,
	// not a user-named record with parameters/schedule.
	for _, gone := range []string{"name", "template", "schedule", "parameters", "properties"} {
		if _, ok := s.Attributes[gone]; ok {
			t.Errorf("attribute %s must no longer exist", gone)
		}
	}
}

func TestJobResource_Create(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
		gotQuery  string
		gotBody   []byte
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobResponseExample))
	}))
	defer server.Close()

	r := newJobResource(t, server.URL)
	ctx := context.Background()
	s := jobSchema(t, r)

	plan := jobPlanModel(types.MapValueMust(types.StringType, map[string]attr.Value{
		"arg1": types.StringValue("value1"),
		"arg2": types.StringValue("value2"),
	}))

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: jobRaw(t, s, plan)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	if gotMethod != http.MethodPost || gotPath != jobsRunsPath {
		t.Fatalf("expected POST %s, got %s %s", jobsRunsPath, gotMethod, gotPath)
	}
	// A run without include_output must not send a single output parameter.
	if gotQuery != "" {
		t.Fatalf("expected no query parameters, got %q", gotQuery)
	}
	assertJSONEqual(t, `{"jobTemplateName":"test_run_get","jobConf":{"arg1":"value1","arg2":"value2"}}`, gotBody)

	var state res.JobResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("failed to read created state: %v", resp.Diagnostics)
	}

	if got := state.ID.ValueString(); got != "test_metalake.job-12345" {
		t.Errorf("expected id test_metalake.job-12345, got %s", got)
	}
	if got := state.JobID.ValueString(); got != "job-12345" {
		t.Errorf("expected job_id job-12345, got %s", got)
	}
	if got := state.Status.ValueString(); got != "succeeded" {
		t.Errorf("expected status succeeded, got %s", got)
	}
	if got := state.JobTemplate.ValueString(); got != "test_run_get" {
		t.Errorf("expected job_template test_run_get, got %s", got)
	}
	if got := state.Metalake.ValueString(); got != "test_metalake" {
		t.Errorf("expected metalake test_metalake, got %s", got)
	}
	for _, name := range []string{"queued_at", "started_at", "finished_at"} {
		var v types.String
		resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root(name), &v)...)
		if !v.IsNull() {
			t.Errorf("expected %s to be null when the API omits it, got %s", name, v.ValueString())
		}
	}

	var jobConf map[string]string
	resp.Diagnostics.Append(state.JobConf.ElementsAs(ctx, &jobConf, false)...)
	if want := map[string]string{"arg1": "value1", "arg2": "value2"}; !reflect.DeepEqual(jobConf, want) {
		t.Errorf("expected job_conf %v, got %v", want, jobConf)
	}

	var audit models.AuditTFSDK
	resp.Diagnostics.Append(state.Audit.As(ctx, &audit, basetypes.ObjectAsOptions{})...)
	if got := audit.Creator.ValueString(); got != "anonymous" {
		t.Errorf("expected audit.creator anonymous, got %s", got)
	}
	if got := audit.CreateTime.ValueString(); got != "2025-08-12T02:14:28Z" {
		t.Errorf("expected audit.create_time 2025-08-12T02:14:28Z, got %s", got)
	}
	if !audit.LastModifiedTime.IsNull() {
		t.Errorf("expected audit.last_modified_time to be null, got %s", audit.LastModifiedTime.ValueString())
	}
}

// TestJobResource_Create_WithoutJobConf guards the omitempty contract of
// JobRunRequest: no job_conf must produce no jobConf key at all.
func TestJobResource_Create_WithoutJobConf(t *testing.T) {
	var gotBody []byte

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobResponseExample))
	}))
	defer server.Close()

	r := newJobResource(t, server.URL)
	ctx := context.Background()
	s := jobSchema(t, r)

	plan := jobPlanModel(types.MapNull(types.StringType))
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: jobRaw(t, s, plan)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	assertJSONEqual(t, `{"jobTemplateName":"test_run_get"}`, gotBody)
}

func TestJobResource_Read_NotFoundRemovesResource(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(noSuchMetalakeExceptionExample))
	}))
	defer server.Close()

	r := newJobResource(t, server.URL)
	ctx := context.Background()
	s := jobSchema(t, r)

	state := jobStateModel("started")
	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("a 404 must remove the resource from state, not fail: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatalf("expected the job to be removed from state, got %s", resp.State.Raw)
	}
}

func TestJobResource_Read(t *testing.T) {
	var (
		gotPath  string
		gotQuery string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobResponseWithStatus("succeeded")))
	}))
	defer server.Close()

	r := newJobResource(t, server.URL)
	ctx := context.Background()
	s := jobSchema(t, r)

	state := jobStateModel("started")
	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotPath != jobsRunsPath+"/job-12345" {
		t.Fatalf("expected GET %s/job-12345, got %s", jobsRunsPath, gotPath)
	}
	if gotQuery != "" {
		t.Fatalf("a read without include_output must not send output parameters, got %q", gotQuery)
	}

	var refreshed res.JobResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &refreshed)...)
	if got := refreshed.Status.ValueString(); got != "succeeded" {
		t.Errorf("expected the refreshed status succeeded, got %s", got)
	}
	if got := refreshed.ID.ValueString(); got != "test_metalake.job-12345" {
		t.Errorf("expected id test_metalake.job-12345, got %s", got)
	}
}

// TestJobResource_Delete_CancelsRunningJob proves Delete interrupts a job that
// can still make progress, since the API offers no way to delete a job record.
func TestJobResource_Delete_CancelsRunningJob(t *testing.T) {
	var (
		cancelCalled bool
		cancelPath   string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == jobsRunsPath+"/job-12345":
			_, _ = w.Write([]byte(jobResponseWithStatus("started")))
		case r.Method == http.MethodPost && r.URL.Path == jobsRunsPath+"/job-12345":
			cancelCalled = true
			cancelPath = r.URL.Path
			_, _ = w.Write([]byte(jobResponseWithStatus("canceled")))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	r := newJobResource(t, server.URL)
	ctx := context.Background()
	s := jobSchema(t, r)

	state := jobStateModel("started")
	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if !cancelCalled {
		t.Fatal("expected a running job to be cancelled with POST /jobs/runs/{jobId}")
	}
	if cancelPath != jobsRunsPath+"/job-12345" {
		t.Fatalf("expected cancel POST to %s/job-12345, got %s", jobsRunsPath, cancelPath)
	}
}

// TestJobResource_Delete_TerminalStatusDoesNotCancel proves Delete leaves a
// finished job alone: the server rejects cancelling a terminal job.
func TestJobResource_Delete_TerminalStatusDoesNotCancel(t *testing.T) {
	var cancelCalled bool

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.Method == http.MethodPost {
			cancelCalled = true
			_, _ = w.Write([]byte(jobResponseWithStatus("succeeded")))
			return
		}
		_, _ = w.Write([]byte(jobResponseWithStatus("succeeded")))
	}))
	defer server.Close()

	for _, status := range []string{"succeeded", "failed", "canceled"} {
		t.Run(status, func(t *testing.T) {
			cancelCalled = false
			r := newJobResource(t, server.URL)
			ctx := context.Background()
			s := jobSchema(t, r)

			state := jobStateModel(status)
			resp := &resource.DeleteResponse{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}
			r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if cancelCalled {
				t.Fatalf("a %s job is terminal and must not be cancelled", status)
			}
		})
	}
}

func TestJobResource_ImportState(t *testing.T) {
	r := res.New().(resource.ResourceWithImportState)

	ctx := context.Background()
	s := jobSchema(t, r.(resource.Resource))

	resp := &resource.ImportStateResponse{
		State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, jobNullModel())},
	}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "my_metalake.job-12345"}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	for attr, want := range map[string]string{
		"metalake": "my_metalake",
		"job_id":   "job-12345",
		"id":       "my_metalake.job-12345",
	} {
		var got types.String
		resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root(attr), &got)...)
		if got.ValueString() != want {
			t.Errorf("expected %s %q, got %q", attr, want, got.ValueString())
		}
	}
}

func TestJobResource_ImportState_Invalid(t *testing.T) {
	r := res.New().(resource.ResourceWithImportState)

	ctx := context.Background()
	s := jobSchema(t, r.(resource.Resource))

	for _, id := range []string{"no_dot_here", ".x", "x."} {
		t.Run(id, func(t *testing.T) {
			resp := &resource.ImportStateResponse{
				State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, jobNullModel())},
			}
			r.ImportState(ctx, resource.ImportStateRequest{ID: id}, resp)

			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error for import ID %q", id)
			}
		})
	}
}

// jobResponseV2Example is the exact `JobResponse` example of the Gravitino
// v2.0.0 jobs spec (docs/open-api/jobs.yaml, components/examples/JobResponse).
const jobResponseV2Example = `{
  "code": 0,
  "job": {
    "jobId": "job-12345",
    "jobTemplateName": "test_run_get",
    "status": "succeeded",
    "audit": {
      "createTime": "2025-08-12T02:14:28.205023Z",
      "creator": "anonymous"
    },
    "queuedAt": "2025-08-12T02:14:28.205023Z",
    "startedAt": "2025-08-12T02:14:31.098231Z",
    "finishedAt": "2025-08-12T02:15:03.512847Z",
    "runtimeJobTemplate": {
      "name": "test_run_get",
      "jobType": "shell",
      "comment": "Test shell job template",
      "executable": "https://repo.example.com/jobs/test-job.sh",
      "arguments": ["value1", "value2"],
      "environments": {},
      "customFields": {},
      "scripts": ["https://repo.example.com/jobs/common.sh"],
      "audit": {
        "createTime": "2025-08-12T02:00:00.000000Z",
        "creator": "anonymous"
      }
    }
  }
}`

// jobResponseWithOutputExample is jobResponseV2Example plus the stdout/stderr
// arrays the v2.0.0 Job schema documents for includeOutput=true.
const jobResponseWithOutputExample = `{
  "code": 0,
  "job": {
    "jobId": "job-12345",
    "jobTemplateName": "test_run_get",
    "status": "succeeded",
    "audit": {
      "createTime": "2025-08-12T02:14:28.205023Z",
      "creator": "anonymous"
    },
    "queuedAt": "2025-08-12T02:14:28.205023Z",
    "startedAt": "2025-08-12T02:14:31.098231Z",
    "finishedAt": "2025-08-12T02:15:03.512847Z",
    "runtimeJobTemplate": {
      "name": "test_run_get",
      "jobType": "shell",
      "comment": "Test shell job template",
      "executable": "https://repo.example.com/jobs/test-job.sh",
      "arguments": ["value1", "value2"],
      "environments": {},
      "customFields": {},
      "scripts": ["https://repo.example.com/jobs/common.sh"],
      "audit": {
        "createTime": "2025-08-12T02:00:00.000000Z",
        "creator": "anonymous"
      }
    },
    "stdout": ["Hello from the job", "done"],
    "stderr": ["warning: something"]
  }
}`

// TestJobResource_Create_IncludeOutput proves an opt-in run reads the output
// back once: the run itself accepts no output parameter, so the resource issues
// a second GET with includeOutput=true.
func TestJobResource_Create_IncludeOutput(t *testing.T) {
	var (
		runCalls   int
		outputPath string
		outputQry  url.Values
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == jobsRunsPath:
			runCalls++
			_, _ = w.Write([]byte(jobResponseV2Example))
		case r.Method == http.MethodGet && r.URL.Path == jobsRunsPath+"/job-12345":
			outputPath = r.URL.Path
			outputQry = r.URL.Query()
			_, _ = w.Write([]byte(jobResponseWithOutputExample))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	r := newJobResource(t, server.URL)
	ctx := context.Background()
	s := jobSchema(t, r)

	plan := jobPlanModel(types.MapNull(types.StringType))
	plan.IncludeOutput = types.BoolValue(true)
	plan.OutputMaxLines = types.Int64Value(2)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: jobRaw(t, s, plan)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if runCalls != 1 {
		t.Fatalf("expected exactly one run, got %d", runCalls)
	}
	if outputPath != jobsRunsPath+"/job-12345" {
		t.Fatalf("expected GET %s/job-12345, got %q", jobsRunsPath, outputPath)
	}
	if got := outputQry.Get("includeOutput"); got != "true" {
		t.Errorf("includeOutput = %q, want true", got)
	}
	if got := outputQry.Get("outputMaxLines"); got != "2" {
		t.Errorf("outputMaxLines = %q, want 2", got)
	}

	var state res.JobResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("failed to read created state: %v", resp.Diagnostics)
	}

	var stdout, stderr []string
	resp.Diagnostics.Append(state.Stdout.ElementsAs(ctx, &stdout, false)...)
	resp.Diagnostics.Append(state.Stderr.ElementsAs(ctx, &stderr, false)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("failed to decode output: %v", resp.Diagnostics)
	}
	if want := []string{"Hello from the job", "done"}; !reflect.DeepEqual(stdout, want) {
		t.Errorf("stdout = %v, want %v", stdout, want)
	}
	if want := []string{"warning: something"}; !reflect.DeepEqual(stderr, want) {
		t.Errorf("stderr = %v, want %v", stderr, want)
	}

	var template models.JobTemplateTFSDK
	resp.Diagnostics.Append(state.RuntimeJobTemplate.As(ctx, &template, basetypes.ObjectAsOptions{})...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("failed to decode runtime_job_template: %v", resp.Diagnostics)
	}
	if got := template.Name.ValueString(); got != "test_run_get" {
		t.Errorf("runtime_job_template.name = %q", got)
	}
}

// TestJobResource_Create_NoOutputKeepsOutputNull proves a default run never asks
// for output: one request, no query parameter, null stdout/stderr.
func TestJobResource_Create_NoOutputKeepsOutputNull(t *testing.T) {
	var (
		calls  int
		query  string
		method string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		method = r.Method
		query = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobResponseWithOutputExample))
	}))
	defer server.Close()

	r := newJobResource(t, server.URL)
	ctx := context.Background()
	s := jobSchema(t, r)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: s, Raw: jobRaw(t, s, jobPlanModel(types.MapNull(types.StringType)))},
	}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if calls != 1 || method != http.MethodPost {
		t.Fatalf("expected a single POST with no follow-up read, got %d calls (last %s)", calls, method)
	}
	if query != "" {
		t.Fatalf("expected no query parameters, got %q", query)
	}

	var state res.JobResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("failed to read created state: %v", resp.Diagnostics)
	}
	if !state.Stdout.IsNull() || !state.Stderr.IsNull() {
		t.Error("stdout/stderr must stay null when include_output is false, even if the server sends output")
	}
	if state.RuntimeJobTemplate.IsNull() {
		t.Error("runtime_job_template is reported with every job and must be populated")
	}
}

// TestJobResource_Update_OutputPreference proves the output preferences are
// read preferences: changing them re-reads the immutable run instead of starting
// a new one.
func TestJobResource_Update_OutputPreference(t *testing.T) {
	var (
		outsideCalls int
		outputQry    url.Values
		runCalls     int
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == jobsRunsPath:
			runCalls++
			_, _ = w.Write([]byte(jobResponseV2Example))
		case r.Method == http.MethodGet && r.URL.Path == jobsRunsPath+"/job-12345":
			outsideCalls++
			outputQry = r.URL.Query()
			_, _ = w.Write([]byte(jobResponseWithOutputExample))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	r := newJobResource(t, server.URL)
	ctx := context.Background()
	s := jobSchema(t, r)

	state := jobStateModel("succeeded")
	plan := jobStateModel("succeeded")
	plan.IncludeOutput = types.BoolValue(true)
	plan.RuntimeJobTemplate = types.ObjectUnknown(models.JobTemplateAttrTypes)
	plan.Stdout = types.ListUnknown(types.StringType)
	plan.Stderr = types.ListUnknown(types.StringType)

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: jobRaw(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)},
	}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if runCalls != 0 {
		t.Fatal("changing include_output must not start a new job run")
	}
	if outsideCalls != 1 {
		t.Fatalf("expected one read, got %d", outsideCalls)
	}
	if got := outputQry.Get("includeOutput"); got != "true" {
		t.Errorf("includeOutput = %q, want true", got)
	}

	var refreshed res.JobResourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &refreshed)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("failed to read updated state: %v", resp.Diagnostics)
	}
	if refreshed.Stdout.IsNull() || refreshed.Stderr.IsNull() {
		t.Error("expected the update to store the fetched output")
	}
}

func TestJobResource_Update_ImmutableAttributeRejected(t *testing.T) {
	var calls int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobResponseV2Example))
	}))
	defer server.Close()

	r := newJobResource(t, server.URL)
	ctx := context.Background()
	s := jobSchema(t, r)

	state := jobStateModel("succeeded")
	plan := jobStateModel("succeeded")
	plan.JobTemplate = types.StringValue("another_template")

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: jobRaw(t, s, plan)},
		State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)},
	}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for a changed job_template")
	}
	if calls != 0 {
		t.Fatal("a rejected update must not reach the API")
	}
	if got := resp.Diagnostics.Errors()[0].Summary(); !strings.Contains(got, "Job update not supported") {
		t.Errorf("summary = %q", got)
	}
}

func TestJobResource_Read_RequiresGravitino200(t *testing.T) {
	jobsCalls := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`))
			return
		}
		jobsCalls++
		_, _ = w.Write([]byte(jobResponseWithOutputExample))
	}))
	defer server.Close()

	c, err := client.New(server.URL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	if err := c.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}
	r := res.New().(*res.JobResource)
	r.SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, r)

	state := jobStateModel("succeeded")
	state.IncludeOutput = types.BoolValue(true)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: jobRaw(t, s, state)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic for include_output on Gravitino 1.3.1")
	}
	if jobsCalls != 0 {
		t.Fatal("the provider must not send the output request to an older server")
	}
	if got := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(got, "requires Gravitino >= 2.0.0") {
		t.Errorf("detail = %q", got)
	}
}
