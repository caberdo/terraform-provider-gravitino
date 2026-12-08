package models

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// The TFSDK models below mirror the content structures of policies.yaml. They
// are the plan/state representation of the optional single nested blocks the
// policy resource exposes, one block per built-in policy type.

// PolicyIcebergCompactionTFSDK is the Terraform model of the
// `iceberg_compaction` block (policies.yaml IcebergCompactionContent).
type PolicyIcebergCompactionTFSDK struct {
	TimeTrigger            types.String `tfsdk:"time_trigger"`
	CommitTrigger          types.Bool   `tfsdk:"commit_trigger"`
	MinIntervalMs          types.Int64  `tfsdk:"min_interval_ms"`
	JobOptions             types.Map    `tfsdk:"job_options"`
	UpdaterOptions         types.Map    `tfsdk:"updater_options"`
	MinDataFileMse         types.Int64  `tfsdk:"min_data_file_mse"`
	MinDeleteFileNumber    types.Int64  `tfsdk:"min_delete_file_number"`
	DataFileMseWeight      types.Int64  `tfsdk:"data_file_mse_weight"`
	DeleteFileNumberWeight types.Int64  `tfsdk:"delete_file_number_weight"`
	MaxPartitionNum        types.Int64  `tfsdk:"max_partition_num"`
	RewriteStrategy        types.String `tfsdk:"rewrite_strategy"`
	SortOrder              types.String `tfsdk:"sort_order"`
	RewriteOptions         types.Map    `tfsdk:"rewrite_options"`
}

// PolicyIcebergOrphanFileRemovalTFSDK is the Terraform model of the
// `iceberg_orphan_file_removal` block (policies.yaml
// IcebergOrphanFileRemovalContent). The type has no minIntervalMs.
type PolicyIcebergOrphanFileRemovalTFSDK struct {
	TimeTrigger    types.String `tfsdk:"time_trigger"`
	CommitTrigger  types.Bool   `tfsdk:"commit_trigger"`
	JobOptions     types.Map    `tfsdk:"job_options"`
	UpdaterOptions types.Map    `tfsdk:"updater_options"`
	OlderThanDays  types.Int64  `tfsdk:"older_than_days"`
	Location       types.String `tfsdk:"location"`
	DryRun         types.Bool   `tfsdk:"dry_run"`
}

// PolicyIcebergRewriteManifestsTFSDK is the Terraform model of the
// `iceberg_rewrite_manifests` block (policies.yaml
// IcebergRewriteManifestsContent). The threshold attributes keep the spec's
// snake_case spelling in JSON.
type PolicyIcebergRewriteManifestsTFSDK struct {
	TimeTrigger            types.String `tfsdk:"time_trigger"`
	CommitTrigger          types.Bool   `tfsdk:"commit_trigger"`
	MinIntervalMs          types.Int64  `tfsdk:"min_interval_ms"`
	JobOptions             types.Map    `tfsdk:"job_options"`
	UpdaterOptions         types.Map    `tfsdk:"updater_options"`
	ManifestCountThreshold types.Int64  `tfsdk:"manifest_count_threshold"`
	SpecID                 types.Int64  `tfsdk:"spec_id"`
	UseCaching             types.Bool   `tfsdk:"use_caching"`
}

// PolicyIcebergSnapshotExpirationTFSDK is the Terraform model of the
// `iceberg_snapshot_expiration` block (policies.yaml
// IcebergSnapshotExpirationContent).
type PolicyIcebergSnapshotExpirationTFSDK struct {
	TimeTrigger    types.String `tfsdk:"time_trigger"`
	CommitTrigger  types.Bool   `tfsdk:"commit_trigger"`
	MinIntervalMs  types.Int64  `tfsdk:"min_interval_ms"`
	JobOptions     types.Map    `tfsdk:"job_options"`
	UpdaterOptions types.Map    `tfsdk:"updater_options"`
	OlderThanDays  types.Int64  `tfsdk:"older_than_days"`
	RetainLast     types.Int64  `tfsdk:"retain_last"`
	StreamResults  types.Bool   `tfsdk:"stream_results"`
}

