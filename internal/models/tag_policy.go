package models

// The selector types of a policy-tag association
// (policies.yaml#/components/schemas/PolicyAssociationSelector, Gravitino >=
// 2.0.0). ALL_VALUES applies the policy to every assignment of the tag;
// TAG_VALUE applies it only to assignments carrying the selector value.
const (
	SelectorTypeAllValues = "ALL_VALUES"
	SelectorTypeTagValue  = "TAG_VALUE"
)

// PolicySelectorTypes are the accepted selector_type values, in the order of the
// spec's enum.
var PolicySelectorTypes = []string{SelectorTypeAllValues, SelectorTypeTagValue}

// PolicyAssociationSelector is the selector of a policy-tag association
// (policies.yaml#/components/schemas/PolicyAssociationSelector). Value is a
// pointer so an ALL_VALUES selector omits the field instead of sending an empty
// string, matching the spec.
type PolicyAssociationSelector struct {
	Type  string  `json:"type"`
	Value *string `json:"value,omitempty"`
}

// NewPolicyAssociationSelector builds the selector payload. An empty value means
// "no value" and is omitted, so an ALL_VALUES selector stays byte-for-byte the
// spec's example.
func NewPolicyAssociationSelector(selectorType, value string) PolicyAssociationSelector {
	selector := PolicyAssociationSelector{Type: selectorType}
	if value != "" {
		selector.Value = &value
	}
	return selector
}

// HasValue reports whether the selector carries an assignment value.
func (s PolicyAssociationSelector) HasValue() bool {
	return s.Value != nil && *s.Value != ""
}

// ValueString returns the selector value, or "" when it has none.
func (s PolicyAssociationSelector) ValueString() string {
	if s.Value == nil {
		return ""
	}
	return *s.Value
}

// PolicyTagAddRequest is the body of
// POST /metalakes/{metalake}/tags/{tag}/policies/{policy}
// (tags.yaml#/components/requests/PolicyTagAddRequest, Gravitino >= 2.0.0).
type PolicyTagAddRequest struct {
	Selector PolicyAssociationSelector `json:"selector"`
}

// PolicyTagAssociationResponse is the response of the associate endpoint
// (tags.yaml#/components/responses/PolicyTagAssociationResponse). Unlike the
// other association endpoints it names the policy and the tag as strings.
type PolicyTagAssociationResponse struct {
	Code     int32                     `json:"code"`
	Policy   string                    `json:"policy"`
	Tag      string                    `json:"tag"`
	Selector PolicyAssociationSelector `json:"selector"`
}

// PolicyForTagAssociation is one entry of
// GET /metalakes/{metalake}/tags/{tag}/policies?details=true
// (tags.yaml#/components/responses/PolicyForTagAssociationListResponse). The
// policy is the full Policy object, not just its name.
type PolicyForTagAssociation struct {
	Policy   Policy                    `json:"policy"`
	Selector PolicyAssociationSelector `json:"selector"`
}

// PolicyForTagAssociationListResponse is the detailed response of the
// tag-to-policies listing. Names is populated when the server ignores
// `details=true` and answers with the plain NameListResponse shape; the caller
// then keeps the selector it already knows.
type PolicyForTagAssociationListResponse struct {
	Code         int32                     `json:"code"`
	Names        []string                  `json:"names,omitempty"`
	Associations []PolicyForTagAssociation `json:"associations,omitempty"`
}

// TagForPolicyAssociation is one entry of
// GET /metalakes/{metalake}/policies/{policy}/tags?details=true
// (policies.yaml#/components/schemas/TagForPolicyAssociation).
type TagForPolicyAssociation struct {
	Tag      Tag                       `json:"tag"`
	Selector PolicyAssociationSelector `json:"selector"`
}

// TagForPolicyAssociationListResponse is the detailed response of the
// policy-to-tags listing. Names mirrors the plain NameListResponse shape, as in
// PolicyForTagAssociationListResponse.
type TagForPolicyAssociationListResponse struct {
	Code         int32                     `json:"code"`
	Names        []string                  `json:"names,omitempty"`
	Associations []TagForPolicyAssociation `json:"associations,omitempty"`
}
