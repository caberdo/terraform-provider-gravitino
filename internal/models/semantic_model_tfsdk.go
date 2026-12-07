package models

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// The types in this file are the Plugin Framework representation of a Semantic
// Model. Every nested collection is a types.List or types.Object rather than a
// Go slice or struct, because a Go slice cannot hold the unknown values
// Terraform produces during planning.

// SemanticModelCustomExtensionAttrTypes returns the attribute types of a
// custom extension object.
func SemanticModelCustomExtensionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"vendor_name": types.StringType,
		"data":        types.StringType,
	}
}

// SemanticModelDialectExpressionAttrTypes returns the attribute types of a
// dialect expression object.
func SemanticModelDialectExpressionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"dialect":    types.StringType,
		"expression": types.StringType,
	}
}

// SemanticModelExpressionAttrTypes returns the attribute types of an
// expression object.
func SemanticModelExpressionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"dialects": types.ListType{ElemType: types.ObjectType{AttrTypes: SemanticModelDialectExpressionAttrTypes()}},
	}
}

// SemanticModelDimensionAttrTypes returns the attribute types of a dimension
// object.
func SemanticModelDimensionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"is_time": types.BoolType,
	}
}

// SemanticModelSourceAttrTypes returns the attribute types of a source object.
func SemanticModelSourceAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"namespace": types.ListType{ElemType: types.StringType},
		"name":      types.StringType,
	}
}

// SemanticModelAIContextAttrTypes returns the attribute types of an AI context
// object. The API value is exactly one string or object; the object form is
// presented as the documented members plus a JSON-encoded escape hatch.
func SemanticModelAIContextAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"text":         types.StringType,
		"instructions": types.StringType,
		"synonyms":     types.ListType{ElemType: types.StringType},
		"examples":     types.ListType{ElemType: types.StringType},
		"extra":        types.MapType{ElemType: types.StringType},
	}
}

// SemanticModelFieldAttrTypes returns the attribute types of a field object.
func SemanticModelFieldAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":        types.StringType,
		"expression":  types.ObjectType{AttrTypes: SemanticModelExpressionAttrTypes()},
		"dimension":   types.ObjectType{AttrTypes: SemanticModelDimensionAttrTypes()},
		"label":       types.StringType,
		"description": types.StringType,
		"datatype":    types.StringType,
		"ai_context":  types.ObjectType{AttrTypes: SemanticModelAIContextAttrTypes()},
		"custom_extensions": types.ListType{
			ElemType: types.ObjectType{AttrTypes: SemanticModelCustomExtensionAttrTypes()},
		},
	}
}

// SemanticModelDatasetAttrTypes returns the attribute types of a dataset
// object.
func SemanticModelDatasetAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":        types.StringType,
		"source":      types.ObjectType{AttrTypes: SemanticModelSourceAttrTypes()},
		"primary_key": types.ListType{ElemType: types.StringType},
		"unique_keys": types.ListType{ElemType: types.ListType{ElemType: types.StringType}},
		"description": types.StringType,
		"ai_context":  types.ObjectType{AttrTypes: SemanticModelAIContextAttrTypes()},
		"fields": types.ListType{
			ElemType: types.ObjectType{AttrTypes: SemanticModelFieldAttrTypes()},
		},
		"custom_extensions": types.ListType{
			ElemType: types.ObjectType{AttrTypes: SemanticModelCustomExtensionAttrTypes()},
		},
	}
}

// SemanticModelRelationshipAttrTypes returns the attribute types of a
// relationship object.
func SemanticModelRelationshipAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":         types.StringType,
		"from":         types.StringType,
		"to":           types.StringType,
		"from_columns": types.ListType{ElemType: types.StringType},
		"to_columns":   types.ListType{ElemType: types.StringType},
		"ai_context":   types.ObjectType{AttrTypes: SemanticModelAIContextAttrTypes()},
		"custom_extensions": types.ListType{
			ElemType: types.ObjectType{AttrTypes: SemanticModelCustomExtensionAttrTypes()},
		},
	}
}

// SemanticModelMetricAttrTypes returns the attribute types of a metric object.
func SemanticModelMetricAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":        types.StringType,
		"expression":  types.ObjectType{AttrTypes: SemanticModelExpressionAttrTypes()},
		"description": types.StringType,
		"datatype":    types.StringType,
		"ai_context":  types.ObjectType{AttrTypes: SemanticModelAIContextAttrTypes()},
		"custom_extensions": types.ListType{
			ElemType: types.ObjectType{AttrTypes: SemanticModelCustomExtensionAttrTypes()},
		},
	}
}

// SemanticModelDefinitionAttrTypes returns the attribute types of a definition
// object.
func SemanticModelDefinitionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"ai_context": types.ObjectType{AttrTypes: SemanticModelAIContextAttrTypes()},
		"datasets": types.ListType{
			ElemType: types.ObjectType{AttrTypes: SemanticModelDatasetAttrTypes()},
		},
		"relationships": types.ListType{
			ElemType: types.ObjectType{AttrTypes: SemanticModelRelationshipAttrTypes()},
		},
		"metrics": types.ListType{
			ElemType: types.ObjectType{AttrTypes: SemanticModelMetricAttrTypes()},
		},
		"custom_extensions": types.ListType{
			ElemType: types.ObjectType{AttrTypes: SemanticModelCustomExtensionAttrTypes()},
		},
	}
}

// SemanticModelRevisionAttrTypes returns the attribute types of a revision
// object.
func SemanticModelRevisionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"revision":     types.Int64Type,
		"status":       types.StringType,
		"published_by": types.StringType,
		"published_at": types.StringType,
		"audit":        types.ObjectType{AttrTypes: AuditAttrTypes},
	}
}

