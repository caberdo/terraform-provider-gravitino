package models

import (
	"encoding/json"
	"testing"
)

// TestPolicyAssociationSelectorMarshalsSpecShape keeps the request exactly as
// policies.yaml#/components/schemas/PolicyAssociationSelector defines it: an
// ALL_VALUES selector omits value instead of sending an empty string.
func TestPolicyAssociationSelectorMarshalsSpecShape(t *testing.T) {
	tests := []struct {
		name     string
		selector PolicyAssociationSelector
		want     string
	}{
		{
			name:     "all values",
			selector: NewPolicyAssociationSelector(SelectorTypeAllValues, ""),
			want:     `{"type":"ALL_VALUES"}`,
		},
		{
			name:     "tag value",
			selector: NewPolicyAssociationSelector(SelectorTypeTagValue, "finance"),
			want:     `{"type":"TAG_VALUE","value":"finance"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := json.Marshal(tt.selector)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(encoded) != tt.want {
				t.Errorf("selector = %s, want %s", encoded, tt.want)
			}
		})
	}
}

func TestPolicyAssociationSelectorHelpers(t *testing.T) {
	all := NewPolicyAssociationSelector(SelectorTypeAllValues, "")
	if all.HasValue() {
		t.Error("an ALL_VALUES selector must not report a value")
	}
	if got := all.ValueString(); got != "" {
		t.Errorf("ValueString = %q, want empty", got)
	}

	tagValue := NewPolicyAssociationSelector(SelectorTypeTagValue, "finance")
	if !tagValue.HasValue() {
		t.Error("a TAG_VALUE selector must report its value")
	}
	if got := tagValue.ValueString(); got != "finance" {
		t.Errorf("ValueString = %q, want finance", got)
	}
}

// TestPolicyForTagAssociationListResponseShapes covers both response shapes of
// GET /metalakes/{metalake}/tags/{tag}/policies: the detailed association list
// and the plain name list a server returns when it ignores details=true.
func TestPolicyForTagAssociationListResponseShapes(t *testing.T) {
	var detailed PolicyForTagAssociationListResponse
	if err := json.Unmarshal([]byte(`{
  "code": 0,
  "associations": [
    {"policy": {"name": "masking", "policyType": "custom", "enabled": true},
     "selector": {"type": "TAG_VALUE", "value": "finance"}}
  ]
}`), &detailed); err != nil {
		t.Fatalf("unmarshal detailed: %v", err)
	}
	if len(detailed.Associations) != 1 {
		t.Fatalf("associations = %v, want one entry", detailed.Associations)
	}
	association := detailed.Associations[0]
	if association.Policy.Name != "masking" {
		t.Errorf("policy name = %q", association.Policy.Name)
	}
	if association.Selector.Type != SelectorTypeTagValue || association.Selector.ValueString() != "finance" {
		t.Errorf("selector = %+v, want TAG_VALUE finance", association.Selector)
	}

	var names PolicyForTagAssociationListResponse
	if err := json.Unmarshal([]byte(`{"code":0,"names":["masking"]}`), &names); err != nil {
		t.Fatalf("unmarshal names: %v", err)
	}
	if len(names.Names) != 1 || names.Names[0] != "masking" {
		t.Errorf("names = %v, want [masking]", names.Names)
	}
	if len(names.Associations) != 0 {
		t.Errorf("associations = %v, want none", names.Associations)
	}
}

// TestTagForPolicyAssociationListResponseShapes covers both response shapes of
// GET /metalakes/{metalake}/policies/{policy}/tags.
func TestTagForPolicyAssociationListResponseShapes(t *testing.T) {
	var detailed TagForPolicyAssociationListResponse
	if err := json.Unmarshal([]byte(`{
  "code": 0,
  "associations": [
    {"tag": {"name": "PII", "comment": "Personally Identifiable Information"},
     "selector": {"type": "ALL_VALUES"}}
  ]
}`), &detailed); err != nil {
		t.Fatalf("unmarshal detailed: %v", err)
	}
	if len(detailed.Associations) != 1 {
		t.Fatalf("associations = %v, want one entry", detailed.Associations)
	}
	if detailed.Associations[0].Tag.Name != "PII" {
		t.Errorf("tag name = %q", detailed.Associations[0].Tag.Name)
	}
	if detailed.Associations[0].Selector.Type != SelectorTypeAllValues {
		t.Errorf("selector = %+v, want ALL_VALUES", detailed.Associations[0].Selector)
	}

	var names TagForPolicyAssociationListResponse
	if err := json.Unmarshal([]byte(`{"code":0,"names":["PII"]}`), &names); err != nil {
		t.Fatalf("unmarshal names: %v", err)
	}
	if len(names.Names) != 1 || names.Names[0] != "PII" {
		t.Errorf("names = %v, want [PII]", names.Names)
	}
}
