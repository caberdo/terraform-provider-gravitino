package models

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// The knowledge base API shipped with Gravitino 2.0.0
// (kb-articles.yaml). Everything in this file mirrors that document; the
// reference is
// https://github.com/apache/gravitino/blob/v2.0.0/docs/open-api/kb-articles.yaml.

// Article statuses, upper case as the API returns them
// (ArticleStatus in kb-articles.yaml).
const (
	ArticleStatusDraft      = "DRAFT"
	ArticleStatusPublished  = "PUBLISHED"
	ArticleStatusDeprecated = "DEPRECATED"
)

// ArticleStatuses holds every ArticleStatus value in the order of the
// OpenAPI enum.
var ArticleStatuses = []string{
	ArticleStatusDraft,
	ArticleStatusPublished,
	ArticleStatusDeprecated,
}

// Article body formats, upper case as the API returns them
// (ArticleBody.format in kb-articles.yaml).
const (
	ArticleFormatMarkdown = "MARKDOWN"
	ArticleFormatHTML     = "HTML"
)

// ArticleFormats holds every ArticleBody.format value.
var ArticleFormats = []string{
	ArticleFormatMarkdown,
	ArticleFormatHTML,
}

// ArticleObjectTypes holds the asset types an article can bind
// (ArticleObjectIdentifier.type in kb-articles.yaml), in the order of the
// OpenAPI description.
var ArticleObjectTypes = []string{
	ObjectTypeCatalog,
	ObjectTypeSchema,
	ObjectTypeTable,
	ObjectTypeView,
	ObjectTypeFileset,
	ObjectTypeTopic,
	ObjectTypeModel,
	ObjectTypeSemanticModel,
	ObjectTypeColumn,
}

// ArticleBody mirrors kb-articles.yaml#/components/schemas/ArticleBody. Content
// is carried as a plain string, never as an encoded JSON document, so the
// Markdown or HTML survives a round trip unchanged.
type ArticleBody struct {
	Format  string `json:"format"`
	Content string `json:"content"`
}

// ArticleObjectIdentifier mirrors
// kb-articles.yaml#/components/schemas/ArticleObjectIdentifier.
type ArticleObjectIdentifier struct {
	Type      string   `json:"type"`
	Namespace []string `json:"namespace"`
	Name      string   `json:"name"`
}

// ArticleOwner mirrors kb-articles.yaml#/components/schemas/ArticleOwner. The
// API reports the owner type in lower case ("user"/"group").
type ArticleOwner struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ArticleTerm mirrors one entry of
// kb-articles.yaml#/components/schemas/ArticleTerms.
type ArticleTerm struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// ArticleCreateRequest mirrors
// kb-articles.yaml#/components/schemas/ArticleCreateRequest. Name is omitted
// when empty, which asks the server to generate a name from the title.
type ArticleCreateRequest struct {
	Name            string                    `json:"name,omitempty"`
	Title           string                    `json:"title"`
	Body            ArticleBody               `json:"body"`
	Status          string                    `json:"status,omitempty"`
	Domains         []string                  `json:"domains,omitempty"`
	Terms           []string                  `json:"terms,omitempty"`
	Objects         []ArticleObjectIdentifier `json:"objects,omitempty"`
	Comment         string                    `json:"comment,omitempty"`
	Synonyms        []string                  `json:"synonyms,omitempty"`
	SourceReference string                    `json:"sourceReference,omitempty"`
	Properties      map[string]string         `json:"properties,omitempty"`
}

// ArticleUpdatesRequest mirrors
// kb-articles.yaml#/components/schemas/ArticleUpdatesRequest.
type ArticleUpdatesRequest struct {
	ExpectedRevision string        `json:"expectedRevision,omitempty"`
	Updates          []interface{} `json:"updates"`
}

func newArticleUpdate(updateType string, extra map[string]interface{}) interface{} {
	update := make(map[string]interface{}, len(extra)+1)
	update["@type"] = updateType
	for key, value := range extra {
		update[key] = value
	}
	return update
}

