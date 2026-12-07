package models

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// TermStatuses are the values of the glossary term status enum of terms.yaml
// (v2.0.0). Requests are case-insensitive and responses use the upper-case
// spelling.
var TermStatuses = []string{"DRAFT", "APPROVED", "DEPRECATED"}

// TermBindingKinds are the values of the `kind` filter of
// GET /metalakes/{metalake}/terms/{term}/objects.
var TermBindingKinds = []string{"IMPLEMENTED_BY", "USED_BY"}

// TermBindingObjectTypes are the metadata object types accepted by the `types`
// filter of the term bindings endpoint. SEMANTIC_MODEL selects metric bindings.
var TermBindingObjectTypes = []string{
	"CATALOG", "SCHEMA", "TABLE", "VIEW", "COLUMN", "FILESET", "TOPIC", "MODEL", "SEMANTIC_MODEL",
}

// TermLinkAttrTypes describes the `label`/`url` link object of a term.
var TermLinkAttrTypes = map[string]attr.Type{
	"label": types.StringType,
	"url":   types.StringType,
}

// TermOwnerAttrTypes describes the `name`/`type` owner object of a term.
var TermOwnerAttrTypes = map[string]attr.Type{
	"name": types.StringType,
	"type": types.StringType,
}

// TermPublicationAttrTypes describes the publication metadata of a term
// write response or historical revision.
var TermPublicationAttrTypes = map[string]attr.Type{
	"term_id":               types.StringType,
	"revision_id":           types.Int64Type,
	"state":                 types.StringType,
	"published_revision_id": types.Int64Type,
	"candidate_revision_id": types.Int64Type,
}

// TermMatchAttrTypes describes one entry of the `matchedBy` list.
var TermMatchAttrTypes = map[string]attr.Type{
	"word":  types.StringType,
	"field": types.StringType,
}

// TermBindingAttrTypes describes one entry of the flattened `bindings` list.
// The API nests the object under `object`; the Terraform surface flattens it to
// `object_type` and `object_full_name` and keeps the metric name beside them.
var TermBindingAttrTypes = map[string]attr.Type{
	"kind":             types.StringType,
	"object_type":      types.StringType,
	"object_full_name": types.StringType,
	"metric":           types.StringType,
}

// TermLinkTFSDK is the Terraform model of a term link.
type TermLinkTFSDK struct {
	Label types.String `tfsdk:"label"`
	URL   types.String `tfsdk:"url"`
}

// TermOwnerTFSDK is the Terraform model of a term owner.
type TermOwnerTFSDK struct {
	Name types.String `tfsdk:"name"`
	Type types.String `tfsdk:"type"`
}

// TermPublicationTFSDK is the Terraform model of term publication metadata.
type TermPublicationTFSDK struct {
	TermID              types.String `tfsdk:"term_id"`
	RevisionID          types.Int64  `tfsdk:"revision_id"`
	State               types.String `tfsdk:"state"`
	PublishedRevisionID types.Int64  `tfsdk:"published_revision_id"`
	CandidateRevisionID types.Int64  `tfsdk:"candidate_revision_id"`
}

// TermMatchTFSDK is the Terraform model of one `matched_by` entry.
type TermMatchTFSDK struct {
	Word  types.String `tfsdk:"word"`
	Field types.String `tfsdk:"field"`
}

// TermBindingTFSDK is the Terraform model of one term binding.
type TermBindingTFSDK struct {
	Kind           types.String `tfsdk:"kind"`
	ObjectType     types.String `tfsdk:"object_type"`
	ObjectFullName types.String `tfsdk:"object_full_name"`
	Metric         types.String `tfsdk:"metric"`
}

// TermLink mirrors terms.yaml#/TermLink. `label` is nullable in the spec.
type TermLink struct {
	Label *string `json:"label,omitempty"`
	URL   string  `json:"url"`
}

// TermOwner mirrors the inline owner object of terms.yaml#/Term.
type TermOwner struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// TermPublication mirrors terms.yaml#/TermPublication. TermID is a decimal
// string on the wire so a 64-bit identity survives JSON decoding.
type TermPublication struct {
	TermID              string `json:"termId"`
	RevisionID          int64  `json:"revisionId"`
	State               string `json:"state"`
	PublishedRevisionID *int64 `json:"publishedRevisionId"`
	CandidateRevisionID *int64 `json:"candidateRevisionId"`
}

// TermMatch mirrors one entry of terms.yaml#/Term.matchedBy.
type TermMatch struct {
	Word  string `json:"word"`
	Field string `json:"field"`
}

// TermBindingObject mirrors the `object` of terms.yaml#/TermBinding.
type TermBindingObject struct {
	FullName string `json:"fullName"`
	Type     string `json:"type"`
}

