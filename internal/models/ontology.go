package models

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// The ontology API shipped with Gravitino 2.0.0 (ontologies.yaml). Everything
// in this file mirrors that document; the reference is
// https://github.com/apache/gravitino/blob/v2.0.0/docs/open-api/ontologies.yaml.
//
// A definition is a JSON-compatible document the server stores verbatim, so the
// provider models it with the OpenAPI fields and keeps the free-form parts
// (aiContext, annotations and the recursive mapping nodes) as JSON text.

// Ontology concept types (OntologyConcept.type in ontologies.yaml).
const (
	OntologyConceptTypeEntity = "EntityType"
	OntologyConceptTypeValue  = "ValueType"
)

// OntologyConceptTypes holds every OntologyConcept.type value.
var OntologyConceptTypes = []string{OntologyConceptTypeEntity, OntologyConceptTypeValue}

// Ontology relationship multiplicities (OntologyRelationship.multiplicity).
const (
	OntologyMultiplicityManyToOne = "ManyToOne"
	OntologyMultiplicityOneToOne  = "OneToOne"
)

// OntologyMultiplicities holds every OntologyRelationship.multiplicity value.
var OntologyMultiplicities = []string{OntologyMultiplicityManyToOne, OntologyMultiplicityOneToOne}

// Ossie document formats accepted by the import and export endpoints
// (`format` in ontologies.yaml).
const (
	OssieFormatYAML = "yaml"
	OssieFormatJSON = "json"
)

// OssieFormats holds every `format` value.
var OssieFormats = []string{OssieFormatYAML, OssieFormatJSON}

// OntologyDefinition mirrors ontologies.yaml#/components/schemas/OntologyDefinition.
// AIContext is a JSON value (the schema allows a string or an object) and every
// annotations value is free-form JSON, so both travel as raw JSON.
type OntologyDefinition struct {
	AIContext   json.RawMessage            `json:"aiContext,omitempty"`
	Prefixes    map[string]string          `json:"prefixes,omitempty"`
	Requires    []string                   `json:"requires,omitempty"`
	Annotations map[string]json.RawMessage `json:"annotations,omitempty"`
	Ontology    []OntologyConcept          `json:"ontology"`
}

// OntologyConcept mirrors ontologies.yaml#/components/schemas/OntologyConcept.
type OntologyConcept struct {
	Concept       string                     `json:"concept"`
	Type          string                     `json:"type"`
	Description   *string                    `json:"description,omitempty"`
	Extends       []string                   `json:"extends,omitempty"`
	IdentifyBy    []string                   `json:"identifyBy,omitempty"`
	DerivedBy     []string                   `json:"derivedBy,omitempty"`
	Requires      []string                   `json:"requires,omitempty"`
	Relationships []OntologyRelationship     `json:"relationships,omitempty"`
	IRI           *string                    `json:"iri,omitempty"`
	Annotations   map[string]json.RawMessage `json:"annotations,omitempty"`
}

// OntologyRelationship mirrors
// ontologies.yaml#/components/schemas/OntologyRelationship.
type OntologyRelationship struct {
	Name         string                     `json:"name"`
	Roles        []OntologyRole             `json:"roles,omitempty"`
	Multiplicity *string                    `json:"multiplicity,omitempty"`
	Description  *string                    `json:"description,omitempty"`
	Verbalizes   []string                   `json:"verbalizes"`
	DerivedBy    []string                   `json:"derivedBy,omitempty"`
	Requires     []string                   `json:"requires,omitempty"`
	IRI          *string                    `json:"iri,omitempty"`
	Annotations  map[string]json.RawMessage `json:"annotations,omitempty"`
}

// OntologyRole mirrors ontologies.yaml#/components/schemas/OntologyRole. Name is
// optional: a role may name a concept only.
type OntologyRole struct {
	Concept     string                     `json:"concept"`
	Name        *string                    `json:"name,omitempty"`
	Annotations map[string]json.RawMessage `json:"annotations,omitempty"`
}

// OntologyMappingDefinition mirrors
// ontologies.yaml#/components/schemas/OntologyMappingDefinition.
type OntologyMappingDefinition struct {
	ConceptMappings       []OntologyConceptMapping   `json:"conceptMappings"`
	NonportableExtensions []OntologyMappingExtension `json:"nonportableExtensions,omitempty"`
}

// OntologyConceptMapping mirrors
// ontologies.yaml#/components/schemas/OntologyConceptMapping.
type OntologyConceptMapping struct {
	Concept        string                  `json:"concept"`
	ObjectMappings []OntologyObjectMapping `json:"objectMappings,omitempty"`
	LinkMappings   []OntologyLinkMapping   `json:"linkMappings,omitempty"`
}

// OntologyObjectMapping mirrors
// ontologies.yaml#/components/schemas/OntologyObjectMapping.
type OntologyObjectMapping struct {
	Concept          string                    `json:"concept,omitempty"`
	Expression       *string                   `json:"expression,omitempty"`
	ReferentMappings []OntologyReferentMapping `json:"referentMappings,omitempty"`
}

// OntologyReferentMapping mirrors
// ontologies.yaml#/components/schemas/OntologyReferentMapping. The schema nests
// referentMappings inside itself, so the Terraform surface carries the recursive
// part as JSON text; see OntologyReferentMappingFromJSON.
type OntologyReferentMapping struct {
	Relationship     string                    `json:"relationship"`
	Expression       *string                   `json:"expression,omitempty"`
	ReferentMappings []OntologyReferentMapping `json:"referentMappings,omitempty"`
}