// PolicyRowFilterTFSDK is the Terraform model of the `row_filter` block
// (policies.yaml RowFilterContent). The policy type is experimental in 2.0.0.
type PolicyRowFilterTFSDK struct {
	Expression types.String `tfsdk:"expression"`
}

// PolicyColumnMaskTFSDK is the Terraform model of the `column_mask` block
// (policies.yaml ColumnMaskContent). The policy type is experimental in 2.0.0.
type PolicyColumnMaskTFSDK struct {
	Expression types.String `tfsdk:"expression"`
}

// PolicyAccessControlTFSDK is the Terraform model of the `access_control`
// block (policies.yaml AccessControlContent). The policy type is experimental
// in 2.0.0.
type PolicyAccessControlTFSDK struct {
	Privileges      types.Set `tfsdk:"privileges"`
	ApplicableRoles types.Set `tfsdk:"applicable_roles"`
}

// PolicyExecutionPeerAttrTypes returns the attribute types of the TMS
// execution peers shared by the maintenance content types of policies.yaml.
func PolicyExecutionPeerAttrTypes(includeMinInterval bool) map[string]attr.Type {
	typesMap := map[string]attr.Type{
		"time_trigger":    types.StringType,
		"commit_trigger":  types.BoolType,
		"job_options":     types.MapType{ElemType: types.StringType},
		"updater_options": types.MapType{ElemType: types.StringType},
	}
	if includeMinInterval {
		typesMap["min_interval_ms"] = types.Int64Type
	}
	return typesMap
}

// PolicyIcebergCompactionAttrTypes returns the attribute types of the
// `iceberg_compaction` block.
func PolicyIcebergCompactionAttrTypes() map[string]attr.Type {
	return mergeAttrTypes(PolicyExecutionPeerAttrTypes(true), map[string]attr.Type{
		"min_data_file_mse":         types.Int64Type,
		"min_delete_file_number":    types.Int64Type,
		"data_file_mse_weight":      types.Int64Type,
		"delete_file_number_weight": types.Int64Type,
		"max_partition_num":         types.Int64Type,
		"rewrite_strategy":          types.StringType,
		"sort_order":                types.StringType,
		"rewrite_options":           types.MapType{ElemType: types.StringType},
	})
}

// PolicyIcebergOrphanFileRemovalAttrTypes returns the attribute types of the
// `iceberg_orphan_file_removal` block.
func PolicyIcebergOrphanFileRemovalAttrTypes() map[string]attr.Type {
	return mergeAttrTypes(PolicyExecutionPeerAttrTypes(false), map[string]attr.Type{
		"older_than_days": types.Int64Type,
		"location":        types.StringType,
		"dry_run":         types.BoolType,
	})
}

// PolicyIcebergRewriteManifestsAttrTypes returns the attribute types of the
// `iceberg_rewrite_manifests` block.
func PolicyIcebergRewriteManifestsAttrTypes() map[string]attr.Type {
	return mergeAttrTypes(PolicyExecutionPeerAttrTypes(true), map[string]attr.Type{
		"manifest_count_threshold": types.Int64Type,
		"spec_id":                  types.Int64Type,
		"use_caching":              types.BoolType,
	})
}

// PolicyIcebergSnapshotExpirationAttrTypes returns the attribute types of the
// `iceberg_snapshot_expiration` block.
func PolicyIcebergSnapshotExpirationAttrTypes() map[string]attr.Type {
	return mergeAttrTypes(PolicyExecutionPeerAttrTypes(true), map[string]attr.Type{
		"older_than_days": types.Int64Type,
		"retain_last":     types.Int64Type,
		"stream_results":  types.BoolType,
	})
}

// PolicyRowFilterAttrTypes returns the attribute types of the `row_filter`
// block.
func PolicyRowFilterAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{"expression": types.StringType}
}

// PolicyColumnMaskAttrTypes returns the attribute types of the `column_mask`
// block.
func PolicyColumnMaskAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{"expression": types.StringType}
}

// PolicyAccessControlAttrTypes returns the attribute types of the
// `access_control` block.
func PolicyAccessControlAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"privileges":       types.SetType{ElemType: types.StringType},
		"applicable_roles": types.SetType{ElemType: types.StringType},
	}
}

