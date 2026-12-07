package job_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	ds "github.com/gravitino/terraform-provider-gravitino/internal/datasources/job"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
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

// jobListResponseExample is the exact `JobListResponse` example of the spec.
const jobListResponseExample = `{
  "code": 0,
  "jobs": [
    {
      "jobId": "job-12345",
      "jobTemplateName": "test_run_get",
      "status": "succeeded",
      "audit": {
        "createTime": "2025-08-12T02:14:28.205023Z",
        "creator": "anonymous"
      }
    },
    {
      "jobId": "job-67890",
      "jobTemplateName": "test_run_get_spark",
      "status": "failed",
      "audit": {
        "createTime": "2025-08-12T02:14:28.205023Z",
        "creator": "anonymous"
      }
    }
  ]
}`

// noSuchJobExceptionExample is the spec's `NoSuchJobException` 404 payload.
const noSuchJobExceptionExample = `{
  "code": 1003,
  "type": "NoSuchJobException",
  "message": "Failed to operate job(s) [job-12345] operation [GET] under metalake [test_metalake], reason [NoSuchJobException]",
  "stack": [
    "org.apache.gravitino.exceptions.NoSuchJobException: Job xxx does not exist",
    "..."
  ]
}`

const jobsRunsPath = "/api/metalakes/test_metalake/jobs/runs"

// jobItem mirrors ds.JobItemAttrTypes so a nested list value can be decoded into
// a struct in assertions.
type jobItem struct {
	JobID              types.String `tfsdk:"job_id"`
	JobTemplate        types.String `tfsdk:"job_template"`
	Status             types.String `tfsdk:"status"`
	QueuedAt           types.String `tfsdk:"queued_at"`
	StartedAt          types.String `tfsdk:"started_at"`
	FinishedAt         types.String `tfsdk:"finished_at"`
	RuntimeJobTemplate types.Object `tfsdk:"runtime_job_template"`
	Audit              types.Object `tfsdk:"audit"`
}

// jobConfig builds the get data source configuration with every optional and
// computed attribute unset, so a test only has to set what it exercises.
func jobConfig(metalake, jobID string) ds.JobDataSourceModel {
	return ds.JobDataSourceModel{
		Metalake:           types.StringValue(metalake),
		JobID:              types.StringValue(jobID),
		IncludeOutput:      types.BoolNull(),
		OutputMaxLines:     types.Int64Null(),
		OutputMaxBytes:     types.Int64Null(),
		JobTemplate:        types.StringNull(),
		Status:             types.StringNull(),
		QueuedAt:           types.StringNull(),
		StartedAt:          types.StringNull(),
		FinishedAt:         types.StringNull(),
		RuntimeJobTemplate: types.ObjectNull(models.JobTemplateAttrTypes),
		Stdout:             types.ListNull(types.StringType),
		Stderr:             types.ListNull(types.StringType),
		Audit:              types.ObjectNull(ds.AuditAttrTypes),
	}
}

// jobsConfig builds the list data source configuration with every optional and
// computed attribute unset.
func jobsConfig() ds.JobsDataSourceModel {
	return ds.JobsDataSourceModel{
		Metalake:      types.StringValue("test_metalake"),
		JobTemplate:   types.StringNull(),
		QueuedAfter:   types.StringNull(),
		StartedAfter:  types.StringNull(),
		FinishedAfter: types.StringNull(),
		SortBy:        types.StringNull(),
		SortOrder:     types.StringNull(),
		Jobs:          types.ListNull(types.ObjectType{AttrTypes: ds.JobItemAttrTypes}),
	}
}