// SemanticModelIdentifierAttrTypes returns the attribute types of a name
// identifier object, the shape of the dataset and metric identifier lists.
func SemanticModelIdentifierAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"namespace": types.ListType{ElemType: types.StringType},
		"name":      types.StringType,
	}
}

// SemanticModelAIContextTFSDK is the framework representation of an AI context.
type SemanticModelAIContextTFSDK struct {
	Text         types.String `tfsdk:"text"`
	Instructions types.String `tfsdk:"instructions"`
	Synonyms     types.List   `tfsdk:"synonyms"`
	Examples     types.List   `tfsdk:"examples"`
	Extra        types.Map    `tfsdk:"extra"`
}

// SemanticModelCustomExtensionTFSDK is the framework representation of a custom
// extension.
type SemanticModelCustomExtensionTFSDK struct {
	VendorName types.String `tfsdk:"vendor_name"`
	Data       types.String `tfsdk:"data"`
}

// SemanticModelDialectExpressionTFSDK is the framework representation of a
// dialect expression.
type SemanticModelDialectExpressionTFSDK struct {
	Dialect    types.String `tfsdk:"dialect"`
	Expression types.String `tfsdk:"expression"`
}

// SemanticModelExpressionTFSDK is the framework representation of an
// expression.
type SemanticModelExpressionTFSDK struct {
	Dialects types.List `tfsdk:"dialects"`
}

// SemanticModelDimensionTFSDK is the framework representation of a dimension.
type SemanticModelDimensionTFSDK struct {
	IsTime types.Bool `tfsdk:"is_time"`
}

// SemanticModelSourceTFSDK is the framework representation of a source.
type SemanticModelSourceTFSDK struct {
	Namespace types.List   `tfsdk:"namespace"`
	Name      types.String `tfsdk:"name"`
}

// SemanticModelFieldTFSDK is the framework representation of a field.
type SemanticModelFieldTFSDK struct {
	Name             types.String `tfsdk:"name"`
	Expression       types.Object `tfsdk:"expression"`
	Dimension        types.Object `tfsdk:"dimension"`
	Label            types.String `tfsdk:"label"`
	Description      types.String `tfsdk:"description"`
	Datatype         types.String `tfsdk:"datatype"`
	AIContext        types.Object `tfsdk:"ai_context"`
	CustomExtensions types.List   `tfsdk:"custom_extensions"`
}

// SemanticModelDatasetTFSDK is the framework representation of a dataset.
type SemanticModelDatasetTFSDK struct {
	Name             types.String `tfsdk:"name"`
	Source           types.Object `tfsdk:"source"`
	PrimaryKey       types.List   `tfsdk:"primary_key"`
	UniqueKeys       types.List   `tfsdk:"unique_keys"`
	Description      types.String `tfsdk:"description"`
	AIContext        types.Object `tfsdk:"ai_context"`
	Fields           types.List   `tfsdk:"fields"`
	CustomExtensions types.List   `tfsdk:"custom_extensions"`
}

// SemanticModelRelationshipTFSDK is the framework representation of a
// relationship.
type SemanticModelRelationshipTFSDK struct {
	Name             types.String `tfsdk:"name"`
	From             types.String `tfsdk:"from"`
	To               types.String `tfsdk:"to"`
	FromColumns      types.List   `tfsdk:"from_columns"`
	ToColumns        types.List   `tfsdk:"to_columns"`
	AIContext        types.Object `tfsdk:"ai_context"`
	CustomExtensions types.List   `tfsdk:"custom_extensions"`
}

// SemanticModelMetricTFSDK is the framework representation of a metric.
type SemanticModelMetricTFSDK struct {
	Name             types.String `tfsdk:"name"`
	Expression       types.Object `tfsdk:"expression"`
	Description      types.String `tfsdk:"description"`
	Datatype         types.String `tfsdk:"datatype"`
	AIContext        types.Object `tfsdk:"ai_context"`
	CustomExtensions types.List   `tfsdk:"custom_extensions"`
}

// SemanticModelDefinitionTFSDK is the framework representation of a definition.
type SemanticModelDefinitionTFSDK struct {
	AIContext        types.Object `tfsdk:"ai_context"`
	Datasets         types.List   `tfsdk:"datasets"`
	Relationships    types.List   `tfsdk:"relationships"`
	Metrics          types.List   `tfsdk:"metrics"`
	CustomExtensions types.List   `tfsdk:"custom_extensions"`
}

// SemanticModelRevisionTFSDK is the framework representation of a revision
// summary.
type SemanticModelRevisionTFSDK struct {
	Revision    types.Int64  `tfsdk:"revision"`
	Status      types.String `tfsdk:"status"`
	PublishedBy types.String `tfsdk:"published_by"`
	PublishedAt types.String `tfsdk:"published_at"`
	Audit       types.Object `tfsdk:"audit"`
}

// SemanticModelIdentifierTFSDK is the framework representation of a name
// identifier.
type SemanticModelIdentifierTFSDK struct {
	Namespace types.List   `tfsdk:"namespace"`
	Name      types.String `tfsdk:"name"`
}

// SemanticModelResourceTFModel is the framework representation of the
// gravitino_semantic_model resource.
type SemanticModelResourceTFModel struct {
	ID          types.String `tfsdk:"id"`
	Metalake    types.String `tfsdk:"metalake"`
	Catalog     types.String `tfsdk:"catalog"`
	Schema      types.String `tfsdk:"schema"`
	Name        types.String `tfsdk:"name"`
	Comment     types.String `tfsdk:"comment"`
	Definition  types.Object `tfsdk:"definition"`
	Properties  types.Map    `tfsdk:"properties"`
	Revision    types.Int64  `tfsdk:"revision"`
	Status      types.String `tfsdk:"status"`
	PublishedBy types.String `tfsdk:"published_by"`
	PublishedAt types.String `tfsdk:"published_at"`
	Audit       types.Object `tfsdk:"audit"`
}