// NewUpdateArticleTitleRequest builds the updateTitle operation.
func NewUpdateArticleTitleRequest(title string) interface{} {
	return newArticleUpdate("updateTitle", map[string]interface{}{"newTitle": title})
}

// NewUpdateArticleBodyRequest builds the updateBody operation.
func NewUpdateArticleBodyRequest(body ArticleBody) interface{} {
	return newArticleUpdate("updateBody", map[string]interface{}{"newBody": body})
}

// NewUpdateArticleDomainsRequest builds the updateDomains operation. An empty
// slice moves the article to General.
func NewUpdateArticleDomainsRequest(domains []string) interface{} {
	if domains == nil {
		domains = []string{}
	}
	return newArticleUpdate("updateDomains", map[string]interface{}{"newDomains": domains})
}

// NewUpdateArticleStatusRequest builds the updateStatus operation.
func NewUpdateArticleStatusRequest(status string) interface{} {
	return newArticleUpdate("updateStatus", map[string]interface{}{"newStatus": status})
}

// NewUpdateArticleCommentRequest builds the updateComment operation. A nil
// comment clears it, which the API expects as JSON null.
func NewUpdateArticleCommentRequest(comment *string) interface{} {
	return newArticleUpdate("updateComment", map[string]interface{}{"newComment": comment})
}

// NewUpdateArticleSynonymsRequest builds the updateSynonyms operation.
func NewUpdateArticleSynonymsRequest(synonyms []string) interface{} {
	if synonyms == nil {
		synonyms = []string{}
	}
	return newArticleUpdate("updateSynonyms", map[string]interface{}{"newSynonyms": synonyms})
}

// NewUpdateArticleSourceReferenceRequest builds the updateSourceReference
// operation. A nil reference clears it.
func NewUpdateArticleSourceReferenceRequest(sourceReference *string) interface{} {
	return newArticleUpdate("updateSourceReference", map[string]interface{}{"newSourceReference": sourceReference})
}

// NewSetArticlePropertyRequest builds the setProperty operation.
func NewSetArticlePropertyRequest(property, value string) interface{} {
	return newArticleUpdate("setProperty", map[string]interface{}{"property": property, "value": value})
}

// NewRemoveArticlePropertyRequest builds the removeProperty operation.
func NewRemoveArticlePropertyRequest(property string) interface{} {
	return newArticleUpdate("removeProperty", map[string]interface{}{"property": property})
}

// NewAddArticleTermsRequest builds the addTerms operation.
func NewAddArticleTermsRequest(terms []string) interface{} {
	return newArticleUpdate("addTerms", map[string]interface{}{"terms": terms})
}

// NewRemoveArticleTermsRequest builds the removeTerms operation.
func NewRemoveArticleTermsRequest(terms []string) interface{} {
	return newArticleUpdate("removeTerms", map[string]interface{}{"terms": terms})
}

// NewAddArticleObjectsRequest builds the addObjects operation.
func NewAddArticleObjectsRequest(objects []ArticleObjectIdentifier) interface{} {
	return newArticleUpdate("addObjects", map[string]interface{}{"objects": objects})
}

// NewRemoveArticleObjectsRequest builds the removeObjects operation.
func NewRemoveArticleObjectsRequest(objects []ArticleObjectIdentifier) interface{} {
	return newArticleUpdate("removeObjects", map[string]interface{}{"objects": objects})
}

// ArticleMetadata mirrors kb-articles.yaml#/components/schemas/ArticleMetadata.
// The audit block is the snake_case `audit_info` key of that schema.
type ArticleMetadata struct {
	Name            string                    `json:"name"`
	Title           string                    `json:"title"`
	Status          string                    `json:"status"`
	Domains         []string                  `json:"domains"`
	Terms           []ArticleTerm             `json:"terms"`
	TermsHasMore    bool                      `json:"termsHasMore"`
	Objects         []ArticleObjectIdentifier `json:"objects"`
	ObjectsHasMore  bool                      `json:"objectsHasMore"`
	Comment         string                    `json:"comment,omitempty"`
	Synonyms        []string                  `json:"synonyms,omitempty"`
	SourceReference string                    `json:"sourceReference,omitempty"`
	Properties      map[string]string         `json:"properties,omitempty"`
	Owner           *ArticleOwner             `json:"owner"`
	Audit           *Audit                    `json:"audit_info,omitempty"`
	RevisionToken   string                    `json:"revisionToken"`
}