// OntologyLinkMapping mirrors
// ontologies.yaml#/components/schemas/OntologyLinkMapping. Children is recursive
// and therefore JSON text on the Terraform surface.
type OntologyLinkMapping struct {
	ObjectMapping OntologyObjectMapping `json:"objectMapping"`
	Relationship  *string               `json:"relationship,omitempty"`
	Children      []OntologyLinkMapping `json:"children,omitempty"`
}

// OntologyMappingExtension mirrors
// ontologies.yaml#/components/schemas/OntologyMappingExtension. Data is
// free-form JSON, carried as JSON text per value.
type OntologyMappingExtension struct {
	VendorName string                     `json:"vendorName"`
	Data       map[string]json.RawMessage `json:"data"`
}

// OntologyCreateRequest mirrors
// ontologies.yaml#/components/schemas/OntologyCreateRequest.
type OntologyCreateRequest struct {
	Name       string             `json:"name"`
	Comment    *string            `json:"comment,omitempty"`
	Definition OntologyDefinition `json:"definition"`
	Properties map[string]string  `json:"properties,omitempty"`
}

// Ontology mirrors ontologies.yaml#/components/schemas/OntologyDTO.
type Ontology struct {
	Name       string             `json:"name"`
	Comment    *string            `json:"comment"`
	Definition OntologyDefinition `json:"definition"`
	Properties map[string]string  `json:"properties"`
	Audit      *Audit             `json:"audit,omitempty"`
}

// OntologyResponse mirrors ontologies.yaml#/components/schemas/OntologyResponse.
type OntologyResponse struct {
	Code     int      `json:"code"`
	Ontology Ontology `json:"ontology"`
}

// OntologyNamesResponse is NameListResponse for the ontology collection.
type OntologyNamesResponse struct {
	Code  int      `json:"code"`
	Names []string `json:"names"`
}

// OntologyMappingCreateRequest mirrors
// ontologies.yaml#/components/schemas/OntologyMappingCreateRequest.
type OntologyMappingCreateRequest struct {
	Name       string                    `json:"name"`
	Comment    *string                   `json:"comment,omitempty"`
	Definition OntologyMappingDefinition `json:"definition"`
	Properties map[string]string         `json:"properties,omitempty"`
	Ontology   string                    `json:"ontology"`
}

// OntologyMapping mirrors ontologies.yaml#/components/schemas/OntologyMappingDTO.
type OntologyMapping struct {
	Name       string                    `json:"name"`
	Comment    *string                   `json:"comment"`
	Definition OntologyMappingDefinition `json:"definition"`
	Properties map[string]string         `json:"properties"`
	Ontology   string                    `json:"ontology"`
	Audit      *Audit                    `json:"audit,omitempty"`
}

// OntologyMappingResponse mirrors
// ontologies.yaml#/components/schemas/OntologyMappingResponse.
type OntologyMappingResponse struct {
	Code            int             `json:"code"`
	OntologyMapping OntologyMapping `json:"ontologyMapping"`
}

// OntologyUpdatesRequest mirrors
// ontologies.yaml#/components/schemas/OntologyUpdatesRequest.
type OntologyUpdatesRequest struct {
	Updates []interface{} `json:"updates"`
}

// OntologyMappingUpdatesRequest mirrors
// ontologies.yaml#/components/schemas/OntologyMappingUpdatesRequest.
type OntologyMappingUpdatesRequest struct {
	Updates []interface{} `json:"updates"`
}

// newOntologyUpdate builds one entry of the polymorphic updates array.
func newOntologyUpdate(updateType string, extra map[string]interface{}) interface{} {
	update := make(map[string]interface{}, len(extra)+1)
	update["@type"] = updateType
	for key, value := range extra {
		update[key] = value
	}
	return update
}

// NewRenameOntologyRequest builds the rename operation.
func NewRenameOntologyRequest(newName string) interface{} {
	return newOntologyUpdate("rename", map[string]interface{}{"newName": newName})
}

// NewUpdateOntologyCommentRequest builds the updateComment operation. A nil
// comment is sent as an explicit JSON null, which clears it.
func NewUpdateOntologyCommentRequest(comment *string) interface{} {
	return newOntologyUpdate("updateComment", map[string]interface{}{"newComment": comment})
}

// NewSetOntologyPropertyRequest builds the setProperty operation.
func NewSetOntologyPropertyRequest(property, value string) interface{} {
	return newOntologyUpdate("setProperty", map[string]interface{}{"property": property, "value": value})
}

// NewRemoveOntologyPropertyRequest builds the removeProperty operation.
func NewRemoveOntologyPropertyRequest(property string) interface{} {
	return newOntologyUpdate("removeProperty", map[string]interface{}{"property": property})
}

// NewReplaceOntologyDefinitionRequest builds the replaceDefinition operation.
func NewReplaceOntologyDefinitionRequest(definition OntologyDefinition) interface{} {
	return newOntologyUpdate("replaceDefinition", map[string]interface{}{"definition": definition})
}

// NewRenameOntologyMappingRequest builds the rename operation of a mapping.
func NewRenameOntologyMappingRequest(newName string) interface{} {
	return newOntologyUpdate("rename", map[string]interface{}{"newName": newName})
}

// NewUpdateOntologyMappingCommentRequest builds the updateComment operation of a
// mapping.
func NewUpdateOntologyMappingCommentRequest(comment *string) interface{} {
	return newOntologyUpdate("updateComment", map[string]interface{}{"newComment": comment})
}

// NewSetOntologyMappingPropertyRequest builds the setProperty operation of a
// mapping.
func NewSetOntologyMappingPropertyRequest(property, value string) interface{} {
	return newOntologyUpdate("setProperty", map[string]interface{}{"property": property, "value": value})
}