func jobSchema(t *testing.T, d datasource.DataSource) schema.Schema {
	t.Helper()
	resp := &datasource.SchemaResponse{}
	d.Schema(context.Background(), datasource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

func jobRaw(t *testing.T, s schema.Schema, model interface{}) tftypes.Value {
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

func newGetClient(t *testing.T, serverURL string) *client.Client {
	t.Helper()
	c, err := client.New(serverURL, nil)
	if err != nil {
		t.Fatalf("failed to build client: %v", err)
	}
	return c
}

func TestJobDataSource_Metadata(t *testing.T) {
	d := ds.NewGetDataSource()
	resp := &datasource.MetadataResponse{}
	d.Metadata(context.Background(), datasource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_job" {
		t.Fatalf("expected gravitino_job, got %s", resp.TypeName)
	}
}

func TestJobsDataSource_Metadata(t *testing.T) {
	d := ds.NewListDataSource()
	resp := &datasource.MetadataResponse{}
	d.Metadata(context.Background(), datasource.MetadataRequest{}, resp)
	if resp.TypeName != "gravitino_jobs" {
		t.Fatalf("expected gravitino_jobs, got %s", resp.TypeName)
	}
}

func TestJobDataSource_Read(t *testing.T) {
	var (
		gotPath  string
		gotQuery string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobResponseExample))
	}))
	defer server.Close()

	d := ds.NewGetDataSource()
	c := newGetClient(t, server.URL)
	d.(*ds.JobDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	config := jobConfig("test_metalake", "job-12345")

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotPath != jobsRunsPath+"/job-12345" {
		t.Fatalf("expected GET %s/job-12345, got %s", jobsRunsPath, gotPath)
	}
	// A read without include_output must not send a single output parameter.
	if gotQuery != "" {
		t.Fatalf("expected no query parameters without include_output, got %q", gotQuery)
	}

	var state ds.JobDataSourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if got := state.JobID.ValueString(); got != "job-12345" {
		t.Errorf("expected job_id job-12345, got %s", got)
	}
	if got := state.JobTemplate.ValueString(); got != "test_run_get" {
		t.Errorf("expected job_template test_run_get, got %s", got)
	}
	if got := state.Status.ValueString(); got != "succeeded" {
		t.Errorf("expected status succeeded, got %s", got)
	}
	if !state.QueuedAt.IsNull() {
		t.Errorf("expected queued_at to be null when the API omits it, got %s", state.QueuedAt.ValueString())
	}
	if !state.StartedAt.IsNull() {
		t.Errorf("expected started_at to be null when the API omits it, got %s", state.StartedAt.ValueString())
	}
	if !state.FinishedAt.IsNull() {
		t.Errorf("expected finished_at to be null when the API omits it, got %s", state.FinishedAt.ValueString())
	}

	var audit models.AuditTFSDK
	resp.Diagnostics.Append(state.Audit.As(ctx, &audit, basetypes.ObjectAsOptions{})...)
	if got := audit.Creator.ValueString(); got != "anonymous" {
		t.Errorf("expected audit.creator anonymous, got %s", got)
	}
	if got := audit.CreateTime.ValueString(); got != "2025-08-12T02:14:28Z" {
		t.Errorf("expected audit.create_time 2025-08-12T02:14:28Z, got %s", got)
	}
}

func TestJobDataSource_Read_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(noSuchJobExceptionExample))
	}))
	defer server.Close()

	d := ds.NewGetDataSource()
	c := newGetClient(t, server.URL)
	d.(*ds.JobDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	config := jobConfig("test_metalake", "job-12345")

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a diagnostic for a missing job")
	}
	if len(resp.Diagnostics.Errors()) != 1 {
		t.Fatalf("expected exactly one error diagnostic, got %v", resp.Diagnostics.Errors())
	}
	errDiag := resp.Diagnostics.Errors()[0]
	if !strings.Contains(errDiag.Summary(), "Job \"job-12345\" not found") {
		t.Errorf("expected a not-found summary, got %q", errDiag.Summary())
	}
	if !strings.Contains(errDiag.Detail(), "test_metalake") {
		t.Errorf("expected the metalake to be named in the detail, got %q", errDiag.Detail())
	}
}

