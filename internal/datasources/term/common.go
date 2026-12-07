package term

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// checkServerVersion rejects a server that predates Gravitino 2.0.0, which
// introduced the terms API. An unknown version stays permissive, matching
// client.AtLeast.
func checkServerVersion(c *client.Client, diags *diag.Diagnostics) bool {
	if err := c.CheckMinimumVersion(2, 0, 0, "the gravitino_term data sources"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

// TermItemAttrTypes describes one term of a list-shaped data source.
var TermItemAttrTypes = map[string]attr.Type{
	"name":           types.StringType,
	"definition":     types.StringType,
	"synonyms":       types.SetType{ElemType: types.StringType},
	"status":         types.StringType,
	"domains":        types.SetType{ElemType: types.StringType},
	"broader":        types.SetType{ElemType: types.StringType},
	"related":        types.SetType{ElemType: types.StringType},
	"links":          types.ListType{ElemType: types.ObjectType{AttrTypes: models.TermLinkAttrTypes}},
	"source_ref":     types.StringType,
	"properties":     types.MapType{ElemType: types.StringType},
	"contains":       types.SetType{ElemType: types.StringType},
	"replaced_by":    types.StringType,
	"narrower":       types.SetType{ElemType: types.StringType},
	"matched_by":     types.ListType{ElemType: types.ObjectType{AttrTypes: models.TermMatchAttrTypes}},
	"owner":          types.ObjectType{AttrTypes: models.TermOwnerAttrTypes},
	"version":        types.Int64Type,
	"revision_token": types.StringType,
	"audit":          types.ObjectType{AttrTypes: models.AuditAttrTypes},
}

// BindingItemAttrTypes describes one entry of the bindings data source.
var BindingItemAttrTypes = map[string]attr.Type{
	"kind":             types.StringType,
	"object_type":      types.StringType,
	"object_full_name": types.StringType,
	"metric":           types.StringType,
}

// termItemObject converts a term to the object shape of the list-shaped data
// sources.
func termItemObject(ctx context.Context, t *models.Term) (types.Object, diag.Diagnostics) {
	var diags diag.Diagnostics

	audit, auditDiags := models.AuditToObjectValue(ctx, t.Audit)
	diags.Append(auditDiags...)

	return types.ObjectValue(TermItemAttrTypes, map[string]attr.Value{
		"name":           types.StringValue(t.Name),
		"definition":     stringOrNull(t.Definition),
		"synonyms":       stringSetOrNull(t.Synonyms),
		"status":         types.StringValue(t.Status),
		"domains":        stringSetOrNull(t.Domains),
		"broader":        stringSetOrNull(t.Broader),
		"related":        stringSetOrNull(t.Related),
		"links":          linksListOrNull(ctx, t.Links, &diags),
		"source_ref":     stringOrNull(t.SourceRef),
		"properties":     propertiesMapOrNull(ctx, t.Properties, &diags),
		"contains":       stringSetOrNull(t.Contains),
		"replaced_by":    stringOrNull(t.ReplacedBy),
		"narrower":       stringSetOrNull(t.Narrower),
		"matched_by":     matchesListOrNull(ctx, t.MatchedBy, &diags),
		"owner":          ownerObjectOrNull(ctx, t.Owner, &diags),
		"version":        types.Int64Value(t.Version),
		"revision_token": types.StringValue(t.RevisionToken),
		"audit":          audit,
	})
}

func bindingItemObject(ctx context.Context, binding *models.TermBinding) (types.Object, diag.Diagnostics) {
	metric := types.StringNull()
	if binding.Metric != "" {
		metric = types.StringValue(binding.Metric)
	}

	return types.ObjectValue(BindingItemAttrTypes, map[string]attr.Value{
		"kind":             types.StringValue(binding.Kind),
		"object_type":      types.StringValue(binding.Object.Type),
		"object_full_name": types.StringValue(binding.Object.FullName),
		"metric":           metric,
	})
}

func stringOrNull(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(*value)
}

func stringSetOrNull(values []string) types.Set {
	if len(values) == 0 {
		return types.SetNull(types.StringType)
	}

	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, elements)
}

func propertiesMapOrNull(ctx context.Context, values map[string]string, diags *diag.Diagnostics) types.Map {
	if len(values) == 0 {
		return types.MapNull(types.StringType)
	}
	result, d := types.MapValueFrom(ctx, types.StringType, values)
	diags.Append(d...)
	return result
}

func linksListOrNull(ctx context.Context, links []models.TermLink, diags *diag.Diagnostics) types.List {
	listType := types.ObjectType{AttrTypes: models.TermLinkAttrTypes}
	if len(links) == 0 {
		return types.ListNull(listType)
	}

	entries := make([]models.TermLinkTFSDK, 0, len(links))
	for _, link := range links {
		entries = append(entries, models.TermLinkTFSDK{
			Label: stringOrNull(link.Label),
			URL:   types.StringValue(link.URL),
		})
	}
	result, d := types.ListValueFrom(ctx, listType, entries)
	diags.Append(d...)
	return result
}

func ownerObjectOrNull(ctx context.Context, owner *models.TermOwner, diags *diag.Diagnostics) types.Object {
	if owner == nil {
		return types.ObjectNull(models.TermOwnerAttrTypes)
	}

	result, d := types.ObjectValueFrom(ctx, models.TermOwnerAttrTypes, models.TermOwnerTFSDK{
		Name: types.StringValue(owner.Name),
		Type: types.StringValue(owner.Type),
	})
	diags.Append(d...)
	return result
}

func matchesListOrNull(ctx context.Context, matches []models.TermMatch, diags *diag.Diagnostics) types.List {
	listType := types.ObjectType{AttrTypes: models.TermMatchAttrTypes}
	if len(matches) == 0 {
		return types.ListNull(listType)
	}

	entries := make([]models.TermMatchTFSDK, 0, len(matches))
	for _, match := range matches {
		entries = append(entries, models.TermMatchTFSDK{
			Word:  types.StringValue(match.Word),
			Field: types.StringValue(match.Field),
		})
	}
	result, d := types.ListValueFrom(ctx, listType, entries)
	diags.Append(d...)
	return result
}

// termItemAttributes is the nested schema of a term item. Each call returns a
// fresh map so the framework never shares schema state between data sources.
func termItemAttributes() map[string]dsschema.Attribute {
	return map[string]dsschema.Attribute{
		"name":           computedString("The term name."),
		"definition":     computedString("The term definition, or null."),
		"synonyms":       computedStringSet("Alternative names of the term."),
		"status":         computedString("The term status: DRAFT, APPROVED or DEPRECATED."),
		"domains":        computedStringSet("The governing domains of the term."),
		"broader":        computedStringSet("Names of the broader (parent) terms."),
		"related":        computedStringSet("Names of related terms."),
		"links":          computedLinks("External links of the term."),
		"source_ref":     computedString("The source reference of the term, or null."),
		"properties":     computedStringMap("Key-value properties of the term."),
		"contains":       computedStringSet("The visible direct parts of the term; null when the server does not report it."),
		"replaced_by":    computedString("The designated successor of a deprecated term, or null."),
		"narrower":       computedStringSet("Names of the narrower (child) terms."),
		"matched_by":     computedMatches("The words that matched a detailed lookup, when one was requested."),
		"owner":          computedOwner("The owner the server assigned on publication, or null."),
		"version":        computedInt64("The server-assigned term version."),
		"revision_token": computedString("The opaque revision token of the term."),
		"audit":          computedAudit("Audit information for the term."),
	}
}