// ArticleSummary mirrors kb-articles.yaml#/components/schemas/ArticleSummary.
type ArticleSummary struct {
	Name         string        `json:"name"`
	Title        string        `json:"title"`
	Status       string        `json:"status"`
	Domains      []string      `json:"domains"`
	Owner        *ArticleOwner `json:"owner"`
	Terms        []ArticleTerm `json:"terms"`
	TermsHasMore bool          `json:"termsHasMore"`
	Audit        *Audit        `json:"audit_info,omitempty"`
}

// ArticleResponse mirrors the ArticleMetadata response wrapper
// ({code, article}).
type ArticleResponse struct {
	Code    int             `json:"code"`
	Article ArticleMetadata `json:"article"`
}

// ArticleContentResponse mirrors
// kb-articles.yaml#/components/schemas/ArticleContentResponse.
type ArticleContentResponse struct {
	Code          int         `json:"code"`
	Body          ArticleBody `json:"body"`
	RevisionToken string      `json:"revisionToken"`
}

// ArticleListResponse mirrors
// kb-articles.yaml#/components/schemas/ArticleListResponse.
type ArticleListResponse struct {
	Code     int              `json:"code"`
	Articles []ArticleSummary `json:"articles"`
	HasMore  bool             `json:"hasMore"`
}

// ArticleTermBindingsResponse mirrors
// kb-articles.yaml#/components/schemas/ArticleTermBindingsResponse.
type ArticleTermBindingsResponse struct {
	Code    int           `json:"code"`
	Terms   []ArticleTerm `json:"terms"`
	HasMore bool          `json:"hasMore"`
}

// ArticleAssetBindingsResponse mirrors
// kb-articles.yaml#/components/schemas/ArticleAssetBindingsResponse.
type ArticleAssetBindingsResponse struct {
	Code    int                       `json:"code"`
	Objects []ArticleObjectIdentifier `json:"objects"`
	HasMore bool                      `json:"hasMore"`
}

// ArticleDroppedResponse is the response of DELETE /kb-articles/{article}.
type ArticleDroppedResponse struct {
	Code    int  `json:"code"`
	Dropped bool `json:"dropped"`
}

// ArticleBodyTFSDK is the Terraform representation of an article body.
type ArticleBodyTFSDK struct {
	Format  types.String `tfsdk:"format"`
	Content types.String `tfsdk:"content"`
}

// ArticleObjectTFSDK is the Terraform representation of an article asset
// binding.
type ArticleObjectTFSDK struct {
	Type      types.String `tfsdk:"type"`
	Namespace types.List   `tfsdk:"namespace"`
	Name      types.String `tfsdk:"name"`
}

// ArticleTermTFSDK is the Terraform representation of an article term
// binding.
type ArticleTermTFSDK struct {
	Name   types.String `tfsdk:"name"`
	Status types.String `tfsdk:"status"`
}

// ArticleOwnerTFSDK is the Terraform representation of an article owner.
type ArticleOwnerTFSDK struct {
	Name types.String `tfsdk:"name"`
	Type types.String `tfsdk:"type"`
}

// ArticleBodyAttrTypes returns the attribute types of an article body object.
func ArticleBodyAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"format":  types.StringType,
		"content": types.StringType,
	}
}

// ArticleObjectAttrTypes returns the attribute types of an article asset
// binding object.
func ArticleObjectAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"type":      types.StringType,
		"namespace": types.ListType{ElemType: types.StringType},
		"name":      types.StringType,
	}
}