// NewRemoveOntologyMappingPropertyRequest builds the removeProperty operation of
// a mapping.
func NewRemoveOntologyMappingPropertyRequest(property string) interface{} {
	return newOntologyUpdate("removeProperty", map[string]interface{}{"property": property})
}

// NewReplaceOntologyMappingDefinitionRequest builds the replaceDefinition
// operation of a mapping.
func NewReplaceOntologyMappingDefinitionRequest(definition OntologyMappingDefinition) interface{} {
	return newOntologyUpdate("replaceDefinition", map[string]interface{}{"definition": definition})
}

// OntologyRoleAttrTypes describes the `roles` element of a relationship.
func OntologyRoleAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"concept":     types.StringType,
		"name":        types.StringType,
		"annotations": types.MapType{ElemType: jsontypes.NormalizedType{}},
	}
}

// OntologyRelationshipAttrTypes describes the `relationships` element of a
// concept.
func OntologyRelationshipAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":         types.StringType,
		"roles":        types.ListType{ElemType: types.ObjectType{AttrTypes: OntologyRoleAttrTypes()}},
		"multiplicity": types.StringType,
		"description":  types.StringType,
		"verbalizes":   types.ListType{ElemType: types.StringType},
		"derived_by":   types.ListType{ElemType: types.StringType},
		"requires":     types.ListType{ElemType: types.StringType},
		"iri":          types.StringType,
		"annotations":  types.MapType{ElemType: jsontypes.NormalizedType{}},
	}
}

// OntologyConceptAttrTypes describes the `ontology` element of a definition.
func OntologyConceptAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"concept":       types.StringType,
		"type":          types.StringType,
		"description":   types.StringType,
		"extends":       types.ListType{ElemType: types.StringType},
		"identify_by":   types.ListType{ElemType: types.StringType},
		"derived_by":    types.ListType{ElemType: types.StringType},
		"requires":      types.ListType{ElemType: types.StringType},
		"relationships": types.ListType{ElemType: types.ObjectType{AttrTypes: OntologyRelationshipAttrTypes()}},
		"iri":           types.StringType,
		"annotations":   types.MapType{ElemType: jsontypes.NormalizedType{}},
	}
}

// OntologyDefinitionAttrTypes describes the `definition` block of an ontology.
func OntologyDefinitionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"ai_context":  jsontypes.NormalizedType{},
		"prefixes":    types.MapType{ElemType: types.StringType},
		"requires":    types.ListType{ElemType: types.StringType},
		"annotations": types.MapType{ElemType: jsontypes.NormalizedType{}},
		"ontology":    types.ListType{ElemType: types.ObjectType{AttrTypes: OntologyConceptAttrTypes()}},
	}
}

// OntologyObjectMappingAttrTypes describes an object mapping. The recursive
// `referent_mappings` subtree is JSON text.
func OntologyObjectMappingAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"concept":           types.StringType,
		"expression":        types.StringType,
		"referent_mappings": jsontypes.NormalizedType{},
	}
}

// OntologyLinkMappingAttrTypes describes a link mapping. The recursive
// `children` subtree is JSON text.
func OntologyLinkMappingAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"object_mapping": types.ObjectType{AttrTypes: OntologyObjectMappingAttrTypes()},
		"relationship":   types.StringType,
		"children":       jsontypes.NormalizedType{},
	}
}

// OntologyConceptMappingAttrTypes describes a concept mapping.
func OntologyConceptMappingAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"concept":         types.StringType,
		"object_mappings": types.ListType{ElemType: types.ObjectType{AttrTypes: OntologyObjectMappingAttrTypes()}},
		"link_mappings":   types.ListType{ElemType: types.ObjectType{AttrTypes: OntologyLinkMappingAttrTypes()}},
	}
}

// OntologyMappingExtensionAttrTypes describes a non-portable extension.
func OntologyMappingExtensionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"vendor_name": types.StringType,
		"data":        types.MapType{ElemType: jsontypes.NormalizedType{}},
	}
}

// OntologyMappingDefinitionAttrTypes describes the `definition` block of a
// mapping.
func OntologyMappingDefinitionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"concept_mappings":       types.ListType{ElemType: types.ObjectType{AttrTypes: OntologyConceptMappingAttrTypes()}},
		"nonportable_extensions": types.ListType{ElemType: types.ObjectType{AttrTypes: OntologyMappingExtensionAttrTypes()}},
	}
}

// OntologyRoleTFSDK is the Terraform model of one relationship role.
type OntologyRoleTFSDK struct {
	Concept     types.String `tfsdk:"concept"`
	Name        types.String `tfsdk:"name"`
	Annotations types.Map    `tfsdk:"annotations"`
}

// OntologyRelationshipTFSDK is the Terraform model of one relationship.
type OntologyRelationshipTFSDK struct {
	Name         types.String `tfsdk:"name"`
	Roles        types.List   `tfsdk:"roles"`
	Multiplicity types.String `tfsdk:"multiplicity"`
	Description  types.String `tfsdk:"description"`
	Verbalizes   types.List   `tfsdk:"verbalizes"`
	DerivedBy    types.List   `tfsdk:"derived_by"`
	Requires     types.List   `tfsdk:"requires"`
	IRI          types.String `tfsdk:"iri"`
	Annotations  types.Map    `tfsdk:"annotations"`
}

// OntologyConceptTFSDK is the Terraform model of one concept.
type OntologyConceptTFSDK struct {
	Concept       types.String `tfsdk:"concept"`
	Type          types.String `tfsdk:"type"`
	Description   types.String `tfsdk:"description"`
	Extends       types.List   `tfsdk:"extends"`
	IdentifyBy    types.List   `tfsdk:"identify_by"`
	DerivedBy     types.List   `tfsdk:"derived_by"`
	Requires      types.List   `tfsdk:"requires"`
	Relationships types.List   `tfsdk:"relationships"`
	IRI           types.String `tfsdk:"iri"`
	Annotations   types.Map    `tfsdk:"annotations"`
}