func TestJobsDataSource_Read(t *testing.T) {
	var (
		gotPath  string
		gotQuery string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobListResponseExample))
	}))
	defer server.Close()

	d := ds.NewListDataSource()
	c := newGetClient(t, server.URL)
	d.(*ds.JobsDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	config := jobsConfig()

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotPath != jobsRunsPath {
		t.Fatalf("expected GET %s, got %s", jobsRunsPath, gotPath)
	}
	// No filter argument means no query parameter at all, so a list on an older
	// server keeps the exact pre-2.0.0 request.
	if gotQuery != "" {
		t.Fatalf("expected no query parameters without filters, got %q", gotQuery)
	}

	items := jobItemsFromState(t, ctx, resp)
	if len(items) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(items))
	}
	if items[0].JobID.ValueString() != "job-12345" || items[0].JobTemplate.ValueString() != "test_run_get" {
		t.Errorf("unexpected first job: %+v", items[0])
	}
	if items[0].Status.ValueString() != "succeeded" {
		t.Errorf("expected the first job to have succeeded, got %s", items[0].Status.ValueString())
	}
	if items[1].JobID.ValueString() != "job-67890" || items[1].JobTemplate.ValueString() != "test_run_get_spark" {
		t.Errorf("unexpected second job: %+v", items[1])
	}
	if items[1].Status.ValueString() != "failed" {
		t.Errorf("expected the second job to have failed, got %s", items[1].Status.ValueString())
	}
	if !items[0].QueuedAt.IsNull() || !items[0].StartedAt.IsNull() || !items[0].FinishedAt.IsNull() {
		t.Error("expected the timestamps the API omits to stay null")
	}
	if !items[0].RuntimeJobTemplate.IsNull() {
		t.Error("expected runtime_job_template to be null when the API omits it")
	}

	var audit models.AuditTFSDK
	resp.Diagnostics.Append(items[0].Audit.As(ctx, &audit, basetypes.ObjectAsOptions{})...)
	if got := audit.Creator.ValueString(); got != "anonymous" {
		t.Errorf("expected audit.creator anonymous, got %s", got)
	}
}

func TestJobsDataSource_Read_FilterByTemplate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobListResponseExample))
	}))
	defer server.Close()

	d := ds.NewListDataSource()
	c := newGetClient(t, server.URL)
	d.(*ds.JobsDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	config := jobsConfig()
	config.JobTemplate = types.StringValue("test_run_get_spark")

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	items := jobItemsFromState(t, ctx, resp)
	if len(items) != 1 {
		t.Fatalf("expected the filter to leave 1 job, got %d", len(items))
	}
	if got := items[0].JobID.ValueString(); got != "job-67890" {
		t.Errorf("expected job-67890, got %s", got)
	}
}

func jobItemsFromState(t *testing.T, ctx context.Context, resp *datasource.ReadResponse) []jobItem {
	t.Helper()

	var state ds.JobsDataSourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("failed to read state: %v", resp.Diagnostics)
	}

	var items []jobItem
	resp.Diagnostics.Append(state.Jobs.ElementsAs(ctx, &items, false)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("failed to decode jobs list: %v", resp.Diagnostics)
	}
	return items
}

func TestJobDataSource_ModelMatchesSchema(t *testing.T) {
	resp := &datasource.SchemaResponse{}
	ds.NewGetDataSource().Schema(context.Background(), datasource.SchemaRequest{}, resp)
	modeltest.AssertSchemaMatches(t, ds.JobDataSourceModel{}, resp.Schema.Attributes, resp.Schema.Blocks)

	template, ok := resp.Schema.Attributes["runtime_job_template"].(schema.ObjectAttribute)
	if !ok {
		t.Fatalf("runtime_job_template attribute = %T, want schema.ObjectAttribute",
			resp.Schema.Attributes["runtime_job_template"])
	}
	modeltest.AssertAttributesMatch(t, models.JobTemplateTFSDK{}, modeltest.Keys(template.AttributeTypes))
}