// SemanticModelOssieResourceTFModel is the framework representation of the
// gravitino_semantic_model_ossie resource, which imports an Apache Ossie
// document and then tracks the model the server created from it.
type SemanticModelOssieResourceTFModel struct {
	ID          types.String `tfsdk:"id"`
	Metalake    types.String `tfsdk:"metalake"`
	Catalog     types.String `tfsdk:"catalog"`
	Schema      types.String `tfsdk:"schema"`
	Document    types.String `tfsdk:"document"`
	Format      types.String `tfsdk:"format"`
	Name        types.String `tfsdk:"name"`
	Comment     types.String `tfsdk:"comment"`
	Definition  types.Object `tfsdk:"definition"`
	Properties  types.Map    `tfsdk:"properties"`
	Revision    types.Int64  `tfsdk:"revision"`
	Status      types.String `tfsdk:"status"`
	PublishedBy types.String `tfsdk:"published_by"`
	PublishedAt types.String `tfsdk:"published_at"`
	Audit       types.Object `tfsdk:"audit"`
}

// SemanticModelDataSourceTFModel is the framework representation of the
// gravitino_semantic_model data source.
type SemanticModelDataSourceTFModel struct {
	Metalake    types.String `tfsdk:"metalake"`
	Catalog     types.String `tfsdk:"catalog"`
	Schema      types.String `tfsdk:"schema"`
	Name        types.String `tfsdk:"name"`
	Comment     types.String `tfsdk:"comment"`
	Definition  types.Object `tfsdk:"definition"`
	Properties  types.Map    `tfsdk:"properties"`
	Revision    types.Int64  `tfsdk:"revision"`
	Status      types.String `tfsdk:"status"`
	PublishedBy types.String `tfsdk:"published_by"`
	PublishedAt types.String `tfsdk:"published_at"`
	Audit       types.Object `tfsdk:"audit"`
}

// SemanticModelListEntryTFModel is the framework representation of one entry of
// the gravitino_semantic_models data source.
type SemanticModelListEntryTFModel struct {
	Name        types.String `tfsdk:"name"`
	Comment     types.String `tfsdk:"comment"`
	Definition  types.Object `tfsdk:"definition"`
	Properties  types.Map    `tfsdk:"properties"`
	Revision    types.Int64  `tfsdk:"revision"`
	Status      types.String `tfsdk:"status"`
	PublishedBy types.String `tfsdk:"published_by"`
	PublishedAt types.String `tfsdk:"published_at"`
	Audit       types.Object `tfsdk:"audit"`
}

// SemanticModelListEntryAttrTypes returns the attribute types of a
// gravitino_semantic_models entry.
func SemanticModelListEntryAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":         types.StringType,
		"comment":      types.StringType,
		"definition":   types.ObjectType{AttrTypes: SemanticModelDefinitionAttrTypes()},
		"properties":   types.MapType{ElemType: types.StringType},
		"revision":     types.Int64Type,
		"status":       types.StringType,
		"published_by": types.StringType,
		"published_at": types.StringType,
		"audit":        types.ObjectType{AttrTypes: AuditAttrTypes},
	}
}

// SemanticModelsDataSourceTFModel is the framework representation of the
// gravitino_semantic_models data source.
type SemanticModelsDataSourceTFModel struct {
	Metalake       types.String `tfsdk:"metalake"`
	Catalog        types.String `tfsdk:"catalog"`
	Schema         types.String `tfsdk:"schema"`
	SemanticModels types.List   `tfsdk:"semantic_models"`
}

// SemanticModelRevisionsDataSourceTFModel is the framework representation of
// the gravitino_semantic_model_revisions data source.
type SemanticModelRevisionsDataSourceTFModel struct {
	Metalake  types.String `tfsdk:"metalake"`
	Catalog   types.String `tfsdk:"catalog"`
	Schema    types.String `tfsdk:"schema"`
	Name      types.String `tfsdk:"name"`
	Revisions types.List   `tfsdk:"revisions"`
}

// SemanticModelMetricInfoTFModel is the framework representation of one metric
// with its namespace.
type SemanticModelMetricInfoTFModel struct {
	Namespace types.List   `tfsdk:"namespace"`
	Metric    types.Object `tfsdk:"metric"`
}

// SemanticModelMetricsDataSourceTFModel is the framework representation of the
// gravitino_semantic_model_metrics data source.
type SemanticModelMetricsDataSourceTFModel struct {
	Metalake    types.String `tfsdk:"metalake"`
	Catalog     types.String `tfsdk:"catalog"`
	Schema      types.String `tfsdk:"schema"`
	Details     types.Bool   `tfsdk:"details"`
	Identifiers types.List   `tfsdk:"identifiers"`
	Metrics     types.List   `tfsdk:"metrics"`
}

// SemanticModelDatasetsDataSourceTFModel is the framework representation of the
// gravitino_semantic_model_datasets data source.
type SemanticModelDatasetsDataSourceTFModel struct {
	Metalake       types.String `tfsdk:"metalake"`
	ObjectType     types.String `tfsdk:"object_type"`
	ObjectFullName types.String `tfsdk:"object_full_name"`
	Datasets       types.List   `tfsdk:"datasets"`
}

// SemanticModelOssieDataSourceTFModel is the framework representation of the
// gravitino_semantic_model_ossie data source.
type SemanticModelOssieDataSourceTFModel struct {
	Metalake    types.String `tfsdk:"metalake"`
	Catalog     types.String `tfsdk:"catalog"`
	Schema      types.String `tfsdk:"schema"`
	Name        types.String `tfsdk:"name"`
	Revision    types.String `tfsdk:"revision"`
	Format      types.String `tfsdk:"format"`
	Document    types.String `tfsdk:"document"`
	ContentType types.String `tfsdk:"content_type"`
}

