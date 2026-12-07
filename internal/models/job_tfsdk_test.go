package models_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func TestJobTemplateToObjectValue_NilIsNull(t *testing.T) {
	obj, diags := models.JobTemplateToObjectValue(context.Background(), nil)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !obj.IsNull() {
		t.Fatalf("expected a null runtime template object, got %v", obj)
	}
}

func TestJobTemplateToObjectValue(t *testing.T) {
	createdAt := time.Date(2025, 8, 12, 2, 0, 0, 0, time.UTC)
	template := &models.JobTemplate{
		Name:         "test_run_get_spark",
		JobType:      "spark",
		ClassName:    "org.apache.spark.examples.SparkPi",
		Executable:   "https://repo.example.com/jobs/spark-demo.jar",
		Arguments:    []string{"--arg1", "value2"},
		Environments: map[string]string{"ENV_VAR": "value"},
		CustomFields: map[string]string{},
		Jars:         []string{"https://repo.example.com/jobs/spark-job.jar"},
		Configs:      map[string]string{"spark.master": "local"},
		Audit:        &models.Audit{Creator: "anonymous", CreateTime: &createdAt},
	}

	obj, diags := models.JobTemplateToObjectValue(context.Background(), template)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	var decoded models.JobTemplateTFSDK
	diags = obj.As(context.Background(), &decoded, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		t.Fatalf("failed to decode the object: %v", diags)
	}

	if got := decoded.Name.ValueString(); got != template.Name {
		t.Errorf("name = %q, want %q", got, template.Name)
	}
	if got := decoded.JobType.ValueString(); got != "spark" {
		t.Errorf("job_type = %q, want spark", got)
	}
	if got := decoded.ClassName.ValueString(); got != template.ClassName {
		t.Errorf("class_name = %q, want %q", got, template.ClassName)
	}
	if got := decoded.Executable.ValueString(); got != template.Executable {
		t.Errorf("executable = %q, want %q", got, template.Executable)
	}

	var arguments, jars []string
	if d := decoded.Arguments.ElementsAs(context.Background(), &arguments, false); d.HasError() {
		t.Fatalf("failed to decode arguments: %v", d)
	}
	if !reflect.DeepEqual(arguments, template.Arguments) {
		t.Errorf("arguments = %v, want %v", arguments, template.Arguments)
	}
	if d := decoded.Jars.ElementsAs(context.Background(), &jars, false); d.HasError() {
		t.Fatalf("failed to decode jars: %v", d)
	}
	if !reflect.DeepEqual(jars, template.Jars) {
		t.Errorf("jars = %v, want %v", jars, template.Jars)
	}

	var environments map[string]string
	if d := decoded.Environments.ElementsAs(context.Background(), &environments, false); d.HasError() {
		t.Fatalf("failed to decode environments: %v", d)
	}
	if !reflect.DeepEqual(environments, template.Environments) {
		t.Errorf("environments = %v, want %v", environments, template.Environments)
	}

	// Absent fields stay null instead of becoming an empty string or map.
	for name, value := range map[string]types.String{
		"comment": decoded.Comment,
	} {
		if !value.IsNull() {
			t.Errorf("%s = %q, want null", name, value.ValueString())
		}
	}
	for name, value := range map[string]types.List{
		"scripts":  decoded.Scripts,
		"files":    decoded.Files,
		"archives": decoded.Archives,
	} {
		if !value.IsNull() {
			t.Errorf("%s = %v, want null", name, value)
		}
	}
	for name, value := range map[string]types.Map{
		"custom_fields": decoded.CustomFields,
	} {
		if !value.IsNull() {
			t.Errorf("%s = %v, want null", name, value)
		}
	}

	var audit models.AuditTFSDK
	if d := decoded.Audit.As(context.Background(), &audit, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("failed to decode audit: %v", d)
	}
	if got := audit.Creator.ValueString(); got != "anonymous" {
		t.Errorf("audit.creator = %q, want anonymous", got)
	}
	if got := audit.CreateTime.ValueString(); got != "2025-08-12T02:00:00Z" {
		t.Errorf("audit.create_time = %q, want 2025-08-12T02:00:00Z", got)
	}
}

func TestJobOutputLinesToTF(t *testing.T) {
	var diags diag.Diagnostics

	if got := models.JobOutputLinesToTF(context.Background(), nil, &diags); !got.IsNull() {
		t.Errorf("nil lines must render as null, got %v", got)
	}
	if got := models.JobOutputLinesToTF(context.Background(), []string{}, &diags); !got.IsNull() {
		t.Errorf("empty lines must render as null, got %v", got)
	}

	list := models.JobOutputLinesToTF(context.Background(), []string{"a", "b"}, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	var lines []string
	if d := list.ElementsAs(context.Background(), &lines, false); d.HasError() {
		t.Fatalf("failed to decode the list: %v", d)
	}
	if !reflect.DeepEqual(lines, []string{"a", "b"}) {
		t.Errorf("lines = %v, want [a b]", lines)
	}
}

// TestJobTemplateAttrTypesMatchTFSDK keeps the shared attribute map and the
// struct tests decode into in lockstep.
func TestJobTemplateAttrTypesMatchTFSDK(t *testing.T) {
	want := modeltest.Keys(models.JobTemplateAttrTypes)
	if got := modeltest.AttributeNames(models.JobTemplateTFSDK{}); !reflect.DeepEqual(got, want) {
		t.Errorf("JobTemplateTFSDK attributes = %v, JobTemplateAttrTypes = %v", got, want)
	}
}