func TestJobsDataSource_ModelMatchesSchema(t *testing.T) {
	resp := &datasource.SchemaResponse{}
	ds.NewListDataSource().Schema(context.Background(), datasource.SchemaRequest{}, resp)
	modeltest.AssertSchemaMatches(t, ds.JobsDataSourceModel{}, resp.Schema.Attributes, resp.Schema.Blocks)

	items, ok := resp.Schema.Attributes["jobs"].(schema.ListNestedAttribute)
	if !ok {
		t.Fatalf("jobs attribute = %T, want schema.ListNestedAttribute", resp.Schema.Attributes["jobs"])
	}
	modeltest.AssertAttributesMatch(t, jobItem{}, modeltest.Keys(items.NestedObject.Attributes))

	template, ok := items.NestedObject.Attributes["runtime_job_template"].(schema.ObjectAttribute)
	if !ok {
		t.Fatalf("jobs.runtime_job_template attribute = %T, want schema.ObjectAttribute",
			items.NestedObject.Attributes["runtime_job_template"])
	}
	modeltest.AssertAttributesMatch(t, models.JobTemplateTFSDK{}, modeltest.Keys(template.AttributeTypes))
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
// arrays that the v2.0.0 Job schema documents for a request with
// includeOutput=true; the spec's example payload omits them.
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

// jobListResponseV2Example is the exact `JobListResponse` example of the v2.0.0
// jobs spec, which reports runtimeJobTemplate and statusCounts.
const jobListResponseV2Example = `{
  "code": 0,
  "jobs": [
    {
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
    },
    {
      "jobId": "job-67890",
      "jobTemplateName": "test_run_get_spark",
      "status": "failed",
      "audit": {
        "createTime": "2025-08-12T02:14:28.205023Z",
        "creator": "anonymous"
      },
      "queuedAt": "2025-08-12T02:14:28.205023Z",
      "startedAt": "2025-08-12T02:14:35.442190Z",
      "finishedAt": "2025-08-12T02:15:47.891023Z"
    }
  ],
  "statusCounts": {
    "queued": 0,
    "started": 0,
    "failed": 1,
    "succeeded": 1,
    "cancelling": 0,
    "cancelled": 0
  }
}`

func TestJobDataSource_Read_IncludeOutput(t *testing.T) {
	var (
		gotPath  string
		gotQuery url.Values
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobResponseWithOutputExample))
	}))
	defer server.Close()

	d := ds.NewGetDataSource()
	c := newGetClient(t, server.URL)
	d.(*ds.JobDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	config := jobConfig("test_metalake", "job-12345")
	config.IncludeOutput = types.BoolValue(true)
	config.OutputMaxLines = types.Int64Value(2)
	config.OutputMaxBytes = types.Int64Value(4096)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotPath != jobsRunsPath+"/job-12345" {
		t.Fatalf("expected GET %s/job-12345, got %s", jobsRunsPath, gotPath)
	}
	if got := gotQuery.Get("includeOutput"); got != "true" {
		t.Errorf("expected includeOutput=true, got %q", got)
	}
	if got := gotQuery.Get("outputMaxLines"); got != "2" {
		t.Errorf("expected outputMaxLines=2, got %q", got)
	}
	if got := gotQuery.Get("outputMaxBytes"); got != "4096" {
		t.Errorf("expected outputMaxBytes=4096, got %q", got)
	}
	assertOnlyQueryKeys(t, gotQuery, "includeOutput", "outputMaxBytes", "outputMaxLines")

	var state ds.JobDataSourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("failed to read state: %v", resp.Diagnostics)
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
		t.Errorf("runtime_job_template.name = %q, want test_run_get", got)
	}
	if got := template.JobType.ValueString(); got != "shell" {
		t.Errorf("runtime_job_template.job_type = %q, want shell", got)
	}
	if got := template.Executable.ValueString(); got != "https://repo.example.com/jobs/test-job.sh" {
		t.Errorf("runtime_job_template.executable = %q", got)
	}
	var arguments []string
	resp.Diagnostics.Append(template.Arguments.ElementsAs(ctx, &arguments, false)...)
	if want := []string{"value1", "value2"}; !reflect.DeepEqual(arguments, want) {
		t.Errorf("runtime_job_template.arguments = %v, want %v (the placeholders are resolved)", arguments, want)
	}
	if !template.Jars.IsNull() || !template.ClassName.IsNull() {
		t.Error("a shell runtime template must leave the spark-only attributes null")
	}

	var audit models.AuditTFSDK
	resp.Diagnostics.Append(template.Audit.As(ctx, &audit, basetypes.ObjectAsOptions{})...)
	if got := audit.Creator.ValueString(); got != "anonymous" {
		t.Errorf("runtime_job_template.audit.creator = %q, want anonymous", got)
	}
}

func TestJobDataSource_Read_IncludeOutputWithoutCaps(t *testing.T) {
	var gotQuery url.Values

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobResponseV2Example))
	}))
	defer server.Close()

	d := ds.NewGetDataSource()
	c := newGetClient(t, server.URL)
	d.(*ds.JobDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	config := jobConfig("test_metalake", "job-12345")
	config.IncludeOutput = types.BoolValue(true)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	assertOnlyQueryKeys(t, gotQuery, "includeOutput")
	if got := gotQuery.Get("includeOutput"); got != "true" {
		t.Errorf("expected includeOutput=true, got %q", got)
	}
}