func mergeAttrTypes(base, extra map[string]attr.Type) map[string]attr.Type {
	merged := make(map[string]attr.Type, len(base)+len(extra))
	for name, attrType := range base {
		merged[name] = attrType
	}
	for name, attrType := range extra {
		merged[name] = attrType
	}
	return merged
}

// PolicyIcebergCompactionFromTFSDK converts the `iceberg_compaction` block into
// the API model. A null or unknown block yields nil content.
func PolicyIcebergCompactionFromTFSDK(ctx context.Context, value types.Object) (*IcebergCompactionContent, diag.Diagnostics) {
	var block PolicyIcebergCompactionTFSDK
	if ok, diags := policyBlockAs(ctx, value, &block); !ok {
		return nil, diags
	}

	return &IcebergCompactionContent{
		TimeTrigger:            policyStringPtr(block.TimeTrigger),
		CommitTrigger:          policyBoolPtr(block.CommitTrigger),
		MinIntervalMs:          policyInt64Ptr(block.MinIntervalMs),
		JobOptions:             policyMapToStrings(block.JobOptions),
		UpdaterOptions:         policyMapToStrings(block.UpdaterOptions),
		MinDataFileMse:         policyInt64Ptr(block.MinDataFileMse),
		MinDeleteFileNumber:    policyInt64Ptr(block.MinDeleteFileNumber),
		DataFileMseWeight:      policyInt64Ptr(block.DataFileMseWeight),
		DeleteFileNumberWeight: policyInt64Ptr(block.DeleteFileNumberWeight),
		MaxPartitionNum:        policyInt64Ptr(block.MaxPartitionNum),
		RewriteStrategy:        policyStringPtr(block.RewriteStrategy),
		SortOrder:              policyStringPtr(block.SortOrder),
		RewriteOptions:         policyMapToStrings(block.RewriteOptions),
	}, nil
}

// PolicyIcebergCompactionToTFSDK converts the API content into the
// `iceberg_compaction` block. A field the server omitted keeps the planned
// value, or the API default when there is no previous value.
func PolicyIcebergCompactionToTFSDK(ctx context.Context, content *IcebergCompactionContent, previous types.Object) (types.Object, diag.Diagnostics) {
	if content == nil {
		return types.ObjectNull(PolicyIcebergCompactionAttrTypes()), nil
	}

	var prev PolicyIcebergCompactionTFSDK
	if diags := policyPreviousAs(ctx, previous, &prev); diags.HasError() {
		return types.ObjectNull(PolicyIcebergCompactionAttrTypes()), diags
	}

	block := PolicyIcebergCompactionTFSDK{
		TimeTrigger:            policyStringOrPrevious(content.TimeTrigger, prev.TimeTrigger),
		CommitTrigger:          policyBoolOrPrevious(content.CommitTrigger, prev.CommitTrigger),
		MinIntervalMs:          policyInt64OrPrevious(content.MinIntervalMs, prev.MinIntervalMs),
		JobOptions:             policyMapOrPrevious(content.JobOptions, prev.JobOptions, nil),
		UpdaterOptions:         policyMapOrPrevious(content.UpdaterOptions, prev.UpdaterOptions, nil),
		MinDataFileMse:         policyInt64Default(content.MinDataFileMse, prev.MinDataFileMse, 405323966463344),
		MinDeleteFileNumber:    policyInt64Default(content.MinDeleteFileNumber, prev.MinDeleteFileNumber, 1),
		DataFileMseWeight:      policyInt64Default(content.DataFileMseWeight, prev.DataFileMseWeight, 1),
		DeleteFileNumberWeight: policyInt64Default(content.DeleteFileNumberWeight, prev.DeleteFileNumberWeight, 100),
		MaxPartitionNum:        policyInt64Default(content.MaxPartitionNum, prev.MaxPartitionNum, 50),
		RewriteStrategy:        policyStringDefault(content.RewriteStrategy, prev.RewriteStrategy, "binpack"),
		SortOrder:              policyStringDefault(content.SortOrder, prev.SortOrder, ""),
		RewriteOptions:         policyMapOrPrevious(content.RewriteOptions, prev.RewriteOptions, map[string]string{}),
	}
	return types.ObjectValueFrom(ctx, PolicyIcebergCompactionAttrTypes(), block)
}