// ArticleTermAttrTypes returns the attribute types of an article term binding
// object.
func ArticleTermAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":   types.StringType,
		"status": types.StringType,
	}
}

// ArticleOwnerAttrTypes returns the attribute types of an article owner
// object.
func ArticleOwnerAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name": types.StringType,
		"type": types.StringType,
	}
}

// ArticleSummaryAttrTypes returns the attribute types of one entry of the
// gravitino_kb_articles data source.
func ArticleSummaryAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":           types.StringType,
		"title":          types.StringType,
		"status":         types.StringType,
		"domains":        types.SetType{ElemType: types.StringType},
		"owner":          types.ObjectType{AttrTypes: ArticleOwnerAttrTypes()},
		"terms":          types.ListType{ElemType: types.ObjectType{AttrTypes: ArticleTermAttrTypes()}},
		"terms_has_more": types.BoolType,
		"audit":          types.ObjectType{AttrTypes: AuditAttrTypes},
	}
}

// ArticleBodyToAPI converts the Terraform body into the API body.
func ArticleBodyToAPI(body *ArticleBodyTFSDK) ArticleBody {
	if body == nil {
		return ArticleBody{}
	}
	return ArticleBody{Format: body.Format.ValueString(), Content: body.Content.ValueString()}
}

// ArticleBodyToTFSDK converts the API body into the Terraform representation.
func ArticleBodyToTFSDK(body ArticleBody) *ArticleBodyTFSDK {
	return &ArticleBodyTFSDK{
		Format:  types.StringValue(body.Format),
		Content: types.StringValue(body.Content),
	}
}

// ArticleBodyFromObject decodes a body object. A null or unknown object yields
// nil.
func ArticleBodyFromObject(ctx context.Context, value types.Object, diags *diag.Diagnostics) *ArticleBodyTFSDK {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var body ArticleBodyTFSDK
	diags.Append(value.As(ctx, &body, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	return &body
}

// ArticleBodyToObject encodes a body object, or a null object when body is nil.
func ArticleBodyToObject(ctx context.Context, body *ArticleBodyTFSDK, diags *diag.Diagnostics) types.Object {
	if body == nil {
		return types.ObjectNull(ArticleBodyAttrTypes())
	}
	object, objectDiags := types.ObjectValueFrom(ctx, ArticleBodyAttrTypes(), body)
	diags.Append(objectDiags...)
	return object
}

// ArticleObjectsToAPI converts Terraform asset bindings into API identifiers.
func ArticleObjectsToAPI(objects []ArticleObjectTFSDK) []ArticleObjectIdentifier {
	result := make([]ArticleObjectIdentifier, 0, len(objects))
	for _, object := range objects {
		result = append(result, ArticleObjectIdentifier{
			Type:      object.Type.ValueString(),
			Namespace: listToStrings(object.Namespace),
			Name:      object.Name.ValueString(),
		})
	}
	return result
}

// ArticleObjectsToTFSDK converts API asset bindings into Terraform
// representations.
func ArticleObjectsToTFSDK(objects []ArticleObjectIdentifier) []ArticleObjectTFSDK {
	result := make([]ArticleObjectTFSDK, 0, len(objects))
	for _, object := range objects {
		result = append(result, ArticleObjectTFSDK{
			Type:      types.StringValue(object.Type),
			Namespace: stringsToList(object.Namespace),
			Name:      types.StringValue(object.Name),
		})
	}
	return result
}

// ArticleObjectKey returns a stable identity for an asset binding, used to
// compare the planned and applied bindings.
func ArticleObjectKey(object ArticleObjectIdentifier) string {
	return strings.Join([]string{
		CanonicalObjectType(object.Type),
		strings.Join(object.Namespace, "\x00"),
		object.Name,
	}, "\x00")
}

// ArticleObjectsFromList decodes a list of asset bindings. Null and unknown
// lists yield no bindings.
func ArticleObjectsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) []ArticleObjectTFSDK {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var objects []ArticleObjectTFSDK
	diags.Append(value.ElementsAs(ctx, &objects, false)...)
	if diags.HasError() {
		return nil
	}
	return objects
}

// ArticleObjectsToList encodes asset bindings as a framework list. A nil slice
// yields a null list.
func ArticleObjectsToList(ctx context.Context, objects []ArticleObjectTFSDK, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: ArticleObjectAttrTypes()}
	if objects == nil {
		return types.ListNull(elementType)
	}
	items := make([]attr.Value, 0, len(objects))
	for _, object := range objects {
		value, objectDiags := types.ObjectValueFrom(ctx, ArticleObjectAttrTypes(), object)
		diags.Append(objectDiags...)
		if diags.HasError() {
			return types.ListNull(elementType)
		}
		items = append(items, value)
	}
	list, listDiags := types.ListValue(elementType, items)
	diags.Append(listDiags...)
	return list
}