func TestJobDataSource_Read_OutputCapWithoutIncludeOutput(t *testing.T) {
	var calls int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobResponseV2Example))
	}))
	defer server.Close()

	d := ds.NewGetDataSource()
	c := newGetClient(t, server.URL)
	d.(*ds.JobDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	for _, tc := range []struct {
		name  string
		apply func(*ds.JobDataSourceModel)
		attr  string
	}{
		{
			name:  "output_max_lines",
			apply: func(m *ds.JobDataSourceModel) { m.OutputMaxLines = types.Int64Value(10) },
			attr:  "output_max_lines",
		},
		{
			name:  "output_max_bytes",
			apply: func(m *ds.JobDataSourceModel) { m.OutputMaxBytes = types.Int64Value(1024) },
			attr:  "output_max_bytes",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls = 0
			config := jobConfig("test_metalake", "job-12345")
			config.IncludeOutput = types.BoolValue(false)
			tc.apply(&config)

			resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
			d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

			if !resp.Diagnostics.HasError() {
				t.Fatal("expected a diagnostic when an output cap is set without include_output")
			}
			if calls != 0 {
				t.Fatal("a rejected configuration must not reach the API")
			}
			errDiag := resp.Diagnostics.Errors()[0]
			if got := errDiag.Summary(); !strings.Contains(got, "include_output must be true") {
				t.Errorf("summary = %q", got)
			}
			if got := errDiag.Detail(); !strings.Contains(got, tc.attr) {
				t.Errorf("detail = %q, want it to name %q", got, tc.attr)
			}
		})
	}
}

func TestJobDataSource_Read_RequiresGravitino200(t *testing.T) {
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

	d := ds.NewGetDataSource()
	c := newGetClient(t, server.URL)
	if err := c.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}
	d.(*ds.JobDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	config := jobConfig("test_metalake", "job-12345")
	config.IncludeOutput = types.BoolValue(true)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic for include_output on Gravitino 1.3.1")
	}
	if jobsCalls != 0 {
		t.Fatal("the provider must not send the output request to an older server")
	}
	errDiag := resp.Diagnostics.Errors()[0]
	if got := errDiag.Summary(); !strings.Contains(got, "Gravitino 2.0.0 or newer required") {
		t.Errorf("summary = %q", got)
	}
	if got := errDiag.Detail(); !strings.Contains(got, "requires Gravitino >= 2.0.0") ||
		!strings.Contains(got, `"1.3.1"`) {
		t.Errorf("detail = %q, want the required version and the reported one", got)
	}
}

func TestJobDataSource_Read_NoOutputIgnoresServerOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("includeOutput"); got != "" {
			t.Errorf("includeOutput must not be sent without include_output, got %q", got)
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobResponseV2Example))
	}))
	defer server.Close()

	d := ds.NewGetDataSource()
	c := newGetClient(t, server.URL)
	d.(*ds.JobDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, jobConfig("test_metalake", "job-12345"))}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var state ds.JobDataSourceModel
	resp.Diagnostics.Append(resp.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("failed to read state: %v", resp.Diagnostics)
	}
	if !state.Stdout.IsNull() || !state.Stderr.IsNull() {
		t.Error("stdout/stderr must stay null when include_output is false, even if the server sends output")
	}
	// runtime_job_template needs no opt-in: 2.0.0 reports it with every job.
	if state.RuntimeJobTemplate.IsNull() {
		t.Error("expected runtime_job_template to be populated from the job payload")
	}
}