// PolicyIcebergOrphanFileRemovalFromTFSDK converts the
// `iceberg_orphan_file_removal` block into the API model.
func PolicyIcebergOrphanFileRemovalFromTFSDK(ctx context.Context, value types.Object) (*IcebergOrphanFileRemovalContent, diag.Diagnostics) {
	var block PolicyIcebergOrphanFileRemovalTFSDK
	if ok, diags := policyBlockAs(ctx, value, &block); !ok {
		return nil, diags
	}

	return &IcebergOrphanFileRemovalContent{
		TimeTrigger:    policyStringPtr(block.TimeTrigger),
		CommitTrigger:  policyBoolPtr(block.CommitTrigger),
		JobOptions:     policyMapToStrings(block.JobOptions),
		UpdaterOptions: policyMapToStrings(block.UpdaterOptions),
		OlderThanDays:  policyInt64Ptr(block.OlderThanDays),
		Location:       policyStringPtr(block.Location),
		DryRun:         policyBoolPtr(block.DryRun),
	}, nil
}

// PolicyIcebergOrphanFileRemovalToTFSDK converts the API content into the
// `iceberg_orphan_file_removal` block.
func PolicyIcebergOrphanFileRemovalToTFSDK(ctx context.Context, content *IcebergOrphanFileRemovalContent, previous types.Object) (types.Object, diag.Diagnostics) {
	if content == nil {
		return types.ObjectNull(PolicyIcebergOrphanFileRemovalAttrTypes()), nil
	}

	var prev PolicyIcebergOrphanFileRemovalTFSDK
	if diags := policyPreviousAs(ctx, previous, &prev); diags.HasError() {
		return types.ObjectNull(PolicyIcebergOrphanFileRemovalAttrTypes()), diags
	}

	block := PolicyIcebergOrphanFileRemovalTFSDK{
		TimeTrigger:    policyStringOrPrevious(content.TimeTrigger, prev.TimeTrigger),
		CommitTrigger:  policyBoolOrPrevious(content.CommitTrigger, prev.CommitTrigger),
		JobOptions:     policyMapOrPrevious(content.JobOptions, prev.JobOptions, nil),
		UpdaterOptions: policyMapOrPrevious(content.UpdaterOptions, prev.UpdaterOptions, nil),
		OlderThanDays:  policyInt64Default(content.OlderThanDays, prev.OlderThanDays, 3),
		Location:       policyStringOrPrevious(content.Location, prev.Location),
		DryRun:         policyBoolDefault(content.DryRun, prev.DryRun, false),
	}
	return types.ObjectValueFrom(ctx, PolicyIcebergOrphanFileRemovalAttrTypes(), block)
}

// PolicyIcebergRewriteManifestsFromTFSDK converts the
// `iceberg_rewrite_manifests` block into the API model.
func PolicyIcebergRewriteManifestsFromTFSDK(ctx context.Context, value types.Object) (*IcebergRewriteManifestsContent, diag.Diagnostics) {
	var block PolicyIcebergRewriteManifestsTFSDK
	if ok, diags := policyBlockAs(ctx, value, &block); !ok {
		return nil, diags
	}

	return &IcebergRewriteManifestsContent{
		TimeTrigger:            policyStringPtr(block.TimeTrigger),
		CommitTrigger:          policyBoolPtr(block.CommitTrigger),
		MinIntervalMs:          policyInt64Ptr(block.MinIntervalMs),
		JobOptions:             policyMapToStrings(block.JobOptions),
		UpdaterOptions:         policyMapToStrings(block.UpdaterOptions),
		ManifestCountThreshold: policyInt64Ptr(block.ManifestCountThreshold),
		SpecID:                 policyInt64Ptr(block.SpecID),
		UseCaching:             policyBoolPtr(block.UseCaching),
	}, nil
}

