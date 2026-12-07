package models

// DomainStatusDraft and DomainStatusPublished are the two values of a domain's
// `status` (domains.yaml#/components/schemas/DomainSetRequest). A domain is
// created as a draft and only a draft can be deleted.
const (
	DomainStatusDraft     = "draft"
	DomainStatusPublished = "published"
)

// DomainMemberTypes is the enum of `MemberType`, the leaf metadata object types
// the object-to-domain lookup accepts
// (GET /metalakes/{metalake}/objects/{type}/{fullName}/domains). Catalogs and
// schemas are deliberately absent: only leaves can be looked up.
var DomainMemberTypes = []string{"TABLE", "VIEW", "FILESET", "TOPIC", "MODEL", "SEMANTIC_MODEL"}

// DomainBackingTag is the `backingTag` object of a domain snapshot: only the
// name is returned, never the create flag.
type DomainBackingTag struct {
	Name string `json:"name"`
}

// BackingTagRequest mirrors `BackingTag`, the body of DomainCreateRequest's
// `backingTag`: `create` tells the server whether to create a missing tag or
// bind an existing one.
type BackingTagRequest struct {
	Name   string `json:"name"`
	Create bool   `json:"create"`
}

// RelationSource mirrors `RelationSource`: the catalog, schema or domain an
// inherited or via-subdomain membership came from.
type RelationSource struct {
	FullName string `json:"fullName"`
	Type     string `json:"type"`
}

// DomainRelation mirrors `DomainRelation`: one applicable membership relation
// relative to the queried domain, with no precedence over the other relations.
type DomainRelation struct {
	Relation string          `json:"relation"`
	Source   *RelationSource `json:"source,omitempty"`
}

// MemberObject mirrors `MemberObject`, a member metadata object as serialized by
// the server.
type MemberObject struct {
	FullName string `json:"fullName"`
	Type     string `json:"type"`
}

// DomainMember mirrors `DomainMember`: one member of a domain with every
// applicable relation.
type DomainMember struct {
	Object    MemberObject     `json:"object"`
	Relations []DomainRelation `json:"relations"`
}

// Domain mirrors `Domain`, a snapshot of a domain in one metalake. A domain is
// either top-level or the child of one top-level domain.
type Domain struct {
	Name       string            `json:"name"`
	Comment    string            `json:"comment,omitempty"`
	Properties map[string]string `json:"properties"`
	Status     string            `json:"status"`
	Parent     *string           `json:"parent,omitempty"`
	BackingTag *DomainBackingTag `json:"backingTag,omitempty"`
	Audit      *Audit            `json:"audit,omitempty"`
	// Relations is present only on a detailed object-to-domain lookup; ordinary
	// domain snapshots omit it.
	Relations []DomainRelation `json:"relations,omitempty"`
}

// DomainResponse mirrors `DomainResponse`.
type DomainResponse struct {
	Code   int32  `json:"code"`
	Domain Domain `json:"domain"`
}

// DomainListResponse mirrors `DomainListResponse`.
type DomainListResponse struct {
	Code    int32    `json:"code"`
	Domains []Domain `json:"domains"`
}

// DomainNameListResponse mirrors `DomainNameListResponse`, the shape the list
// and object-to-domain endpoints return unless `details=true` is requested.
type DomainNameListResponse struct {
	Code  int32    `json:"code"`
	Names []string `json:"names"`
}

// DomainMemberListResponse mirrors `DomainMemberListResponse`.
type DomainMemberListResponse struct {
	Code    int32          `json:"code"`
	Members []DomainMember `json:"members"`
}

// DomainCreateRequest mirrors `DomainCreateRequest`. The API creates a draft
// domain (and, with `backingTag.create`, the backing tag) atomically.
type DomainCreateRequest struct {
	Name       string             `json:"name"`
	Comment    *string            `json:"comment,omitempty"`
	Properties map[string]string  `json:"properties,omitempty"`
	Parent     *string            `json:"parent,omitempty"`
	BackingTag *BackingTagRequest `json:"backingTag"`
}

// DomainUpdatesRequest mirrors `DomainUpdatesRequest`, the body of
// PUT /metalakes/{metalake}/domains/{domain}.
type DomainUpdatesRequest struct {
	Updates []interface{} `json:"updates"`
}

// RenameDomainRequest mirrors `RenameDomainRequest`.
type RenameDomainRequest struct {
	Type    string `json:"@type"`
	NewName string `json:"newName"`
}

// UpdateDomainCommentRequest mirrors `UpdateDomainCommentRequest`. `newComment`
// is nullable: an explicit null clears the comment.
type UpdateDomainCommentRequest struct {
	Type       string  `json:"@type"`
	NewComment *string `json:"newComment"`
}

// SetDomainPropertyRequest mirrors `SetDomainPropertyRequest`.
type SetDomainPropertyRequest struct {
	Type     string `json:"@type"`
	Property string `json:"property"`
	Value    string `json:"value"`
}

// RemoveDomainPropertyRequest mirrors `RemoveDomainPropertyRequest`.
type RemoveDomainPropertyRequest struct {
	Type     string `json:"@type"`
	Property string `json:"property"`
}

// DomainSetRequest mirrors `DomainSetRequest`, the body of
// PATCH /metalakes/{metalake}/domains/{domain}.
type DomainSetRequest struct {
	Status string `json:"status"`
}

// DomainParentSetRequest mirrors `DomainParentSetRequest`, the body of
// PUT /metalakes/{metalake}/domains/{domain}/parent.
type DomainParentSetRequest struct {
	Parent string `json:"parent"`
}

// DomainBackingTagSetRequest mirrors `DomainBackingTagSetRequest`. The
// `backingTag` field must be present, and an explicit null removes the binding,
// so the field has no omitempty.
type DomainBackingTagSetRequest struct {
	BackingTag *DomainBackingTag `json:"backingTag"`
}

func NewRenameDomainRequest(newName string) RenameDomainRequest {
	return RenameDomainRequest{Type: "rename", NewName: newName}
}

// NewUpdateDomainCommentRequest builds an updateComment request; a nil
// newComment clears the comment, which is what the API's nullable field means.
func NewUpdateDomainCommentRequest(newComment *string) UpdateDomainCommentRequest {
	return UpdateDomainCommentRequest{Type: "updateComment", NewComment: newComment}
}

func NewSetDomainPropertyRequest(property, value string) SetDomainPropertyRequest {
	return SetDomainPropertyRequest{Type: "setProperty", Property: property, Value: value}
}

func NewRemoveDomainPropertyRequest(property string) RemoveDomainPropertyRequest {
	return RemoveDomainPropertyRequest{Type: "removeProperty", Property: property}
}