// SemanticModelDefinitionFromObject converts the framework representation of a
// definition into the API representation. The caller must ensure the object is
// fully known; an unknown nested value is reported as a diagnostic because the
// API cannot accept it.
func SemanticModelDefinitionFromObject(ctx context.Context, value types.Object, diags *diag.Diagnostics) SemanticModelDefinition {
	if value.IsNull() || value.IsUnknown() {
		return SemanticModelDefinition{}
	}
	var model SemanticModelDefinitionTFSDK
	diags.Append(value.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return SemanticModelDefinition{}
	}

	definition := SemanticModelDefinition{
		AIContext:        SemanticModelAIContextFromObject(ctx, model.AIContext, diags),
		Datasets:         SemanticModelDatasetsFromList(ctx, model.Datasets, diags),
		Relationships:    SemanticModelRelationshipsFromList(ctx, model.Relationships, diags),
		Metrics:          SemanticModelMetricsFromList(ctx, model.Metrics, diags),
		CustomExtensions: SemanticModelCustomExtensionsFromList(ctx, model.CustomExtensions, diags),
	}
	if definition.Datasets == nil {
		definition.Datasets = make([]SemanticModelDataset, 0)
	}
	return definition
}

// SemanticModelDefinitionToObject converts the API representation of a
// definition into the framework representation.
func SemanticModelDefinitionToObject(ctx context.Context, definition SemanticModelDefinition, diags *diag.Diagnostics) types.Object {
	model := SemanticModelDefinitionTFSDK{
		AIContext:        SemanticModelAIContextToObject(definition.AIContext, diags),
		Datasets:         SemanticModelDatasetsToList(ctx, definition.Datasets, diags),
		Relationships:    SemanticModelRelationshipsToList(ctx, definition.Relationships, diags),
		Metrics:          SemanticModelMetricsToList(ctx, definition.Metrics, diags),
		CustomExtensions: SemanticModelCustomExtensionsToList(ctx, definition.CustomExtensions, diags),
	}
	object, objectDiags := types.ObjectValueFrom(ctx, SemanticModelDefinitionAttrTypes(), model)
	diags.Append(objectDiags...)
	return object
}

// SemanticModelAIContextFromObject converts the framework representation of an
// AI context into the API's string-or-object JSON value. A text value and the
// object members are mutually exclusive, matching the oneOf of the API.
func SemanticModelAIContextFromObject(ctx context.Context, value types.Object, diags *diag.Diagnostics) json.RawMessage {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var model SemanticModelAIContextTFSDK
	diags.Append(value.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}

	if !model.Text.IsNull() && !model.Text.IsUnknown() {
		if semanticModelAIContextHasObject(model) {
			diags.AddError(
				"Invalid ai_context",
				"ai_context.text cannot be combined with ai_context.instructions, synonyms, examples or extra: "+
					"the Gravitino API accepts exactly one string or object value.",
			)
			return nil
		}
		return semanticModelMarshalJSON(model.Text.ValueString(), diags)
	}

	object := make(map[string]json.RawMessage)
	if !model.Instructions.IsNull() && !model.Instructions.IsUnknown() {
		object["instructions"] = semanticModelMarshalJSON(model.Instructions.ValueString(), diags)
	}
	if !model.Synonyms.IsNull() && !model.Synonyms.IsUnknown() {
		object["synonyms"] = semanticModelMarshalJSON(semanticModelListToStrings(model.Synonyms), diags)
	}
	if !model.Examples.IsNull() && !model.Examples.IsUnknown() {
		object["examples"] = semanticModelMarshalJSON(semanticModelListToStrings(model.Examples), diags)
	}
	if !model.Extra.IsNull() && !model.Extra.IsUnknown() {
		extra := make(map[string]string)
		diags.Append(model.Extra.ElementsAs(ctx, &extra, false)...)
		for _, key := range sortedSemanticModelKeys(extra) {
			if !json.Valid([]byte(extra[key])) {
				diags.AddAttributeError(
					path.Root("ai_context"),
					"Invalid ai_context.extra value",
					fmt.Sprintf("ai_context.extra[%q] must be a JSON-encoded value, for example \"true\", \"0.95\" or \"\\\"text\\\"\"; got %q.", key, extra[key]),
				)
				continue
			}
			object[key] = json.RawMessage(extra[key])
		}
	}
	if diags.HasError() {
		return nil
	}
	return semanticModelMarshalJSON(object, diags)
}

// SemanticModelAIContextToObject converts an API AI context into the framework
// representation. An unknown or absent value becomes a null object.
func SemanticModelAIContextToObject(value json.RawMessage, diags *diag.Diagnostics) types.Object {
	attrTypes := SemanticModelAIContextAttrTypes()
	if len(value) == 0 || string(value) == "null" {
		return types.ObjectNull(attrTypes)
	}

	var text string
	if err := json.Unmarshal(value, &text); err == nil {
		return semanticModelObjectValue(context.Background(), attrTypes, SemanticModelAIContextTFSDK{
			Text:         types.StringValue(text),
			Instructions: types.StringNull(),
			Synonyms:     types.ListNull(types.StringType),
			Examples:     types.ListNull(types.StringType),
			Extra:        types.MapNull(types.StringType),
		}, diags)
	}

	var members map[string]json.RawMessage
	if err := json.Unmarshal(value, &members); err != nil {
		diags.AddError("Invalid ai_context response", fmt.Sprintf("The server returned an aiContext that is neither a string nor an object: %s", err))
		return types.ObjectNull(attrTypes)
	}

	model := SemanticModelAIContextTFSDK{
		Text:         types.StringNull(),
		Instructions: types.StringNull(),
		Synonyms:     types.ListNull(types.StringType),
		Examples:     types.ListNull(types.StringType),
		Extra:        types.MapNull(types.StringType),
	}
	extra := make(map[string]string)
	for _, key := range sortedSemanticModelRawKeys(members) {
		raw := members[key]
		switch key {
		case "instructions":
			var instructions string
			if err := json.Unmarshal(raw, &instructions); err == nil {
				model.Instructions = types.StringValue(instructions)
				continue
			}
		case "synonyms":
			var synonyms []string
			if err := json.Unmarshal(raw, &synonyms); err == nil {
				model.Synonyms = semanticModelStringsToList(synonyms)
				continue
			}
		case "examples":
			var examples []string
			if err := json.Unmarshal(raw, &examples); err == nil {
				model.Examples = semanticModelStringsToList(examples)
				continue
			}
		}
		extra[key] = string(raw)
	}
	if len(extra) > 0 {
		model.Extra = semanticModelStringsToMap(extra, diags)
	}
	return semanticModelObjectValue(context.Background(), attrTypes, model, diags)
}