// ArticleTermsToTFSDK converts API term bindings into Terraform
// representations.
func ArticleTermsToTFSDK(terms []ArticleTerm) []ArticleTermTFSDK {
	result := make([]ArticleTermTFSDK, 0, len(terms))
	for _, term := range terms {
		result = append(result, ArticleTermTFSDK{
			Name:   types.StringValue(term.Name),
			Status: types.StringValue(term.Status),
		})
	}
	return result
}

// ArticleTermsToList encodes term bindings as a framework list.
func ArticleTermsToList(ctx context.Context, terms []ArticleTermTFSDK, diags *diag.Diagnostics) types.List {
	elementType := types.ObjectType{AttrTypes: ArticleTermAttrTypes()}
	if terms == nil {
		return types.ListNull(elementType)
	}
	items := make([]attr.Value, 0, len(terms))
	for _, term := range terms {
		value, termDiags := types.ObjectValueFrom(ctx, ArticleTermAttrTypes(), term)
		diags.Append(termDiags...)
		if diags.HasError() {
			return types.ListNull(elementType)
		}
		items = append(items, value)
	}
	list, listDiags := types.ListValue(elementType, items)
	diags.Append(listDiags...)
	return list
}

// ArticleTermNames returns the bound term names from an API term list.
func ArticleTermNames(terms []ArticleTerm) []string {
	result := make([]string, 0, len(terms))
	for _, term := range terms {
		result = append(result, term.Name)
	}
	return result
}

// ArticleOwnerToObject encodes an owner, or a null object when owner is nil.
func ArticleOwnerToObject(ctx context.Context, owner *ArticleOwner, diags *diag.Diagnostics) types.Object {
	if owner == nil {
		return types.ObjectNull(ArticleOwnerAttrTypes())
	}
	object, objectDiags := types.ObjectValueFrom(ctx, ArticleOwnerAttrTypes(), ArticleOwnerTFSDK{
		Name: types.StringValue(owner.Name),
		Type: types.StringValue(NormalizeOwnerType(owner.Type)),
	})
	diags.Append(objectDiags...)
	return object
}

// KbArticleResourceTFModel is the Plugin Framework representation of the
// gravitino_kb_article resource.
type KbArticleResourceTFModel struct {
	ID              types.String `tfsdk:"id"`
	Metalake        types.String `tfsdk:"metalake"`
	Name            types.String `tfsdk:"name"`
	Title           types.String `tfsdk:"title"`
	Body            types.Object `tfsdk:"body"`
	Status          types.String `tfsdk:"status"`
	Domains         types.Set    `tfsdk:"domains"`
	Terms           types.Set    `tfsdk:"terms"`
	Objects         types.List   `tfsdk:"objects"`
	Comment         types.String `tfsdk:"comment"`
	Synonyms        types.Set    `tfsdk:"synonyms"`
	SourceReference types.String `tfsdk:"source_reference"`
	Properties      types.Map    `tfsdk:"properties"`
	Owner           types.Object `tfsdk:"owner"`
	Audit           types.Object `tfsdk:"audit"`
	RevisionToken   types.String `tfsdk:"revision_token"`
}

