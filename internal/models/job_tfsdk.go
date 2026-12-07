package models

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// JobTemplateAttrTypes defines the framework attribute types of the
// runtime_job_template object that gravitino_job and the job data sources
// expose. It mirrors the JobTemplate schema of jobs.yaml (both the shell and the
// spark variant), so a resolved spark template keeps its class/jars/configs.
//
// jobs.yaml at v2.0.0 reports runtimeJobTemplate with every job; servers before
// 2.0.0 omit the field, which renders as a null object.
var JobTemplateAttrTypes = map[string]attr.Type{
	"name":          types.StringType,
	"job_type":      types.StringType,
	"comment":       types.StringType,
	"executable":    types.StringType,
	"arguments":     types.ListType{ElemType: types.StringType},
	"environments":  types.MapType{ElemType: types.StringType},
	"custom_fields": types.MapType{ElemType: types.StringType},
	"scripts":       types.ListType{ElemType: types.StringType},
	"class_name":    types.StringType,
	"jars":          types.ListType{ElemType: types.StringType},
	"files":         types.ListType{ElemType: types.StringType},
	"archives":      types.ListType{ElemType: types.StringType},
	"configs":       types.MapType{ElemType: types.StringType},
	"audit":         types.ObjectType{AttrTypes: AuditAttrTypes},
}

// JobTemplateTFSDK is the Terraform shape of JobTemplateAttrTypes. It exists so
// tests (and future callers) can decode the runtime template object back into a
// struct instead of inspecting an untyped map.
type JobTemplateTFSDK struct {
	Name         types.String `tfsdk:"name"`
	JobType      types.String `tfsdk:"job_type"`
	Comment      types.String `tfsdk:"comment"`
	Executable   types.String `tfsdk:"executable"`
	Arguments    types.List   `tfsdk:"arguments"`
	Environments types.Map    `tfsdk:"environments"`
	CustomFields types.Map    `tfsdk:"custom_fields"`
	Scripts      types.List   `tfsdk:"scripts"`
	ClassName    types.String `tfsdk:"class_name"`
	Jars         types.List   `tfsdk:"jars"`
	Files        types.List   `tfsdk:"files"`
	Archives     types.List   `tfsdk:"archives"`
	Configs      types.Map    `tfsdk:"configs"`
	Audit        types.Object `tfsdk:"audit"`
}

// JobTemplateToObjectValue converts a Job into the runtime_job_template object
// using JobTemplateAttrTypes. A nil template (a job run before Gravitino 2.0.0,
// or a server that could not read the stored template back) yields a null
// object, so the attribute is never left unknown.
func JobTemplateToObjectValue(ctx context.Context, template *JobTemplate) (types.Object, diag.Diagnostics) {
	var diags diag.Diagnostics
	if template == nil {
		return types.ObjectNull(JobTemplateAttrTypes), diags
	}

	audit, d := AuditToObjectValue(ctx, template.Audit)
	diags.Append(d...)
	if diags.HasError() {
		return types.ObjectNull(JobTemplateAttrTypes), diags
	}

	attrs := map[string]attr.Value{
		"name":          stringValueOrNull(template.Name),
		"job_type":      stringValueOrNull(template.JobType),
		"comment":       stringValueOrNull(template.Comment),
		"executable":    stringValueOrNull(template.Executable),
		"arguments":     stringListToTF(ctx, template.Arguments, &diags),
		"environments":  stringMapToTF(ctx, template.Environments, &diags),
		"custom_fields": stringMapToTF(ctx, template.CustomFields, &diags),
		"scripts":       stringListToTF(ctx, template.Scripts, &diags),
		"class_name":    stringValueOrNull(template.ClassName),
		"jars":          stringListToTF(ctx, template.Jars, &diags),
		"files":         stringListToTF(ctx, template.Files, &diags),
		"archives":      stringListToTF(ctx, template.Archives, &diags),
		"configs":       stringMapToTF(ctx, template.Configs, &diags),
		"audit":         audit,
	}
	if diags.HasError() {
		return types.ObjectNull(JobTemplateAttrTypes), diags
	}

	obj, d := types.ObjectValue(JobTemplateAttrTypes, attrs)
	diags.Append(d...)
	return obj, diags
}

// JobOutputLinesToTF converts the captured stdout/stderr lines of a job into a
// Terraform list. A nil or empty slice becomes a null list: the API only returns
// output when the request asked for it (includeOutput=true), and omitting the
// attribute keeps a plan without output from showing an empty list.
func JobOutputLinesToTF(ctx context.Context, lines []string, diags *diag.Diagnostics) types.List {
	if len(lines) == 0 {
		return types.ListNull(types.StringType)
	}
	return stringListToTF(ctx, lines, diags)
}

// stringMapToTF renders nil and empty maps as null, mirroring stringListToTF.
func stringMapToTF(ctx context.Context, values map[string]string, diags *diag.Diagnostics) types.Map {
	if len(values) == 0 {
		return types.MapNull(types.StringType)
	}
	m, d := types.MapValueFrom(ctx, types.StringType, values)
	diags.Append(d...)
	return m
}