// OntologyDefinitionTFSDK is the Terraform model of an ontology definition.
type OntologyDefinitionTFSDK struct {
	AIContext   jsontypes.Normalized `tfsdk:"ai_context"`
	Prefixes    types.Map            `tfsdk:"prefixes"`
	Requires    types.List           `tfsdk:"requires"`
	Annotations types.Map            `tfsdk:"annotations"`
	Ontology    types.List           `tfsdk:"ontology"`
}

// OntologyObjectMappingTFSDK is the Terraform model of an object mapping.
type OntologyObjectMappingTFSDK struct {
	Concept          types.String         `tfsdk:"concept"`
	Expression       types.String         `tfsdk:"expression"`
	ReferentMappings jsontypes.Normalized `tfsdk:"referent_mappings"`
}

// OntologyLinkMappingTFSDK is the Terraform model of a link mapping.
type OntologyLinkMappingTFSDK struct {
	ObjectMapping types.Object         `tfsdk:"object_mapping"`
	Relationship  types.String         `tfsdk:"relationship"`
	Children      jsontypes.Normalized `tfsdk:"children"`
}

// OntologyConceptMappingTFSDK is the Terraform model of a concept mapping.
type OntologyConceptMappingTFSDK struct {
	Concept        types.String `tfsdk:"concept"`
	ObjectMappings types.List   `tfsdk:"object_mappings"`
	LinkMappings   types.List   `tfsdk:"link_mappings"`
}

// OntologyMappingExtensionTFSDK is the Terraform model of a non-portable
// extension.
type OntologyMappingExtensionTFSDK struct {
	VendorName types.String `tfsdk:"vendor_name"`
	Data       types.Map    `tfsdk:"data"`
}

// OntologyMappingDefinitionTFSDK is the Terraform model of a mapping
// definition.
type OntologyMappingDefinitionTFSDK struct {
	ConceptMappings       types.List `tfsdk:"concept_mappings"`
	NonportableExtensions types.List `tfsdk:"nonportable_extensions"`
}

// OntologyReferentMappingsFromJSON decodes the JSON text of a recursive
// referent-mappings subtree.
func OntologyReferentMappingsFromJSON(text string) ([]OntologyReferentMapping, error) {
	if text == "" {
		return nil, nil
	}
	var result []OntologyReferentMapping
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		return nil, err
	}
	return result, nil
}

// OntologyReferentMappingsToJSON encodes a recursive referent-mappings subtree.
func OntologyReferentMappingsToJSON(mappings []OntologyReferentMapping) (string, error) {
	if len(mappings) == 0 {
		return "", nil
	}
	encoded, err := json.Marshal(mappings)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// OntologyLinkMappingsFromJSON decodes the JSON text of a recursive
// link-mapping children subtree.
func OntologyLinkMappingsFromJSON(text string) ([]OntologyLinkMapping, error) {
	if text == "" {
		return nil, nil
	}
	var result []OntologyLinkMapping
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		return nil, err
	}
	return result, nil
}

// OntologyLinkMappingsToJSON encodes a recursive link-mapping children subtree.
func OntologyLinkMappingsToJSON(mappings []OntologyLinkMapping) (string, error) {
	if len(mappings) == 0 {
		return "", nil
	}
	encoded, err := json.Marshal(mappings)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// ontologyAnnotationsFromTF converts a Terraform annotations map into the raw
// JSON values the definition carries.
func ontologyAnnotationsFromTF(value types.Map) map[string]json.RawMessage {
	if value.IsNull() || value.IsUnknown() || len(value.Elements()) == 0 {
		return nil
	}
	result := make(map[string]json.RawMessage, len(value.Elements()))
	for key, element := range value.Elements() {
		text, ok := element.(interface{ ValueString() string })
		if !ok {
			continue
		}
		result[key] = json.RawMessage(text.ValueString())
	}
	return result
}

// ontologyAnnotationsToTF converts the raw JSON annotation values of a
// definition into the normalized JSON strings Terraform stores. An absent or
// empty map becomes null, matching the API which omits empty maps.
func ontologyAnnotationsToTF(annotations map[string]json.RawMessage) types.Map {
	if len(annotations) == 0 {
		return types.MapNull(jsontypes.NormalizedType{})
	}
	elements := make(map[string]attr.Value, len(annotations))
	for key, value := range annotations {
		elements[key] = jsontypes.NewNormalizedValue(string(value))
	}
	return types.MapValueMust(jsontypes.NormalizedType{}, elements)
}

// ontologyJSONTextToTF converts a raw JSON value into the normalized JSON text
// Terraform stores.
func ontologyJSONTextToTF(value json.RawMessage) jsontypes.Normalized {
	if len(value) == 0 {
		return jsontypes.NewNormalizedNull()
	}
	return jsontypes.NewNormalizedValue(string(value))
}

// optionalStringPointer turns an optional Terraform string into the nullable
// pointer the definition uses.
func optionalStringPointer(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	v := value.ValueString()
	return &v
}

// requiredStrings converts a required Terraform string list into a Go slice,
// keeping an empty slice distinct from null so the JSON document carries an
// explicit empty array.
func requiredStrings(value types.List) []string {
	values := listToStrings(value)
	if values == nil {
		return []string{}
	}
	return values
}

// optionalStrings converts a Terraform string list into a Go slice, mapping an
// empty list to nil so it is omitted from the JSON document.
func optionalStrings(value types.List) []string {
	values := listToStrings(value)
	if len(values) == 0 {
		return nil
	}
	return values
}

// ontologyRoleFromTFSDK converts one Terraform role.
func ontologyRoleFromTFSDK(item OntologyRoleTFSDK) OntologyRole {
	return OntologyRole{
		Concept:     item.Concept.ValueString(),
		Name:        optionalStringPointer(item.Name),
		Annotations: ontologyAnnotationsFromTF(item.Annotations),
	}
}

// ontologyRoleToTFSDK converts one wire role.
func ontologyRoleToTFSDK(role OntologyRole) OntologyRoleTFSDK {
	return OntologyRoleTFSDK{
		Concept:     types.StringValue(role.Concept),
		Name:        stringToTF(role.Name),
		Annotations: ontologyAnnotationsToTF(role.Annotations),
	}
}

// OntologyRolesFromList converts the Terraform `roles` list.
func OntologyRolesFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) []OntologyRole {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([]OntologyRole, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		obj, ok := element.(types.Object)
		if !ok {
			continue
		}
		var item OntologyRoleTFSDK
		diags.Append(obj.As(ctx, &item, basetypes.ObjectAsOptions{})...)
		if diags.HasError() {
			return nil
		}
		result = append(result, ontologyRoleFromTFSDK(item))
	}
	return result
}