func TestJobsDataSource_Read_FiltersSerialize(t *testing.T) {
	var gotQuery url.Values

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobListResponseV2Example))
	}))
	defer server.Close()

	d := ds.NewListDataSource()
	c := newGetClient(t, server.URL)
	d.(*ds.JobsDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	config := jobsConfig()
	config.JobTemplate = types.StringValue("test_run_get")
	config.QueuedAfter = types.StringValue("2026-08-18T00:00:00Z")
	config.StartedAfter = types.StringValue("2026-08-18T01:00:00Z")
	config.FinishedAfter = types.StringValue("2026-08-18T02:00:00Z")
	config.SortBy = types.StringValue("startedAt")
	config.SortOrder = types.StringValue("asc")

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	// The names are exactly the query parameters jobs.yaml declares.
	assertOnlyQueryKeys(t, gotQuery,
		"jobTemplateName", "queuedAfter", "startedAfter", "finishedAfter", "sortBy", "sortOrder")
	for name, want := range map[string]string{
		"jobTemplateName": "test_run_get",
		"queuedAfter":     "2026-08-18T00:00:00Z",
		"startedAfter":    "2026-08-18T01:00:00Z",
		"finishedAfter":   "2026-08-18T02:00:00Z",
		"sortBy":          "startedAt",
		"sortOrder":       "asc",
	} {
		if got := gotQuery.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestJobsDataSource_Read_RuntimeTemplate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(jobListResponseV2Example))
	}))
	defer server.Close()

	d := ds.NewListDataSource()
	c := newGetClient(t, server.URL)
	d.(*ds.JobsDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, jobsConfig())}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	items := jobItemsFromState(t, ctx, resp)
	if len(items) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(items))
	}
	if items[0].RuntimeJobTemplate.IsNull() {
		t.Fatal("expected the first job to carry its runtime_job_template")
	}
	if !items[1].RuntimeJobTemplate.IsNull() {
		t.Error("the second job has no runtime template in the payload and must stay null")
	}

	var template models.JobTemplateTFSDK
	resp.Diagnostics.Append(items[0].RuntimeJobTemplate.As(ctx, &template, basetypes.ObjectAsOptions{})...)
	if got := template.Name.ValueString(); got != "test_run_get" {
		t.Errorf("runtime_job_template.name = %q, want test_run_get", got)
	}
}

func TestJobsDataSource_Read_JobTemplateClientSideOnOlderServer(t *testing.T) {
	var gotQuery url.Values

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`))
			return
		}
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(jobListResponseExample))
	}))
	defer server.Close()

	d := ds.NewListDataSource()
	c := newGetClient(t, server.URL)
	if err := c.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}
	d.(*ds.JobsDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	config := jobsConfig()
	config.JobTemplate = types.StringValue("test_run_get_spark")

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	// job_template is not a 2.0.0-only argument: on an older server it must stay
	// a pure client-side filter, with no query parameter the server would reject.
	if len(gotQuery) != 0 {
		t.Errorf("expected no query parameters on 1.3.1, got %v", gotQuery)
	}
	items := jobItemsFromState(t, ctx, resp)
	if len(items) != 1 || items[0].JobID.ValueString() != "job-67890" {
		t.Fatalf("expected the client-side filter to leave job-67890, got %+v", items)
	}
}

func TestJobsDataSource_Read_RequiresGravitino200(t *testing.T) {
	jobsCalls := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`))
			return
		}
		jobsCalls++
		_, _ = w.Write([]byte(jobListResponseExample))
	}))
	defer server.Close()

	d := ds.NewListDataSource()
	c := newGetClient(t, server.URL)
	if err := c.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}
	d.(*ds.JobsDataSource).SetClient(c)

	ctx := context.Background()
	s := jobSchema(t, d)

	config := jobsConfig()
	config.SortBy = types.StringValue("startedAt")

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: jobRaw(t, s, config)}}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic for sort_by on Gravitino 1.3.1")
	}
	if jobsCalls != 0 {
		t.Fatal("the provider must not send the filter to an older server")
	}
	errDiag := resp.Diagnostics.Errors()[0]
	if got := errDiag.Detail(); !strings.Contains(got, "requires Gravitino >= 2.0.0") {
		t.Errorf("detail = %q", got)
	}
}

// assertOnlyQueryKeys fails when the query carries anything besides want, so no
// unexpected parameter can sneak into a request.
func assertOnlyQueryKeys(t *testing.T, query url.Values, want ...string) {
	t.Helper()

	got := make([]string, 0, len(query))
	for name := range query {
		got = append(got, name)
	}
	sort.Strings(got)
	sorted := append([]string(nil), want...)
	sort.Strings(sorted)
	if !reflect.DeepEqual(got, sorted) {
		t.Errorf("query parameters = %v, want exactly %v", got, sorted)
	}
}