// TermBinding mirrors terms.yaml#/TermBinding. `metric` is present only for a
// `used_by` binding of a semantic-model metric.
type TermBinding struct {
	Kind   string            `json:"kind"`
	Object TermBindingObject `json:"object"`
	Metric string            `json:"metric,omitempty"`
}

// Term mirrors terms.yaml#/Term. `definition`, `sourceRef` and `replacedBy` are
// nullable; `publication`, `matchedBy`, `bindings`, `bindingsTruncated`,
// `contains` and `replacedBy` are present only on the responses that document
// them.
type Term struct {
	Name              string            `json:"name"`
	Definition        *string           `json:"definition"`
	Synonyms          []string          `json:"synonyms"`
	Status            string            `json:"status"`
	Publication       *TermPublication  `json:"publication,omitempty"`
	MatchedBy         []TermMatch       `json:"matchedBy,omitempty"`
	Bindings          []TermBinding     `json:"bindings,omitempty"`
	BindingsTruncated *bool             `json:"bindingsTruncated,omitempty"`
	Domains           []string          `json:"domains"`
	Broader           []string          `json:"broader"`
	Related           []string          `json:"related"`
	Links             []TermLink        `json:"links"`
	SourceRef         *string           `json:"sourceRef"`
	Properties        map[string]string `json:"properties"`
	Contains          []string          `json:"contains,omitempty"`
	ReplacedBy        *string           `json:"replacedBy,omitempty"`
	Narrower          []string          `json:"narrower"`
	Owner             *TermOwner        `json:"owner,omitempty"`
	Audit             *Audit            `json:"audit,omitempty"`
	Version           int64             `json:"version"`
	RevisionToken     string            `json:"revisionToken"`
}

// TermCreateRequest mirrors terms.yaml#/TermCreateRequest.
type TermCreateRequest struct {
	Name       string            `json:"name"`
	Definition *string           `json:"definition,omitempty"`
	Synonyms   []string          `json:"synonyms,omitempty"`
	Status     string            `json:"status,omitempty"`
	Domains    []string          `json:"domains,omitempty"`
	Broader    []string          `json:"broader,omitempty"`
	Related    []string          `json:"related,omitempty"`
	Links      []TermLink        `json:"links,omitempty"`
	SourceRef  *string           `json:"sourceRef,omitempty"`
	Properties map[string]string `json:"properties,omitempty"`
}

// TermResponse mirrors terms.yaml#/TermResponse.
type TermResponse struct {
	Code int  `json:"code"`
	Term Term `json:"term"`
}

// TermListResponse mirrors terms.yaml#/TermListResponse. The tree endpoint
// answers with the same shape.
type TermListResponse struct {
	Code  int    `json:"code"`
	Terms []Term `json:"terms"`
}

// TermNamesResponse mirrors terms.yaml#/TermNamesResponse (a names-only list).
type TermNamesResponse struct {
	Code  int      `json:"code"`
	Names []string `json:"names"`
}

// TermRevisionListResponse mirrors terms.yaml#/TermRevisionListResponse.
type TermRevisionListResponse struct {
	Code      int     `json:"code"`
	Revisions []int64 `json:"revisions"`
}

// TermBindingListResponse mirrors terms.yaml#/TermBindingListResponse.
type TermBindingListResponse struct {
	Code     int           `json:"code"`
	Bindings []TermBinding `json:"bindings"`
}

// TermUpdatesRequest mirrors terms.yaml#/TermUpdatesRequest. ExpectedRevision is
// an opaque token copied from a prior read; omitting it makes the edit
// unconditional.
type TermUpdatesRequest struct {
	ExpectedRevision string        `json:"expectedRevision,omitempty"`
	Updates          []interface{} `json:"updates"`
}

// RenameTermRequest mirrors the `rename` update of TermUpdatesRequest.
type RenameTermRequest struct {
	Type    string `json:"@type"`
	NewName string `json:"newName"`
}

// UpdateTermDefinitionRequest mirrors the `updateDefinition` update.
type UpdateTermDefinitionRequest struct {
	Type          string  `json:"@type"`
	NewDefinition *string `json:"newDefinition"`
}

// SetTermStatusRequest mirrors the `setStatus` update.
type SetTermStatusRequest struct {
	Type   string `json:"@type"`
	Status string `json:"status"`
}

// AddTermSynonymRequest mirrors the `addSynonym` update.
type AddTermSynonymRequest struct {
	Type    string `json:"@type"`
	Synonym string `json:"synonym"`
}