// semanticModelAIContextHasObject reports whether any object member of an AI
// context is set.
func semanticModelAIContextHasObject(model SemanticModelAIContextTFSDK) bool {
	for _, value := range []attr.Value{model.Instructions, model.Synonyms, model.Examples, model.Extra} {
		if !value.IsNull() && !value.IsUnknown() {
			return true
		}
	}
	return false
}

// SemanticModelDatasetsFromList decodes a dataset list. A null or unknown list
// yields nil.
func SemanticModelDatasetsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) []SemanticModelDataset {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var models []SemanticModelDatasetTFSDK
	diags.Append(value.ElementsAs(ctx, &models, false)...)
	if diags.HasError() {
		return nil
	}
	result := make([]SemanticModelDataset, 0, len(models))
	for _, model := range models {
		result = append(result, SemanticModelDatasetFromTFSDK(ctx, model, diags))
	}
	return result
}

// SemanticModelDatasetsToList encodes a dataset list.
func SemanticModelDatasetsToList(ctx context.Context, datasets []SemanticModelDataset, diags *diag.Diagnostics) types.List {
	items := make([]attr.Value, 0, len(datasets))
	for _, dataset := range datasets {
		items = append(items, SemanticModelDatasetToTFSDK(ctx, dataset, diags))
	}
	return semanticModelListValue(types.ObjectType{AttrTypes: SemanticModelDatasetAttrTypes()}, items, diags)
}

// SemanticModelDatasetFromTFSDK converts one dataset.
func SemanticModelDatasetFromTFSDK(ctx context.Context, model SemanticModelDatasetTFSDK, diags *diag.Diagnostics) SemanticModelDataset {
	dataset := SemanticModelDataset{
		Name:             model.Name.ValueString(),
		Source:           SemanticModelSourceFromObject(ctx, model.Source, diags),
		PrimaryKey:       semanticModelStringListPointer(model.PrimaryKey),
		UniqueKeys:       semanticModelUniqueKeysPointer(model.UniqueKeys, diags),
		Description:      semanticModelStringPointer(model.Description),
		AIContext:        SemanticModelAIContextFromObject(ctx, model.AIContext, diags),
		CustomExtensions: SemanticModelCustomExtensionsFromList(ctx, model.CustomExtensions, diags),
	}
	if !model.Fields.IsNull() && !model.Fields.IsUnknown() {
		var fields []SemanticModelFieldTFSDK
		diags.Append(model.Fields.ElementsAs(ctx, &fields, false)...)
		if !diags.HasError() {
			converted := make([]SemanticModelField, 0, len(fields))
			for _, field := range fields {
				converted = append(converted, SemanticModelFieldFromTFSDK(ctx, field, diags))
			}
			dataset.Fields = &converted
		}
	}
	return dataset
}

// SemanticModelDatasetToTFSDK converts one dataset.
func SemanticModelDatasetToTFSDK(ctx context.Context, dataset SemanticModelDataset, diags *diag.Diagnostics) types.Object {
	model := SemanticModelDatasetTFSDK{
		Name:             types.StringValue(dataset.Name),
		Source:           SemanticModelSourceToObject(ctx, dataset.Source, diags),
		PrimaryKey:       semanticModelStringListPointerToState(dataset.PrimaryKey),
		UniqueKeys:       semanticModelUniqueKeysToState(dataset.UniqueKeys, diags),
		Description:      semanticModelStringPointerToState(dataset.Description),
		AIContext:        SemanticModelAIContextToObject(dataset.AIContext, diags),
		Fields:           SemanticModelFieldsToList(ctx, dataset.Fields, diags),
		CustomExtensions: SemanticModelCustomExtensionsToList(ctx, dataset.CustomExtensions, diags),
	}
	return semanticModelObjectValue(ctx, SemanticModelDatasetAttrTypes(), model, diags)
}

// SemanticModelSourceFromObject converts the framework representation of a
// source into the API representation.
func SemanticModelSourceFromObject(ctx context.Context, value types.Object, diags *diag.Diagnostics) SemanticModelSource {
	if value.IsNull() || value.IsUnknown() {
		return SemanticModelSource{}
	}
	var model SemanticModelSourceTFSDK
	diags.Append(value.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return SemanticModelSource{}
	}
	return SemanticModelSource{
		Namespace: semanticModelListToStrings(model.Namespace),
		Name:      model.Name.ValueString(),
	}
}

// SemanticModelSourceToObject converts a source into the framework
// representation.
func SemanticModelSourceToObject(ctx context.Context, source SemanticModelSource, diags *diag.Diagnostics) types.Object {
	model := SemanticModelSourceTFSDK{
		Namespace: semanticModelStringsToList(source.Namespace),
		Name:      types.StringValue(source.Name),
	}
	return semanticModelObjectValue(ctx, SemanticModelSourceAttrTypes(), model, diags)
}