// KbArticleDataSourceTFModel is the Plugin Framework representation of the
// gravitino_kb_article data source.
type KbArticleDataSourceTFModel struct {
	Metalake        types.String `tfsdk:"metalake"`
	Name            types.String `tfsdk:"name"`
	Title           types.String `tfsdk:"title"`
	Body            types.Object `tfsdk:"body"`
	Status          types.String `tfsdk:"status"`
	Domains         types.Set    `tfsdk:"domains"`
	Terms           types.Set    `tfsdk:"terms"`
	Objects         types.List   `tfsdk:"objects"`
	Comment         types.String `tfsdk:"comment"`
	Synonyms        types.Set    `tfsdk:"synonyms"`
	SourceReference types.String `tfsdk:"source_reference"`
	Properties      types.Map    `tfsdk:"properties"`
	Owner           types.Object `tfsdk:"owner"`
	Audit           types.Object `tfsdk:"audit"`
	RevisionToken   types.String `tfsdk:"revision_token"`
}

// KbArticleSummaryTFModel is one entry of the gravitino_kb_articles data
// source.
type KbArticleSummaryTFModel struct {
	Name         types.String `tfsdk:"name"`
	Title        types.String `tfsdk:"title"`
	Status       types.String `tfsdk:"status"`
	Domains      types.Set    `tfsdk:"domains"`
	Owner        types.Object `tfsdk:"owner"`
	Terms        types.List   `tfsdk:"terms"`
	TermsHasMore types.Bool   `tfsdk:"terms_has_more"`
	Audit        types.Object `tfsdk:"audit"`
}

// KbArticlesDataSourceTFModel is the Plugin Framework representation of the
// gravitino_kb_articles data source.
type KbArticlesDataSourceTFModel struct {
	Metalake          types.String `tfsdk:"metalake"`
	Q                 types.String `tfsdk:"q"`
	Domain            types.String `tfsdk:"domain"`
	Status            types.String `tfsdk:"status"`
	Owner             types.String `tfsdk:"owner"`
	Term              types.String `tfsdk:"term"`
	ObjectType        types.String `tfsdk:"object_type"`
	Namespace         types.List   `tfsdk:"namespace"`
	Name              types.String `tfsdk:"name"`
	IncludeDeprecated types.Bool   `tfsdk:"include_deprecated"`
	Limit             types.Int64  `tfsdk:"limit"`
	Offset            types.Int64  `tfsdk:"offset"`
	Articles          types.List   `tfsdk:"articles"`
	HasMore           types.Bool   `tfsdk:"has_more"`
}

// KbArticleTermsDataSourceTFModel is the Plugin Framework representation of the
// gravitino_kb_article_terms data source.
type KbArticleTermsDataSourceTFModel struct {
	Metalake types.String `tfsdk:"metalake"`
	Name     types.String `tfsdk:"name"`
	Limit    types.Int64  `tfsdk:"limit"`
	Offset   types.Int64  `tfsdk:"offset"`
	Terms    types.List   `tfsdk:"terms"`
	HasMore  types.Bool   `tfsdk:"has_more"`
}

// KbArticleObjectsDataSourceTFModel is the Plugin Framework representation of
// the gravitino_kb_article_objects data source.
type KbArticleObjectsDataSourceTFModel struct {
	Metalake types.String `tfsdk:"metalake"`
	Name     types.String `tfsdk:"name"`
	Limit    types.Int64  `tfsdk:"limit"`
	Offset   types.Int64  `tfsdk:"offset"`
	Objects  types.List   `tfsdk:"objects"`
	HasMore  types.Bool   `tfsdk:"has_more"`
}

// stringsToList encodes a Go slice of strings as a framework list. A nil slice
// yields a null list.
func stringsToList(values []string) types.List {
	if values == nil {
		return types.ListNull(types.StringType)
	}
	list, _ := types.ListValueFrom(context.Background(), types.StringType, values)
	return list
}

// listToStrings converts a framework list of strings into a Go slice. A null or
// unknown list yields nil.
func listToStrings(value types.List) []string {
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