// RemoveTermSynonymRequest mirrors the `removeSynonym` update.
type RemoveTermSynonymRequest struct {
	Type    string `json:"@type"`
	Synonym string `json:"synonym"`
}

// AddTermDomainRequest mirrors the `addDomain` update.
type AddTermDomainRequest struct {
	Type   string `json:"@type"`
	Domain string `json:"domain"`
}

// RemoveTermDomainRequest mirrors the `removeDomain` update.
type RemoveTermDomainRequest struct {
	Type   string `json:"@type"`
	Domain string `json:"domain"`
}

// AddTermBroaderRequest mirrors the `addBroader` update.
type AddTermBroaderRequest struct {
	Type    string `json:"@type"`
	Broader string `json:"broader"`
}

// RemoveTermBroaderRequest mirrors the `removeBroader` update.
type RemoveTermBroaderRequest struct {
	Type    string `json:"@type"`
	Broader string `json:"broader"`
}

// AddTermRelatedRequest mirrors the `addRelated` update.
type AddTermRelatedRequest struct {
	Type    string `json:"@type"`
	Related string `json:"related"`
}

// RemoveTermRelatedRequest mirrors the `removeRelated` update.
type RemoveTermRelatedRequest struct {
	Type    string `json:"@type"`
	Related string `json:"related"`
}

// UpdateTermLinksRequest mirrors the `updateLinks` update.
type UpdateTermLinksRequest struct {
	Type  string     `json:"@type"`
	Links []TermLink `json:"links"`
}

// SetTermSourceRefRequest mirrors the `setSourceRef` update. A null SourceRef
// clears the source reference.
type SetTermSourceRefRequest struct {
	Type      string  `json:"@type"`
	SourceRef *string `json:"sourceRef"`
}

// SetTermPropertyRequest mirrors the `setProperty` update.
type SetTermPropertyRequest struct {
	Type     string `json:"@type"`
	Property string `json:"property"`
	Value    string `json:"value"`
}

// RemoveTermPropertyRequest mirrors the `removeProperty` update.
type RemoveTermPropertyRequest struct {
	Type     string `json:"@type"`
	Property string `json:"property"`
}

func NewRenameTermRequest(newName string) RenameTermRequest {
	return RenameTermRequest{Type: "rename", NewName: newName}
}

func NewUpdateTermDefinitionRequest(newDefinition *string) UpdateTermDefinitionRequest {
	return UpdateTermDefinitionRequest{Type: "updateDefinition", NewDefinition: newDefinition}
}

func NewSetTermStatusRequest(status string) SetTermStatusRequest {
	return SetTermStatusRequest{Type: "setStatus", Status: status}
}

func NewAddTermSynonymRequest(synonym string) AddTermSynonymRequest {
	return AddTermSynonymRequest{Type: "addSynonym", Synonym: synonym}
}

func NewRemoveTermSynonymRequest(synonym string) RemoveTermSynonymRequest {
	return RemoveTermSynonymRequest{Type: "removeSynonym", Synonym: synonym}
}

func NewAddTermDomainRequest(domain string) AddTermDomainRequest {
	return AddTermDomainRequest{Type: "addDomain", Domain: domain}
}

func NewRemoveTermDomainRequest(domain string) RemoveTermDomainRequest {
	return RemoveTermDomainRequest{Type: "removeDomain", Domain: domain}
}

func NewAddTermBroaderRequest(broader string) AddTermBroaderRequest {
	return AddTermBroaderRequest{Type: "addBroader", Broader: broader}
}

func NewRemoveTermBroaderRequest(broader string) RemoveTermBroaderRequest {
	return RemoveTermBroaderRequest{Type: "removeBroader", Broader: broader}
}

func NewAddTermRelatedRequest(related string) AddTermRelatedRequest {
	return AddTermRelatedRequest{Type: "addRelated", Related: related}
}

func NewRemoveTermRelatedRequest(related string) RemoveTermRelatedRequest {
	return RemoveTermRelatedRequest{Type: "removeRelated", Related: related}
}

func NewUpdateTermLinksRequest(links []TermLink) UpdateTermLinksRequest {
	return UpdateTermLinksRequest{Type: "updateLinks", Links: links}
}

func NewSetTermSourceRefRequest(sourceRef *string) SetTermSourceRefRequest {
	return SetTermSourceRefRequest{Type: "setSourceRef", SourceRef: sourceRef}
}

func NewSetTermPropertyRequest(property, value string) SetTermPropertyRequest {
	return SetTermPropertyRequest{Type: "setProperty", Property: property, Value: value}
}

func NewRemoveTermPropertyRequest(property string) RemoveTermPropertyRequest {
	return RemoveTermPropertyRequest{Type: "removeProperty", Property: property}
}