// SemanticModelFieldsToList encodes a field list. A nil pointer yields a null
// list, preserving the API's omitted-versus-empty distinction.
func SemanticModelFieldsToList(ctx context.Context, fields *[]SemanticModelField, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: SemanticModelFieldAttrTypes()}
	if fields == nil {
		return types.ListNull(elementType)
	}
	items := make([]attr.Value, 0, len(*fields))
	for _, field := range *fields {
		items = append(items, SemanticModelFieldToTFSDK(ctx, field, diags))
	}
	return semanticModelListValue(elementType, items, diags)
}

// SemanticModelFieldFromTFSDK converts one field.
func SemanticModelFieldFromTFSDK(ctx context.Context, model SemanticModelFieldTFSDK, diags *diag.Diagnostics) SemanticModelField {
	return SemanticModelField{
		Name:             model.Name.ValueString(),
		Expression:       SemanticModelExpressionFromObject(ctx, model.Expression, diags),
		Dimension:        SemanticModelDimensionFromObject(ctx, model.Dimension, diags),
		Label:            semanticModelStringPointer(model.Label),
		Description:      semanticModelStringPointer(model.Description),
		Datatype:         model.Datatype.ValueString(),
		AIContext:        SemanticModelAIContextFromObject(ctx, model.AIContext, diags),
		CustomExtensions: SemanticModelCustomExtensionsFromList(ctx, model.CustomExtensions, diags),
	}
}

// SemanticModelFieldToTFSDK converts one field.
func SemanticModelFieldToTFSDK(ctx context.Context, field SemanticModelField, diags *diag.Diagnostics) types.Object {
	model := SemanticModelFieldTFSDK{
		Name:             types.StringValue(field.Name),
		Expression:       SemanticModelExpressionToObject(ctx, field.Expression, diags),
		Dimension:        SemanticModelDimensionToObject(ctx, field.Dimension, diags),
		Label:            semanticModelStringPointerToState(field.Label),
		Description:      semanticModelStringPointerToState(field.Description),
		Datatype:         semanticModelStringValue(field.Datatype),
		AIContext:        SemanticModelAIContextToObject(field.AIContext, diags),
		CustomExtensions: SemanticModelCustomExtensionsToList(ctx, field.CustomExtensions, diags),
	}
	return semanticModelObjectValue(ctx, SemanticModelFieldAttrTypes(), model, diags)
}

// SemanticModelExpressionFromObject converts the framework representation of an
// expression into the API representation.
func SemanticModelExpressionFromObject(ctx context.Context, value types.Object, diags *diag.Diagnostics) SemanticModelExpression {
	if value.IsNull() || value.IsUnknown() {
		return SemanticModelExpression{}
	}
	var model SemanticModelExpressionTFSDK
	diags.Append(value.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return SemanticModelExpression{}
	}
	var dialects []SemanticModelDialectExpressionTFSDK
	diags.Append(model.Dialects.ElementsAs(ctx, &dialects, false)...)
	result := make([]SemanticModelDialectExpression, 0, len(dialects))
	for _, dialect := range dialects {
		result = append(result, SemanticModelDialectExpression{
			Dialect:    dialect.Dialect.ValueString(),
			Expression: dialect.Expression.ValueString(),
		})
	}
	return SemanticModelExpression{Dialects: result}
}

// SemanticModelExpressionToObject converts an expression into the framework
// representation.
func SemanticModelExpressionToObject(ctx context.Context, expression SemanticModelExpression, diags *diag.Diagnostics) types.Object {
	items := make([]attr.Value, 0, len(expression.Dialects))
	for _, dialect := range expression.Dialects {
		model := SemanticModelDialectExpressionTFSDK{
			Dialect:    types.StringValue(dialect.Dialect),
			Expression: types.StringValue(dialect.Expression),
		}
		items = append(items, semanticModelObjectValue(ctx, SemanticModelDialectExpressionAttrTypes(), model, diags))
	}
	model := SemanticModelExpressionTFSDK{
		Dialects: semanticModelListValue(types.ObjectType{AttrTypes: SemanticModelDialectExpressionAttrTypes()}, items, diags),
	}
	return semanticModelObjectValue(ctx, SemanticModelExpressionAttrTypes(), model, diags)
}

// SemanticModelDimensionFromObject converts the framework representation of a
// dimension. A present but empty object yields an empty dimension, which the
// API keeps distinct from an omitted one.
func SemanticModelDimensionFromObject(ctx context.Context, value types.Object, diags *diag.Diagnostics) *SemanticModelDimension {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var model SemanticModelDimensionTFSDK
	diags.Append(value.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	dimension := &SemanticModelDimension{}
	if !model.IsTime.IsNull() && !model.IsTime.IsUnknown() {
		isTime := model.IsTime.ValueBool()
		dimension.IsTime = &isTime
	}
	return dimension
}

// SemanticModelDimensionToObject converts a dimension into the framework
// representation.
func SemanticModelDimensionToObject(ctx context.Context, dimension *SemanticModelDimension, diags *diag.Diagnostics) types.Object {
	if dimension == nil {
		return types.ObjectNull(SemanticModelDimensionAttrTypes())
	}
	model := SemanticModelDimensionTFSDK{IsTime: types.BoolNull()}
	if dimension.IsTime != nil {
		model.IsTime = types.BoolValue(*dimension.IsTime)
	}
	return semanticModelObjectValue(ctx, SemanticModelDimensionAttrTypes(), model, diags)
}

// SemanticModelRelationshipsFromList decodes a relationship list.
func SemanticModelRelationshipsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) *[]SemanticModelRelationship {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var models []SemanticModelRelationshipTFSDK
	diags.Append(value.ElementsAs(ctx, &models, false)...)
	if diags.HasError() {
		return nil
	}
	result := make([]SemanticModelRelationship, 0, len(models))
	for _, model := range models {
		result = append(result, SemanticModelRelationship{
			Name:             model.Name.ValueString(),
			From:             model.From.ValueString(),
			To:               model.To.ValueString(),
			FromColumns:      semanticModelListToStrings(model.FromColumns),
			ToColumns:        semanticModelListToStrings(model.ToColumns),
			AIContext:        SemanticModelAIContextFromObject(ctx, model.AIContext, diags),
			CustomExtensions: SemanticModelCustomExtensionsFromList(ctx, model.CustomExtensions, diags),
		})
	}
	return &result
}

