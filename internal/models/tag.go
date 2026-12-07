package models

// TagObjectTypes are the metadata object types that can carry a tag
// (the associateTags operation of tags.yaml, and the "What Can Carry a Tag"
// table of the Gravitino documentation), in the v2.0.0 order of the shared
// metadataObjectType enum. METALAKE and ROLE are deliberately absent: the API
// does not accept them. VIEW is not in the shared metadataObjectType enum
// before Gravitino 1.3.1, so the association resource gates VIEW on the server
// version; SEMANTIC_MODEL and ONTOLOGY were added by 2.0.0 and are gated the
// same way. COLUMN exists in that enum since 1.3.0.
var TagObjectTypes = []string{
	ObjectTypeCatalog,
	ObjectTypeSchema,
	ObjectTypeTable,
	ObjectTypeView,
	ObjectTypeSemanticModel,
	ObjectTypeOntology,
	ObjectTypeColumn,
	ObjectTypeFileset,
	ObjectTypeTopic,
	ObjectTypeModel,
	ObjectTypeFunction,
}

type Tag struct {
	Name       string            `json:"name"`
	Comment    string            `json:"comment,omitempty"`
	Properties map[string]string `json:"properties,omitempty"`
	Audit      *Audit            `json:"audit,omitempty"`
	Inherited  *bool             `json:"inherited,omitempty"`

	// AllowedValues is the assignment-value constraint of a tag (tags.yaml
	// Tag.allowedValues, Gravitino >= 2.0.0): null means any value is allowed,
	// an empty slice means the tag can only be assigned without a value. A
	// pointer keeps the two apart, which a plain slice cannot. The field is
	// absent from older servers, so nil is also what they report.
	AllowedValues *[]string `json:"allowedValues,omitempty"`

	// AssignmentValues is the set of values assigned in the metadata object
	// context of the read (tags.yaml Tag.assignmentValues, Gravitino >=
	// 2.0.0). Nil means no assignment context (a tag read on its own) or no
	// assignment value; older servers omit it.
	AssignmentValues []string `json:"assignmentValues,omitempty"`
}

type TagListResponse struct {
	Code int   `json:"code"`
	Tags []Tag `json:"tags"`
}

type TagNameListResponse struct {
	Code  int      `json:"code"`
	Names []string `json:"names"`
}

type TagResponse struct {
	Code int `json:"code"`
	Tag  Tag `json:"tag"`
}

type TagCreateRequest struct {
	Name       string            `json:"name"`
	Comment    string            `json:"comment,omitempty"`
	Properties map[string]string `json:"properties,omitempty"`

	// AllowedValues is create-only: the tag update API of Gravitino 2.0.0
	// (tags.yaml TagUpdatesRequest) has no allowedValues change. A nil pointer
	// omits the field entirely, so a create request for a server older than
	// 2.0.0 stays byte-for-byte the v1.3 payload and a tag keeps the server
	// default (any value allowed). A pointer to an empty slice sends
	// "allowedValues": [] and constrains the tag to no value.
	AllowedValues *[]string `json:"allowedValues,omitempty"`
}

type TagUpdateRequest struct {
	Updates []interface{} `json:"updates"`
}

func NewRenameTagRequest(newName string) interface{} {
	return struct {
		Type    string `json:"@type"`
		NewName string `json:"newName"`
	}{
		Type:    "rename",
		NewName: newName,
	}
}

func NewUpdateTagCommentRequest(newComment string) interface{} {
	return struct {
		Type       string `json:"@type"`
		NewComment string `json:"newComment"`
	}{
		Type:       "updateComment",
		NewComment: newComment,
	}
}

func NewSetTagPropertyRequest(property, value string) interface{} {
	return struct {
		Type     string `json:"@type"`
		Property string `json:"property"`
		Value    string `json:"value"`
	}{
		Type:     "setProperty",
		Property: property,
		Value:    value,
	}
}

func NewRemoveTagPropertyRequest(property string) interface{} {
	return struct {
		Type     string `json:"@type"`
		Property string `json:"property"`
	}{
		Type:     "removeProperty",
		Property: property,
	}
}

// TagsAssociateRequest associates and/or disassociates tags with a metadata object
// (POST /metalakes/{metalake}/objects/{metadataObjectType}/{metadataObjectFullName}/tags).
// It is the Gravitino v1 request shape: names only.
type TagsAssociateRequest struct {
	TagsToAdd    []string `json:"tagsToAdd,omitempty"`
	TagsToRemove []string `json:"tagsToRemove,omitempty"`
}

// TagValue is one entry of a value-bearing tag association request
// (tags.yaml TagValuesAssociateRequest / TagValue, Gravitino >= 2.0.0). A nil
// value means "associate this tag without a value" and is omitted from the
// payload, matching the spec's TagValuesAssociate example.
type TagValue struct {
	Name  string  `json:"name"`
	Value *string `json:"value,omitempty"`
}

// TagValuesAssociateRequest is the v2 request shape of associateTags. It is
// sent with Content-Type application/vnd.gravitino.v2+json; the v1
// TagsAssociateRequest keeps working on every supported server.
type TagValuesAssociateRequest struct {
	TagsToAdd    []TagValue `json:"tagsToAdd,omitempty"`
	TagsToRemove []TagValue `json:"tagsToRemove,omitempty"`
}

// MetadataObject identifies a metadata object a tag is associated with.
type MetadataObject struct {
	FullName string `json:"fullName,omitempty"`
	Type     string `json:"type,omitempty"`
}

type MetadataObjectListResponse struct {
	Code            int              `json:"code"`
	MetadataObjects []MetadataObject `json:"metadataObjects"`
}