// PolicyIcebergRewriteManifestsToTFSDK converts the API content into the
// `iceberg_rewrite_manifests` block.
func PolicyIcebergRewriteManifestsToTFSDK(ctx context.Context, content *IcebergRewriteManifestsContent, previous types.Object) (types.Object, diag.Diagnostics) {
	if content == nil {
		return types.ObjectNull(PolicyIcebergRewriteManifestsAttrTypes()), nil
	}

	var prev PolicyIcebergRewriteManifestsTFSDK
	if diags := policyPreviousAs(ctx, previous, &prev); diags.HasError() {
		return types.ObjectNull(PolicyIcebergRewriteManifestsAttrTypes()), diags
	}

	block := PolicyIcebergRewriteManifestsTFSDK{
		TimeTrigger:            policyStringOrPrevious(content.TimeTrigger, prev.TimeTrigger),
		CommitTrigger:          policyBoolOrPrevious(content.CommitTrigger, prev.CommitTrigger),
		MinIntervalMs:          policyInt64OrPrevious(content.MinIntervalMs, prev.MinIntervalMs),
		JobOptions:             policyMapOrPrevious(content.JobOptions, prev.JobOptions, nil),
		UpdaterOptions:         policyMapOrPrevious(content.UpdaterOptions, prev.UpdaterOptions, nil),
		ManifestCountThreshold: policyInt64Default(content.ManifestCountThreshold, prev.ManifestCountThreshold, 100),
		SpecID:                 policyInt64OrPrevious(content.SpecID, prev.SpecID),
		UseCaching:             policyBoolOrPrevious(content.UseCaching, prev.UseCaching),
	}
	return types.ObjectValueFrom(ctx, PolicyIcebergRewriteManifestsAttrTypes(), block)
}

// PolicyIcebergSnapshotExpirationFromTFSDK converts the
// `iceberg_snapshot_expiration` block into the API model.
func PolicyIcebergSnapshotExpirationFromTFSDK(ctx context.Context, value types.Object) (*IcebergSnapshotExpirationContent, diag.Diagnostics) {
	var block PolicyIcebergSnapshotExpirationTFSDK
	if ok, diags := policyBlockAs(ctx, value, &block); !ok {
		return nil, diags
	}

	return &IcebergSnapshotExpirationContent{
		TimeTrigger:    policyStringPtr(block.TimeTrigger),
		CommitTrigger:  policyBoolPtr(block.CommitTrigger),
		MinIntervalMs:  policyInt64Ptr(block.MinIntervalMs),
		JobOptions:     policyMapToStrings(block.JobOptions),
		UpdaterOptions: policyMapToStrings(block.UpdaterOptions),
		OlderThanDays:  policyInt64Ptr(block.OlderThanDays),
		RetainLast:     policyInt64Ptr(block.RetainLast),
		StreamResults:  policyBoolPtr(block.StreamResults),
	}, nil
}

// PolicyIcebergSnapshotExpirationToTFSDK converts the API content into the
// `iceberg_snapshot_expiration` block.
func PolicyIcebergSnapshotExpirationToTFSDK(ctx context.Context, content *IcebergSnapshotExpirationContent, previous types.Object) (types.Object, diag.Diagnostics) {
	if content == nil {
		return types.ObjectNull(PolicyIcebergSnapshotExpirationAttrTypes()), nil
	}

	var prev PolicyIcebergSnapshotExpirationTFSDK
	if diags := policyPreviousAs(ctx, previous, &prev); diags.HasError() {
		return types.ObjectNull(PolicyIcebergSnapshotExpirationAttrTypes()), diags
	}

	block := PolicyIcebergSnapshotExpirationTFSDK{
		TimeTrigger:    policyStringOrPrevious(content.TimeTrigger, prev.TimeTrigger),
		CommitTrigger:  policyBoolOrPrevious(content.CommitTrigger, prev.CommitTrigger),
		MinIntervalMs:  policyInt64OrPrevious(content.MinIntervalMs, prev.MinIntervalMs),
		JobOptions:     policyMapOrPrevious(content.JobOptions, prev.JobOptions, nil),
		UpdaterOptions: policyMapOrPrevious(content.UpdaterOptions, prev.UpdaterOptions, nil),
		OlderThanDays:  policyInt64Default(content.OlderThanDays, prev.OlderThanDays, 5),
		RetainLast:     policyInt64Default(content.RetainLast, prev.RetainLast, 1),
		StreamResults:  policyBoolDefault(content.StreamResults, prev.StreamResults, false),
	}
	return types.ObjectValueFrom(ctx, PolicyIcebergSnapshotExpirationAttrTypes(), block)
}