// OntologyRolesToList converts wire roles into the Terraform `roles` list.
func OntologyRolesToList(ctx context.Context, roles []OntologyRole, diags *diag.Diagnostics) types.List {
	if len(roles) == 0 {
		return types.ListNull(types.ObjectType{AttrTypes: OntologyRoleAttrTypes()})
	}
	items := make([]OntologyRoleTFSDK, 0, len(roles))
	for _, role := range roles {
		items = append(items, ontologyRoleToTFSDK(role))
	}
	list, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: OntologyRoleAttrTypes()}, items)
	diags.Append(d...)
	return list
}

// ontologyRelationshipFromTFSDK converts one Terraform relationship.
func ontologyRelationshipFromTFSDK(ctx context.Context, obj types.Object, diags *diag.Diagnostics) *OntologyRelationship {
	var item OntologyRelationshipTFSDK
	diags.Append(obj.As(ctx, &item, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	return &OntologyRelationship{
		Name:         item.Name.ValueString(),
		Roles:        OntologyRolesFromList(ctx, item.Roles, diags),
		Multiplicity: optionalStringPointer(item.Multiplicity),
		Description:  optionalStringPointer(item.Description),
		Verbalizes:   requiredStrings(item.Verbalizes),
		DerivedBy:    optionalStrings(item.DerivedBy),
		Requires:     optionalStrings(item.Requires),
		IRI:          optionalStringPointer(item.IRI),
		Annotations:  ontologyAnnotationsFromTF(item.Annotations),
	}
}

// OntologyRelationshipsFromList converts the Terraform `relationships` list.
func OntologyRelationshipsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) []OntologyRelationship {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([]OntologyRelationship, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		obj, ok := element.(types.Object)
		if !ok {
			continue
		}
		relationship := ontologyRelationshipFromTFSDK(ctx, obj, diags)
		if relationship == nil || diags.HasError() {
			return nil
		}
		result = append(result, *relationship)
	}
	return result
}

// ontologyRelationshipToTFSDK converts one wire relationship.
func ontologyRelationshipToTFSDK(ctx context.Context, relationship OntologyRelationship, diags *diag.Diagnostics) OntologyRelationshipTFSDK {
	return OntologyRelationshipTFSDK{
		Name:         types.StringValue(relationship.Name),
		Roles:        OntologyRolesToList(ctx, relationship.Roles, diags),
		Multiplicity: stringToTF(relationship.Multiplicity),
		Description:  stringToTF(relationship.Description),
		Verbalizes:   stringsToList(relationship.Verbalizes),
		DerivedBy:    stringsToList(relationship.DerivedBy),
		Requires:     stringsToList(relationship.Requires),
		IRI:          stringToTF(relationship.IRI),
		Annotations:  ontologyAnnotationsToTF(relationship.Annotations),
	}
}

// OntologyRelationshipsToList converts wire relationships into the Terraform
// list.
func OntologyRelationshipsToList(ctx context.Context, relationships []OntologyRelationship, diags *diag.Diagnostics) types.List {
	if len(relationships) == 0 {
		return types.ListNull(types.ObjectType{AttrTypes: OntologyRelationshipAttrTypes()})
	}
	items := make([]OntologyRelationshipTFSDK, 0, len(relationships))
	for _, relationship := range relationships {
		items = append(items, ontologyRelationshipToTFSDK(ctx, relationship, diags))
	}
	list, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: OntologyRelationshipAttrTypes()}, items)
	diags.Append(d...)
	return list
}

