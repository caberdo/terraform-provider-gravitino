package models

import "encoding/json"

// The Semantic Model status values of semantic-models.yaml#/SemanticModel.
const (
	SemanticModelStatusDraft     = "DRAFT"
	SemanticModelStatusPublished = "PUBLISHED"
)

// SemanticModelStatuses lists every Semantic Model status the API reports.
var SemanticModelStatuses = []string{SemanticModelStatusDraft, SemanticModelStatusPublished}

// SemanticModelDataTypes mirrors the SemanticModelDataType enum: the exact wire
// values for a logical field or metric data type.
var SemanticModelDataTypes = []string{
	"String",
	"Integer",
	"Decimal",
	"Float",
	"Boolean",
	"Date",
	"Time",
	"DateTime",
	"DateTimeTz",
	"Opaque",
}

// SemanticModelSource mirrors semantic-models.yaml#/SemanticModelSource: a
// governed Table or logical View expressed as catalog.schema.name. The metalake
// is inherited from the endpoint and is not part of the identifier.
type SemanticModelSource struct {
	Namespace []string `json:"namespace"`
	Name      string   `json:"name"`
}

// SemanticModelCustomExtension mirrors semantic-models.yaml#/CustomExtension.
type SemanticModelCustomExtension struct {
	VendorName string `json:"vendorName"`
	Data       string `json:"data"`
}

// SemanticModelDialectExpression mirrors
// semantic-models.yaml#/DialectExpression.
type SemanticModelDialectExpression struct {
	Dialect    string `json:"dialect"`
	Expression string `json:"expression"`
}

// SemanticModelExpression mirrors semantic-models.yaml#/Expression.
type SemanticModelExpression struct {
	Dialects []SemanticModelDialectExpression `json:"dialects"`
}

// SemanticModelDimension mirrors semantic-models.yaml#/Dimension. An empty
// object is valid and stays distinct from an omitted dimension, so the field
// that carries it is a pointer.
type SemanticModelDimension struct {
	IsTime *bool `json:"isTime,omitempty"`
}

// SemanticModelField mirrors semantic-models.yaml#/Field.
type SemanticModelField struct {
	Name             string                          `json:"name"`
	Expression       SemanticModelExpression         `json:"expression"`
	Dimension        *SemanticModelDimension         `json:"dimension,omitempty"`
	Label            *string                         `json:"label,omitempty"`
	Description      *string                         `json:"description,omitempty"`
	Datatype         string                          `json:"datatype,omitempty"`
	AIContext        json.RawMessage                 `json:"aiContext,omitempty"`
	CustomExtensions *[]SemanticModelCustomExtension `json:"customExtensions,omitempty"`
}

// SemanticModelDataset mirrors semantic-models.yaml#/Dataset. The optional
// collections are pointers so an explicitly supplied empty array stays
// distinct from an omitted property, as the API requires.
type SemanticModelDataset struct {
	Name             string                          `json:"name"`
	Source           SemanticModelSource             `json:"source"`
	PrimaryKey       *[]string                       `json:"primaryKey,omitempty"`
	UniqueKeys       *[][]string                     `json:"uniqueKeys,omitempty"`
	Description      *string                         `json:"description,omitempty"`
	AIContext        json.RawMessage                 `json:"aiContext,omitempty"`
	Fields           *[]SemanticModelField           `json:"fields,omitempty"`
	CustomExtensions *[]SemanticModelCustomExtension `json:"customExtensions,omitempty"`
}

// SemanticModelRelationship mirrors semantic-models.yaml#/Relationship.
type SemanticModelRelationship struct {
	Name             string                          `json:"name"`
	From             string                          `json:"from"`
	To               string                          `json:"to"`
	FromColumns      []string                        `json:"fromColumns"`
	ToColumns        []string                        `json:"toColumns"`
	AIContext        json.RawMessage                 `json:"aiContext,omitempty"`
	CustomExtensions *[]SemanticModelCustomExtension `json:"customExtensions,omitempty"`
}

// SemanticModelMetric mirrors semantic-models.yaml#/Metric.
type SemanticModelMetric struct {
	Name             string                          `json:"name"`
	Expression       SemanticModelExpression         `json:"expression"`
	Description      *string                         `json:"description,omitempty"`
	Datatype         string                          `json:"datatype,omitempty"`
	AIContext        json.RawMessage                 `json:"aiContext,omitempty"`
	CustomExtensions *[]SemanticModelCustomExtension `json:"customExtensions,omitempty"`
}

// SemanticModelDefinition mirrors semantic-models.yaml#/SemanticModelDefinition.
// AIContext is kept as the raw JSON value because the API models it as exactly
// one string or object value; the TFSDK layer decides how it is presented.
type SemanticModelDefinition struct {
	AIContext        json.RawMessage                 `json:"aiContext,omitempty"`
	Datasets         []SemanticModelDataset          `json:"datasets"`
	Relationships    *[]SemanticModelRelationship    `json:"relationships,omitempty"`
	Metrics          *[]SemanticModelMetric          `json:"metrics,omitempty"`
	CustomExtensions *[]SemanticModelCustomExtension `json:"customExtensions,omitempty"`
}