// SemanticModelRelationshipsToList encodes a relationship list. A nil pointer
// yields a null list.
func SemanticModelRelationshipsToList(ctx context.Context, relationships *[]SemanticModelRelationship, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: SemanticModelRelationshipAttrTypes()}
	if relationships == nil {
		return types.ListNull(elementType)
	}
	items := make([]attr.Value, 0, len(*relationships))
	for _, relationship := range *relationships {
		model := SemanticModelRelationshipTFSDK{
			Name:             types.StringValue(relationship.Name),
			From:             types.StringValue(relationship.From),
			To:               types.StringValue(relationship.To),
			FromColumns:      semanticModelStringsToList(relationship.FromColumns),
			ToColumns:        semanticModelStringsToList(relationship.ToColumns),
			AIContext:        SemanticModelAIContextToObject(relationship.AIContext, diags),
			CustomExtensions: SemanticModelCustomExtensionsToList(ctx, relationship.CustomExtensions, diags),
		}
		items = append(items, semanticModelObjectValue(ctx, SemanticModelRelationshipAttrTypes(), model, diags))
	}
	return semanticModelListValue(elementType, items, diags)
}

// SemanticModelMetricsFromList decodes a metric list.
func SemanticModelMetricsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) *[]SemanticModelMetric {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var models []SemanticModelMetricTFSDK
	diags.Append(value.ElementsAs(ctx, &models, false)...)
	if diags.HasError() {
		return nil
	}
	result := make([]SemanticModelMetric, 0, len(models))
	for _, model := range models {
		result = append(result, SemanticModelMetricFromTFSDK(ctx, model, diags))
	}
	return &result
}

// SemanticModelMetricsToList encodes a metric list. A nil pointer yields a null
// list.
func SemanticModelMetricsToList(ctx context.Context, metrics *[]SemanticModelMetric, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: SemanticModelMetricAttrTypes()}
	if metrics == nil {
		return types.ListNull(elementType)
	}
	items := make([]attr.Value, 0, len(*metrics))
	for _, metric := range *metrics {
		items = append(items, SemanticModelMetricToTFSDK(ctx, metric, diags))
	}
	return semanticModelListValue(elementType, items, diags)
}

// SemanticModelMetricFromTFSDK converts one metric.
func SemanticModelMetricFromTFSDK(ctx context.Context, model SemanticModelMetricTFSDK, diags *diag.Diagnostics) SemanticModelMetric {
	return SemanticModelMetric{
		Name:             model.Name.ValueString(),
		Expression:       SemanticModelExpressionFromObject(ctx, model.Expression, diags),
		Description:      semanticModelStringPointer(model.Description),
		Datatype:         model.Datatype.ValueString(),
		AIContext:        SemanticModelAIContextFromObject(ctx, model.AIContext, diags),
		CustomExtensions: SemanticModelCustomExtensionsFromList(ctx, model.CustomExtensions, diags),
	}
}

// SemanticModelMetricToTFSDK converts one metric.
func SemanticModelMetricToTFSDK(ctx context.Context, metric SemanticModelMetric, diags *diag.Diagnostics) types.Object {
	model := SemanticModelMetricTFSDK{
		Name:             types.StringValue(metric.Name),
		Expression:       SemanticModelExpressionToObject(ctx, metric.Expression, diags),
		Description:      semanticModelStringPointerToState(metric.Description),
		Datatype:         semanticModelStringValue(metric.Datatype),
		AIContext:        SemanticModelAIContextToObject(metric.AIContext, diags),
		CustomExtensions: SemanticModelCustomExtensionsToList(ctx, metric.CustomExtensions, diags),
	}
	return semanticModelObjectValue(ctx, SemanticModelMetricAttrTypes(), model, diags)
}

// SemanticModelCustomExtensionsFromList decodes a custom extension list.
func SemanticModelCustomExtensionsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) *[]SemanticModelCustomExtension {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var models []SemanticModelCustomExtensionTFSDK
	diags.Append(value.ElementsAs(ctx, &models, false)...)
	if diags.HasError() {
		return nil
	}
	result := make([]SemanticModelCustomExtension, 0, len(models))
	for _, model := range models {
		result = append(result, SemanticModelCustomExtension{
			VendorName: model.VendorName.ValueString(),
			Data:       model.Data.ValueString(),
		})
	}
	return &result
}

// SemanticModelCustomExtensionsToList encodes a custom extension list. A nil
// pointer yields a null list.
func SemanticModelCustomExtensionsToList(ctx context.Context, extensions *[]SemanticModelCustomExtension, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: SemanticModelCustomExtensionAttrTypes()}
	if extensions == nil {
		return types.ListNull(elementType)
	}
	items := make([]attr.Value, 0, len(*extensions))
	for _, extension := range *extensions {
		model := SemanticModelCustomExtensionTFSDK{
			VendorName: types.StringValue(extension.VendorName),
			Data:       types.StringValue(extension.Data),
		}
		items = append(items, semanticModelObjectValue(ctx, SemanticModelCustomExtensionAttrTypes(), model, diags))
	}
	return semanticModelListValue(elementType, items, diags)
}