// ontologyConceptFromTFSDK converts one Terraform concept.
func ontologyConceptFromTFSDK(ctx context.Context, obj types.Object, diags *diag.Diagnostics) *OntologyConcept {
	var item OntologyConceptTFSDK
	diags.Append(obj.As(ctx, &item, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	return &OntologyConcept{
		Concept:       item.Concept.ValueString(),
		Type:          item.Type.ValueString(),
		Description:   optionalStringPointer(item.Description),
		Extends:       optionalStrings(item.Extends),
		IdentifyBy:    optionalStrings(item.IdentifyBy),
		DerivedBy:     optionalStrings(item.DerivedBy),
		Requires:      optionalStrings(item.Requires),
		Relationships: OntologyRelationshipsFromList(ctx, item.Relationships, diags),
		IRI:           optionalStringPointer(item.IRI),
		Annotations:   ontologyAnnotationsFromTF(item.Annotations),
	}
}

// OntologyConceptsFromList converts the Terraform `ontology` list.
func OntologyConceptsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) []OntologyConcept {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([]OntologyConcept, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		obj, ok := element.(types.Object)
		if !ok {
			continue
		}
		concept := ontologyConceptFromTFSDK(ctx, obj, diags)
		if concept == nil || diags.HasError() {
			return nil
		}
		result = append(result, *concept)
	}
	return result
}

// ontologyConceptToTFSDK converts one wire concept.
func ontologyConceptToTFSDK(ctx context.Context, concept OntologyConcept, diags *diag.Diagnostics) OntologyConceptTFSDK {
	return OntologyConceptTFSDK{
		Concept:       types.StringValue(concept.Concept),
		Type:          types.StringValue(concept.Type),
		Description:   stringToTF(concept.Description),
		Extends:       stringsToList(concept.Extends),
		IdentifyBy:    stringsToList(concept.IdentifyBy),
		DerivedBy:     stringsToList(concept.DerivedBy),
		Requires:      stringsToList(concept.Requires),
		Relationships: OntologyRelationshipsToList(ctx, concept.Relationships, diags),
		IRI:           stringToTF(concept.IRI),
		Annotations:   ontologyAnnotationsToTF(concept.Annotations),
	}
}

// OntologyConceptsToList converts wire concepts into the Terraform list.
func OntologyConceptsToList(ctx context.Context, concepts []OntologyConcept, diags *diag.Diagnostics) types.List {
	if len(concepts) == 0 {
		return types.ListNull(types.ObjectType{AttrTypes: OntologyConceptAttrTypes()})
	}
	items := make([]OntologyConceptTFSDK, 0, len(concepts))
	for _, concept := range concepts {
		items = append(items, ontologyConceptToTFSDK(ctx, concept, diags))
	}
	list, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: OntologyConceptAttrTypes()}, items)
	diags.Append(d...)
	return list
}

// OntologyDefinitionFromObject converts the Terraform `definition` object into
// the wire definition. A null or unknown object yields nil.
func OntologyDefinitionFromObject(ctx context.Context, value types.Object, diags *diag.Diagnostics) *OntologyDefinition {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var item OntologyDefinitionTFSDK
	diags.Append(value.As(ctx, &item, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}

	definition := &OntologyDefinition{
		Prefixes:    stringMapOrNil(ctx, item.Prefixes, diags),
		Requires:    optionalStrings(item.Requires),
		Annotations: ontologyAnnotationsFromTF(item.Annotations),
		Ontology:    OntologyConceptsFromList(ctx, item.Ontology, diags),
	}
	if diags.HasError() {
		return nil
	}
	if !item.AIContext.IsNull() && !item.AIContext.IsUnknown() {
		definition.AIContext = json.RawMessage(item.AIContext.ValueString())
	}
	return definition
}

// OntologyDefinitionToObject converts a wire definition into the Terraform
// `definition` object.
func OntologyDefinitionToObject(ctx context.Context, definition *OntologyDefinition, diags *diag.Diagnostics) types.Object {
	if definition == nil {
		return types.ObjectNull(OntologyDefinitionAttrTypes())
	}
	item := OntologyDefinitionTFSDK{
		AIContext:   ontologyJSONTextToTF(definition.AIContext),
		Prefixes:    stringsMapToTF(definition.Prefixes),
		Requires:    stringsToList(definition.Requires),
		Annotations: ontologyAnnotationsToTF(definition.Annotations),
		Ontology:    OntologyConceptsToList(ctx, definition.Ontology, diags),
	}
	obj, d := types.ObjectValueFrom(ctx, OntologyDefinitionAttrTypes(), item)
	diags.Append(d...)
	return obj
}

// ontologyObjectMappingFromTFSDK converts one Terraform object mapping.
func ontologyObjectMappingFromTFSDK(ctx context.Context, obj types.Object, diags *diag.Diagnostics) *OntologyObjectMapping {
	var item OntologyObjectMappingTFSDK
	diags.Append(obj.As(ctx, &item, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	referentMappings, err := OntologyReferentMappingsFromJSON(jsonValue(item.ReferentMappings))
	if err != nil {
		diags.AddError("Invalid referent_mappings JSON", err.Error())
		return nil
	}
	mapping := &OntologyObjectMapping{
		Concept:          stringValue(item.Concept),
		Expression:       optionalStringPointer(item.Expression),
		ReferentMappings: referentMappings,
	}
	if mapping.Expression == nil && len(mapping.ReferentMappings) == 0 {
		diags.AddError("Incomplete object mapping",
			"An object mapping needs an expression or referent_mappings.")
		return nil
	}
	return mapping
}

// OntologyObjectMappingsFromList converts the Terraform `object_mappings` list.
func OntologyObjectMappingsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) []OntologyObjectMapping {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([]OntologyObjectMapping, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		obj, ok := element.(types.Object)
		if !ok {
			continue
		}
		mapping := ontologyObjectMappingFromTFSDK(ctx, obj, diags)
		if mapping == nil || diags.HasError() {
			return nil
		}
		result = append(result, *mapping)
	}
	return result
}

// ontologyObjectMappingToTFSDK converts one wire object mapping.
func ontologyObjectMappingToTFSDK(mapping OntologyObjectMapping, diags *diag.Diagnostics) OntologyObjectMappingTFSDK {
	referentMappings, err := OntologyReferentMappingsToJSON(mapping.ReferentMappings)
	if err != nil {
		diags.AddError("Failed to encode referent mappings", err.Error())
		return OntologyObjectMappingTFSDK{}
	}
	return OntologyObjectMappingTFSDK{
		Concept:          stringToTF(stringOrNil(mapping.Concept)),
		Expression:       stringToTF(mapping.Expression),
		ReferentMappings: ontologyJSONTextToTF(json.RawMessage(referentMappings)),
	}
}

// OntologyObjectMappingsToList converts wire object mappings into the Terraform
// list.
func OntologyObjectMappingsToList(ctx context.Context, mappings []OntologyObjectMapping, diags *diag.Diagnostics) types.List {
	if len(mappings) == 0 {
		return types.ListNull(types.ObjectType{AttrTypes: OntologyObjectMappingAttrTypes()})
	}
	items := make([]OntologyObjectMappingTFSDK, 0, len(mappings))
	for _, mapping := range mappings {
		items = append(items, ontologyObjectMappingToTFSDK(mapping, diags))
	}
	list, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: OntologyObjectMappingAttrTypes()}, items)
	diags.Append(d...)
	return list
}