// SemanticModel mirrors semantic-models.yaml#/SemanticModel.
type SemanticModel struct {
	Revision    int32                   `json:"revision"`
	Status      string                  `json:"status"`
	PublishedBy string                  `json:"publishedBy,omitempty"`
	PublishedAt string                  `json:"publishedAt,omitempty"`
	Name        string                  `json:"name"`
	Comment     string                  `json:"comment,omitempty"`
	Definition  SemanticModelDefinition `json:"definition"`
	Properties  map[string]string       `json:"properties"`
	Audit       *Audit                  `json:"audit,omitempty"`
}

// SemanticModelCreateRequest mirrors
// semantic-models.yaml#/SemanticModelCreateRequest. Properties is a pointer so
// an explicitly configured empty map is sent as {} rather than omitted.
type SemanticModelCreateRequest struct {
	Name       string                  `json:"name"`
	Comment    *string                 `json:"comment,omitempty"`
	Definition SemanticModelDefinition `json:"definition"`
	Properties *map[string]string      `json:"properties,omitempty"`
}

// SemanticModelResponse wraps the created, read or altered Semantic Model.
type SemanticModelResponse struct {
	Code          int           `json:"code"`
	SemanticModel SemanticModel `json:"semanticModel"`
}

// SemanticModelListResponse is the identifier list of listSemanticModels.
type SemanticModelListResponse struct {
	Code        int              `json:"code"`
	Identifiers []NameIdentifier `json:"identifiers"`
}

// SemanticModelUpdatesRequest mirrors
// semantic-models.yaml#/SemanticModelUpdatesRequest. The updates are
// polymorphic, so each entry is one of the builders below.
type SemanticModelUpdatesRequest struct {
	ExpectedRevision *int32        `json:"expectedRevision,omitempty"`
	Updates          []interface{} `json:"updates"`
}

// NewRenameSemanticModelRequest builds the "rename" update. An empty
// newSchemaName keeps the current schema, which is why it is omitted then.
func NewRenameSemanticModelRequest(newName, newSchemaName string) interface{} {
	return struct {
		Type          string `json:"@type"`
		NewName       string `json:"newName"`
		NewSchemaName string `json:"newSchemaName,omitempty"`
	}{Type: "rename", NewName: newName, NewSchemaName: newSchemaName}
}

// NewUpdateSemanticModelCommentRequest builds the "updateComment" update. A nil
// comment is sent as JSON null, which clears the comment.
func NewUpdateSemanticModelCommentRequest(newComment *string) interface{} {
	return struct {
		Type       string  `json:"@type"`
		NewComment *string `json:"newComment"`
	}{Type: "updateComment", NewComment: newComment}
}

// NewSetSemanticModelPropertyRequest builds the "setProperty" update.
func NewSetSemanticModelPropertyRequest(property, value string) interface{} {
	return struct {
		Type     string `json:"@type"`
		Property string `json:"property"`
		Value    string `json:"value"`
	}{Type: "setProperty", Property: property, Value: value}
}

// NewRemoveSemanticModelPropertyRequest builds the "removeProperty" update.
func NewRemoveSemanticModelPropertyRequest(property string) interface{} {
	return struct {
		Type     string `json:"@type"`
		Property string `json:"property"`
	}{Type: "removeProperty", Property: property}
}

// NewReplaceSemanticModelDefinitionRequest builds the "replaceDefinition" update.
func NewReplaceSemanticModelDefinitionRequest(definition SemanticModelDefinition) interface{} {
	return struct {
		Type       string                  `json:"@type"`
		Definition SemanticModelDefinition `json:"definition"`
	}{Type: "replaceDefinition", Definition: definition}
}

// SemanticModelRevision mirrors semantic-models.yaml#/SemanticModelRevision.
type SemanticModelRevision struct {
	Revision    int32  `json:"revision"`
	Status      string `json:"status"`
	PublishedBy string `json:"publishedBy,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
	Audit       *Audit `json:"audit,omitempty"`
}

// SemanticModelRevisionListResponse wraps the retained revision summaries.
type SemanticModelRevisionListResponse struct {
	Code      int                     `json:"code"`
	Revisions []SemanticModelRevision `json:"revisions"`
}

// SemanticModelMetricInfo is one entry of the details=true metric list: the
// namespace [metalake, catalog, schema, semanticModel] and the metric.
type SemanticModelMetricInfo struct {
	Namespace []string            `json:"namespace"`
	Metric    SemanticModelMetric `json:"metric"`
}

// SemanticModelMetricListResponse covers both shapes of
// listSemanticModelMetrics: identifiers when details is false and complete
// metrics when it is true. Exactly one field is set.
type SemanticModelMetricListResponse struct {
	Code        int                       `json:"code"`
	Identifiers []NameIdentifier          `json:"identifiers"`
	Metrics     []SemanticModelMetricInfo `json:"metrics"`
}