// PolicyRowFilterFromTFSDK converts the `row_filter` block into the API model.
func PolicyRowFilterFromTFSDK(ctx context.Context, value types.Object) (*RowFilterContent, diag.Diagnostics) {
	var block PolicyRowFilterTFSDK
	if ok, diags := policyBlockAs(ctx, value, &block); !ok {
		return nil, diags
	}
	return &RowFilterContent{Expression: block.Expression.ValueString()}, nil
}

// PolicyRowFilterToTFSDK converts the API content into the `row_filter` block.
func PolicyRowFilterToTFSDK(ctx context.Context, content *RowFilterContent, previous types.Object) (types.Object, diag.Diagnostics) {
	if content == nil {
		return types.ObjectNull(PolicyRowFilterAttrTypes()), nil
	}
	block := PolicyRowFilterTFSDK{Expression: policyStringDefault(&content.Expression, previousExpression(ctx, previous), "")}
	return types.ObjectValueFrom(ctx, PolicyRowFilterAttrTypes(), block)
}

// PolicyColumnMaskFromTFSDK converts the `column_mask` block into the API
// model.
func PolicyColumnMaskFromTFSDK(ctx context.Context, value types.Object) (*ColumnMaskContent, diag.Diagnostics) {
	var block PolicyColumnMaskTFSDK
	if ok, diags := policyBlockAs(ctx, value, &block); !ok {
		return nil, diags
	}
	return &ColumnMaskContent{Expression: block.Expression.ValueString()}, nil
}

// PolicyColumnMaskToTFSDK converts the API content into the `column_mask`
// block.
func PolicyColumnMaskToTFSDK(ctx context.Context, content *ColumnMaskContent, previous types.Object) (types.Object, diag.Diagnostics) {
	if content == nil {
		return types.ObjectNull(PolicyColumnMaskAttrTypes()), nil
	}
	block := PolicyColumnMaskTFSDK{Expression: policyStringDefault(&content.Expression, previousExpression(ctx, previous), "")}
	return types.ObjectValueFrom(ctx, PolicyColumnMaskAttrTypes(), block)
}

// PolicyAccessControlFromTFSDK converts the `access_control` block into the API
// model.
func PolicyAccessControlFromTFSDK(ctx context.Context, value types.Object) (*AccessControlContent, diag.Diagnostics) {
	var block PolicyAccessControlTFSDK
	if ok, diags := policyBlockAs(ctx, value, &block); !ok {
		return nil, diags
	}
	return &AccessControlContent{
		Privileges:      policySetToStrings(block.Privileges),
		ApplicableRoles: policySetToStrings(block.ApplicableRoles),
	}, nil
}

// PolicyAccessControlToTFSDK converts the API content into the
// `access_control` block.
func PolicyAccessControlToTFSDK(ctx context.Context, content *AccessControlContent, previous types.Object) (types.Object, diag.Diagnostics) {
	if content == nil {
		return types.ObjectNull(PolicyAccessControlAttrTypes()), nil
	}

	var prev PolicyAccessControlTFSDK
	if diags := policyPreviousAs(ctx, previous, &prev); diags.HasError() {
		return types.ObjectNull(PolicyAccessControlAttrTypes()), diags
	}

	block := PolicyAccessControlTFSDK{
		// Gravitino serialises the privilege enum in lowercase ("select_table"),
		// while the schema validates and plans the canonical uppercase form. Map
		// the server value back so a refresh does not produce a value the plan
		// never contained ("Provider produced inconsistent result after apply").
		Privileges:      policySetOrPrevious(upperStrings(content.Privileges), prev.Privileges),
		ApplicableRoles: policySetOrPrevious(content.ApplicableRoles, prev.ApplicableRoles),
	}
	return types.ObjectValueFrom(ctx, PolicyAccessControlAttrTypes(), block)
}

// upperStrings returns values in the canonical uppercase form the policy schema
// exposes, preserving order and skipping blanks.
func upperStrings(values []string) []string {
	if len(values) == 0 {
		return values
	}
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		normalized = append(normalized, strings.ToUpper(value))
	}
	return normalized
}