// ontologyLinkMappingFromTFSDK converts one Terraform link mapping.
func ontologyLinkMappingFromTFSDK(ctx context.Context, obj types.Object, diags *diag.Diagnostics) *OntologyLinkMapping {
	var item OntologyLinkMappingTFSDK
	diags.Append(obj.As(ctx, &item, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	objectMapping := ontologyObjectMappingFromTFSDK(ctx, item.ObjectMapping, diags)
	if objectMapping == nil || diags.HasError() {
		return nil
	}
	children, err := OntologyLinkMappingsFromJSON(jsonValue(item.Children))
	if err != nil {
		diags.AddError("Invalid children JSON", err.Error())
		return nil
	}
	return &OntologyLinkMapping{
		ObjectMapping: *objectMapping,
		Relationship:  optionalStringPointer(item.Relationship),
		Children:      children,
	}
}

// OntologyLinkMappingsFromList converts the Terraform `link_mappings` list.
func OntologyLinkMappingsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) []OntologyLinkMapping {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([]OntologyLinkMapping, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		obj, ok := element.(types.Object)
		if !ok {
			continue
		}
		mapping := ontologyLinkMappingFromTFSDK(ctx, obj, diags)
		if mapping == nil || diags.HasError() {
			return nil
		}
		result = append(result, *mapping)
	}
	return result
}

// ontologyLinkMappingToTFSDK converts one wire link mapping.
func ontologyLinkMappingToTFSDK(ctx context.Context, mapping OntologyLinkMapping, diags *diag.Diagnostics) OntologyLinkMappingTFSDK {
	objectMapping := ontologyObjectMappingToTFSDK(mapping.ObjectMapping, diags)
	obj, d := types.ObjectValueFrom(ctx, OntologyObjectMappingAttrTypes(), objectMapping)
	diags.Append(d...)
	if diags.HasError() {
		return OntologyLinkMappingTFSDK{}
	}
	children, err := OntologyLinkMappingsToJSON(mapping.Children)
	if err != nil {
		diags.AddError("Failed to encode link mapping children", err.Error())
		return OntologyLinkMappingTFSDK{}
	}
	return OntologyLinkMappingTFSDK{
		ObjectMapping: obj,
		Relationship:  stringToTF(mapping.Relationship),
		Children:      ontologyJSONTextToTF(json.RawMessage(children)),
	}
}

// OntologyLinkMappingsToList converts wire link mappings into the Terraform
// list.
func OntologyLinkMappingsToList(ctx context.Context, mappings []OntologyLinkMapping, diags *diag.Diagnostics) types.List {
	if len(mappings) == 0 {
		return types.ListNull(types.ObjectType{AttrTypes: OntologyLinkMappingAttrTypes()})
	}
	items := make([]OntologyLinkMappingTFSDK, 0, len(mappings))
	for _, mapping := range mappings {
		items = append(items, ontologyLinkMappingToTFSDK(ctx, mapping, diags))
	}
	list, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: OntologyLinkMappingAttrTypes()}, items)
	diags.Append(d...)
	return list
}

// ontologyConceptMappingFromTFSDK converts one Terraform concept mapping.
func ontologyConceptMappingFromTFSDK(ctx context.Context, obj types.Object, diags *diag.Diagnostics) *OntologyConceptMapping {
	var item OntologyConceptMappingTFSDK
	diags.Append(obj.As(ctx, &item, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	mapping := &OntologyConceptMapping{
		Concept:        item.Concept.ValueString(),
		ObjectMappings: OntologyObjectMappingsFromList(ctx, item.ObjectMappings, diags),
		LinkMappings:   OntologyLinkMappingsFromList(ctx, item.LinkMappings, diags),
	}
	if diags.HasError() {
		return nil
	}
	if len(mapping.ObjectMappings) == 0 && len(mapping.LinkMappings) == 0 {
		diags.AddError("Incomplete concept mapping",
			"A concept mapping needs object_mappings or link_mappings.")
		return nil
	}
	return mapping
}

// OntologyConceptMappingsFromList converts the Terraform `concept_mappings`
// list.
func OntologyConceptMappingsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) []OntologyConceptMapping {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([]OntologyConceptMapping, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		obj, ok := element.(types.Object)
		if !ok {
			continue
		}
		mapping := ontologyConceptMappingFromTFSDK(ctx, obj, diags)
		if mapping == nil || diags.HasError() {
			return nil
		}
		result = append(result, *mapping)
	}
	return result
}

// ontologyConceptMappingToTFSDK converts one wire concept mapping.
func ontologyConceptMappingToTFSDK(ctx context.Context, mapping OntologyConceptMapping, diags *diag.Diagnostics) OntologyConceptMappingTFSDK {
	return OntologyConceptMappingTFSDK{
		Concept:        types.StringValue(mapping.Concept),
		ObjectMappings: OntologyObjectMappingsToList(ctx, mapping.ObjectMappings, diags),
		LinkMappings:   OntologyLinkMappingsToList(ctx, mapping.LinkMappings, diags),
	}
}

// OntologyConceptMappingsToList converts wire concept mappings into the
// Terraform list.
func OntologyConceptMappingsToList(ctx context.Context, mappings []OntologyConceptMapping, diags *diag.Diagnostics) types.List {
	if len(mappings) == 0 {
		return types.ListNull(types.ObjectType{AttrTypes: OntologyConceptMappingAttrTypes()})
	}
	items := make([]OntologyConceptMappingTFSDK, 0, len(mappings))
	for _, mapping := range mappings {
		items = append(items, ontologyConceptMappingToTFSDK(ctx, mapping, diags))
	}
	list, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: OntologyConceptMappingAttrTypes()}, items)
	diags.Append(d...)
	return list
}