// SemanticModelRevisionToTFSDK converts one revision summary.
func SemanticModelRevisionToTFSDK(ctx context.Context, revision SemanticModelRevision, diags *diag.Diagnostics) types.Object {
	audit, auditDiags := AuditToObjectValue(ctx, revision.Audit)
	diags.Append(auditDiags...)
	model := SemanticModelRevisionTFSDK{
		Revision:    types.Int64Value(int64(revision.Revision)),
		Status:      types.StringValue(revision.Status),
		PublishedBy: semanticModelStringValue(revision.PublishedBy),
		PublishedAt: semanticModelStringValue(revision.PublishedAt),
		Audit:       audit,
	}
	return semanticModelObjectValue(ctx, SemanticModelRevisionAttrTypes(), model, diags)
}

// SemanticModelIdentifierToTFSDK converts one name identifier.
func SemanticModelIdentifierToTFSDK(ctx context.Context, identifier NameIdentifier, diags *diag.Diagnostics) types.Object {
	model := SemanticModelIdentifierTFSDK{
		Namespace: semanticModelStringsToList(identifier.Namespace),
		Name:      types.StringValue(identifier.Name),
	}
	return semanticModelObjectValue(ctx, SemanticModelIdentifierAttrTypes(), model, diags)
}

// semanticModelObjectValue builds an object value and reports a diagnostic
// instead of panicking when the conversion fails.
func semanticModelObjectValue(ctx context.Context, attrTypes map[string]attr.Type, model any, diags *diag.Diagnostics) types.Object {
	object, objectDiags := types.ObjectValueFrom(ctx, attrTypes, model)
	diags.Append(objectDiags...)
	return object
}

// semanticModelListValue builds a list value and reports a diagnostic instead
// of panicking when the conversion fails.
func semanticModelListValue(elementType attr.Type, items []attr.Value, diags *diag.Diagnostics) types.List {
	list, listDiags := types.ListValue(elementType, items)
	diags.Append(listDiags...)
	return list
}

// semanticModelMarshalJSON encodes value as JSON and reports a diagnostic on
// failure. The values here are plain strings, string slices and string maps,
// which only fail to marshal in pathological cases.
func semanticModelMarshalJSON(value any, diags *diag.Diagnostics) json.RawMessage {
	encoded, err := json.Marshal(value)
	if err != nil {
		diags.AddError("Failed to encode ai_context", err.Error())
		return nil
	}
	return encoded
}

// semanticModelStringPointer converts an optional framework string into the API
// pointer form. Null and unknown values become nil.
func semanticModelStringPointer(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := value.ValueString()
	return &result
}

// semanticModelStringPointerToState converts an API pointer into a framework
// string.
func semanticModelStringPointerToState(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(*value)
}

// semanticModelStringValue maps an optional API string to a framework value: the
// empty string is the API's "absent" for these fields.
func semanticModelStringValue(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}

// semanticModelStringListPointer converts an optional string list into the API
// pointer form. A null list becomes nil (omitted) and an empty list becomes a
// pointer to an empty slice (explicitly empty).
func semanticModelStringListPointer(value types.List) *[]string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := semanticModelListToStrings(value)
	return &result
}

// semanticModelStringListPointerToState converts an API pointer to a framework
// list.
func semanticModelStringListPointerToState(value *[]string) types.List {
	if value == nil {
		return types.ListNull(types.StringType)
	}
	return semanticModelStringsToList(*value)
}

// semanticModelUniqueKeysPointer converts the list-of-lists unique keys into
// the API pointer form, preserving an explicitly empty list.
func semanticModelUniqueKeysPointer(value types.List, diags *diag.Diagnostics) *[][]string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([][]string, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		list, ok := element.(types.List)
		if !ok {
			diags.AddError("Invalid unique_keys", "Every unique_keys entry must be a list of field names.")
			return nil
		}
		result = append(result, semanticModelListToStrings(list))
	}
	return &result
}

// semanticModelUniqueKeysToState converts the API unique keys into a framework
// list.
func semanticModelUniqueKeysToState(value *[][]string, diags *diag.Diagnostics) types.List {
	elementType := types.ListType{ElemType: types.StringType}
	if value == nil {
		return types.ListNull(elementType)
	}
	items := make([]attr.Value, 0, len(*value))
	for _, keys := range *value {
		items = append(items, semanticModelStringsToList(keys))
	}
	return semanticModelListValue(elementType, items, diags)
}

// semanticModelListToStrings converts a framework list of strings into a Go
// slice. Null, unknown and non-string elements are ignored.
func semanticModelListToStrings(value types.List) []string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([]string, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		if s, ok := element.(types.String); ok {
			result = append(result, s.ValueString())
		}
	}
	return result
}

// semanticModelStringsToList converts a Go slice into a framework list.
func semanticModelStringsToList(values []string) types.List {
	if values == nil {
		return types.ListNull(types.StringType)
	}
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.ListValueMust(types.StringType, elements)
}

// semanticModelStringsToMap converts a string map into a framework map.
func semanticModelStringsToMap(values map[string]string, diags *diag.Diagnostics) types.Map {
	if len(values) == 0 {
		return types.MapNull(types.StringType)
	}
	value, valueDiags := types.MapValueFrom(context.Background(), types.StringType, values)
	diags.Append(valueDiags...)
	return value
}

// sortedSemanticModelKeys returns the keys of a string map in lexical order, so
// diagnostics and payloads are deterministic.
func sortedSemanticModelKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// sortedSemanticModelRawKeys returns the keys of a raw JSON map in lexical
// order.
func sortedSemanticModelRawKeys(values map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