// policyBlockAs decodes a known, non-null nested block into model. A null or
// unknown block reports ok=false with no diagnostics.
func policyBlockAs(ctx context.Context, value types.Object, model interface{}) (bool, diag.Diagnostics) {
	if value.IsNull() || value.IsUnknown() {
		return false, nil
	}
	return true, value.As(ctx, model, basetypes.ObjectAsOptions{})
}

// policyPreviousAs decodes the previous block into model when it is usable. A
// null or unknown previous block leaves the zero model in place.
func policyPreviousAs(ctx context.Context, previous types.Object, model interface{}) diag.Diagnostics {
	if previous.IsNull() || previous.IsUnknown() {
		return nil
	}
	return previous.As(ctx, model, basetypes.ObjectAsOptions{})
}

func previousExpression(ctx context.Context, previous types.Object) types.String {
	var block struct {
		Expression types.String `tfsdk:"expression"`
	}
	if diags := policyPreviousAs(ctx, previous, &block); diags.HasError() {
		return types.StringNull()
	}
	return block.Expression
}

func policyStringPtr(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	v := value.ValueString()
	return &v
}

func policyInt64Ptr(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	v := value.ValueInt64()
	return &v
}

func policyBoolPtr(value types.Bool) *bool {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	v := value.ValueBool()
	return &v
}

func policyMapToStrings(value types.Map) map[string]string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make(map[string]string, len(value.Elements()))
	for key, element := range value.Elements() {
		if str, ok := element.(types.String); ok {
			result[key] = str.ValueString()
		}
	}
	return result
}

func policySetToStrings(value types.Set) []string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([]string, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		if str, ok := element.(types.String); ok {
			result = append(result, str.ValueString())
		}
	}
	return result
}

func policyStringOrPrevious(server *string, previous types.String) types.String {
	if server != nil {
		return types.StringValue(*server)
	}
	if !previous.IsNull() && !previous.IsUnknown() {
		return previous
	}
	return types.StringNull()
}

func policyStringDefault(server *string, previous types.String, defaultValue string) types.String {
	if server != nil {
		return types.StringValue(*server)
	}
	if !previous.IsNull() && !previous.IsUnknown() {
		return previous
	}
	return types.StringValue(defaultValue)
}

func policyInt64OrPrevious(server *int64, previous types.Int64) types.Int64 {
	if server != nil {
		return types.Int64Value(*server)
	}
	if !previous.IsNull() && !previous.IsUnknown() {
		return previous
	}
	return types.Int64Null()
}

func policyInt64Default(server *int64, previous types.Int64, defaultValue int64) types.Int64 {
	if server != nil {
		return types.Int64Value(*server)
	}
	if !previous.IsNull() && !previous.IsUnknown() {
		return previous
	}
	return types.Int64Value(defaultValue)
}

func policyBoolOrPrevious(server *bool, previous types.Bool) types.Bool {
	if server != nil {
		return types.BoolValue(*server)
	}
	if !previous.IsNull() && !previous.IsUnknown() {
		return previous
	}
	return types.BoolNull()
}

func policyBoolDefault(server *bool, previous types.Bool, defaultValue bool) types.Bool {
	if server != nil {
		return types.BoolValue(*server)
	}
	if !previous.IsNull() && !previous.IsUnknown() {
		return previous
	}
	return types.BoolValue(defaultValue)
}

func policyMapOrPrevious(server map[string]string, previous types.Map, defaultValue map[string]string) types.Map {
	if server != nil {
		return policyMapValue(server)
	}
	if !previous.IsNull() && !previous.IsUnknown() {
		return previous
	}
	if defaultValue != nil {
		return policyMapValue(defaultValue)
	}
	return types.MapNull(types.StringType)
}

func policyMapValue(values map[string]string) types.Map {
	elements := make(map[string]attr.Value, len(values))
	for key, value := range values {
		elements[key] = types.StringValue(value)
	}
	return types.MapValueMust(types.StringType, elements)
}

func policySetOrPrevious(server []string, previous types.Set) types.Set {
	if server != nil {
		return policySetValue(server)
	}
	if !previous.IsNull() && !previous.IsUnknown() {
		return previous
	}
	return types.SetNull(types.StringType)
}

func policySetValue(values []string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, elements)
}