// ontologyMappingExtensionFromTFSDK converts one Terraform non-portable
// extension.
func ontologyMappingExtensionFromTFSDK(ctx context.Context, obj types.Object, diags *diag.Diagnostics) *OntologyMappingExtension {
	var item OntologyMappingExtensionTFSDK
	diags.Append(obj.As(ctx, &item, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	data := ontologyAnnotationsFromTF(item.Data)
	if data == nil {
		data = map[string]json.RawMessage{}
	}
	return &OntologyMappingExtension{
		VendorName: item.VendorName.ValueString(),
		Data:       data,
	}
}

// OntologyMappingExtensionsFromList converts the Terraform
// `nonportable_extensions` list.
func OntologyMappingExtensionsFromList(ctx context.Context, value types.List, diags *diag.Diagnostics) []OntologyMappingExtension {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := make([]OntologyMappingExtension, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		obj, ok := element.(types.Object)
		if !ok {
			continue
		}
		extension := ontologyMappingExtensionFromTFSDK(ctx, obj, diags)
		if extension == nil || diags.HasError() {
			return nil
		}
		result = append(result, *extension)
	}
	return result
}

// ontologyMappingExtensionToTFSDK converts one wire non-portable extension.
func ontologyMappingExtensionToTFSDK(extension OntologyMappingExtension) OntologyMappingExtensionTFSDK {
	return OntologyMappingExtensionTFSDK{
		VendorName: types.StringValue(extension.VendorName),
		Data:       ontologyAnnotationsToTF(extension.Data),
	}
}

// OntologyMappingExtensionsToList converts wire non-portable extensions into the
// Terraform list.
func OntologyMappingExtensionsToList(ctx context.Context, extensions []OntologyMappingExtension, diags *diag.Diagnostics) types.List {
	if len(extensions) == 0 {
		return types.ListNull(types.ObjectType{AttrTypes: OntologyMappingExtensionAttrTypes()})
	}
	items := make([]OntologyMappingExtensionTFSDK, 0, len(extensions))
	for _, extension := range extensions {
		items = append(items, ontologyMappingExtensionToTFSDK(extension))
	}
	list, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: OntologyMappingExtensionAttrTypes()}, items)
	diags.Append(d...)
	return list
}

// OntologyMappingDefinitionFromObject converts the Terraform `definition`
// object of a mapping into the wire definition.
func OntologyMappingDefinitionFromObject(ctx context.Context, value types.Object, diags *diag.Diagnostics) *OntologyMappingDefinition {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var item OntologyMappingDefinitionTFSDK
	diags.Append(value.As(ctx, &item, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}
	definition := &OntologyMappingDefinition{
		ConceptMappings:       OntologyConceptMappingsFromList(ctx, item.ConceptMappings, diags),
		NonportableExtensions: OntologyMappingExtensionsFromList(ctx, item.NonportableExtensions, diags),
	}
	if diags.HasError() {
		return nil
	}
	if definition.ConceptMappings == nil {
		definition.ConceptMappings = []OntologyConceptMapping{}
	}
	return definition
}

// OntologyMappingDefinitionToObject converts a wire mapping definition into the
// Terraform `definition` object.
func OntologyMappingDefinitionToObject(ctx context.Context, definition *OntologyMappingDefinition, diags *diag.Diagnostics) types.Object {
	if definition == nil {
		return types.ObjectNull(OntologyMappingDefinitionAttrTypes())
	}
	item := OntologyMappingDefinitionTFSDK{
		ConceptMappings:       OntologyConceptMappingsToList(ctx, definition.ConceptMappings, diags),
		NonportableExtensions: OntologyMappingExtensionsToList(ctx, definition.NonportableExtensions, diags),
	}
	obj, d := types.ObjectValueFrom(ctx, OntologyMappingDefinitionAttrTypes(), item)
	diags.Append(d...)
	return obj
}

// stringMapOrNil converts a Terraform string map into a Go map.
func stringMapOrNil(ctx context.Context, value types.Map, diags *diag.Diagnostics) map[string]string {
	if value.IsNull() || value.IsUnknown() || len(value.Elements()) == 0 {
		return nil
	}
	result := make(map[string]string, len(value.Elements()))
	diags.Append(value.ElementsAs(ctx, &result, false)...)
	return result
}

// stringsMapToTF converts a Go string map into a Terraform map.
func stringsMapToTF(values map[string]string) types.Map {
	if values == nil {
		return types.MapNull(types.StringType)
	}
	elements := make(map[string]attr.Value, len(values))
	for key, value := range values {
		elements[key] = types.StringValue(value)
	}
	return types.MapValueMust(types.StringType, elements)
}

// stringToTF converts a nullable string into a Terraform string.
func stringToTF(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(*value)
}

// stringOrNil turns an empty string into nil.
func stringOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// jsonValue reads a normalized JSON string, treating null and unknown as empty.
func jsonValue(value jsontypes.Normalized) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}

// stringValue reads a Terraform string, treating null and unknown as empty.
func stringValue(value types.String) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}
