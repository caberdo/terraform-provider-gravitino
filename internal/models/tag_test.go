package models

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestTagValuesAssociateRequestSpecExample marshals the request exactly as
// components/examples/TagValuesAssociate of the Gravitino 2.0.0 tags.yaml does:
// a value-bearing entry carries both fields, a value-less entry omits value
// instead of sending null.
func TestTagValuesAssociateRequestSpecExample(t *testing.T) {
	const specExample = `{
  "tagsToAdd": [
    {"name": "my_tag1", "value": "finance"},
    {"name": "my_tag2"}
  ],
  "tagsToRemove": [
    {"name": "my_tag3", "value": "engineering"}
  ]
}`

	finance, engineering := "finance", "engineering"
	request := TagValuesAssociateRequest{
		TagsToAdd: []TagValue{
			{Name: "my_tag1", Value: &finance},
			{Name: "my_tag2"},
		},
		TagsToRemove: []TagValue{
			{Name: "my_tag3", Value: &engineering},
		},
	}

	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got, want interface{}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	if err := json.Unmarshal([]byte(specExample), &want); err != nil {
		t.Fatalf("unmarshal spec example: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("request = %s, want the spec's TagValuesAssociate example", encoded)
	}
}

// TestTagCreateRequestOmitsAllowedValuesByDefault guards the backward
// compatibility contract: a create request without allowed_values must stay the
// v1.3 payload, because a 1.3.x server rejects the unknown property.
func TestTagCreateRequestOmitsAllowedValuesByDefault(t *testing.T) {
	encoded, err := json.Marshal(TagCreateRequest{Name: "my_tag1", Comment: "This is my tag1", Properties: map[string]string{"key1": "value1"}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var body map[string]interface{}
	if err := json.Unmarshal(encoded, &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := body["allowedValues"]; ok {
		t.Errorf("request = %s, want no allowedValues field", encoded)
	}
}

// TestTagCreateRequestEmptyAllowedValues asserts the empty array survives: an
// empty allowed_values set means "the tag can only be assigned without a value",
// which is different from omitting the field.
func TestTagCreateRequestEmptyAllowedValues(t *testing.T) {
	empty := []string{}
	encoded, err := json.Marshal(TagCreateRequest{Name: "my_tag1", AllowedValues: &empty})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(encoded) != `{"name":"my_tag1","allowedValues":[]}` {
		t.Errorf("request = %s, want an empty allowedValues array", encoded)
	}
}

// TestTagAllowedValuesNullVsEmpty keeps the nullable-array distinction of the
// Tag schema: null means any value is allowed, [] means no value is allowed.
func TestTagAllowedValuesNullVsEmpty(t *testing.T) {
	var decoded Tag
	if err := json.Unmarshal([]byte(`{"name":"my_tag1","allowedValues":null}`), &decoded); err != nil {
		t.Fatalf("unmarshal null: %v", err)
	}
	if decoded.AllowedValues != nil {
		t.Errorf("allowedValues = %v, want nil for null", decoded.AllowedValues)
	}

	if err := json.Unmarshal([]byte(`{"name":"my_tag1","allowedValues":[]}`), &decoded); err != nil {
		t.Fatalf("unmarshal empty: %v", err)
	}
	if decoded.AllowedValues == nil || len(*decoded.AllowedValues) != 0 {
		t.Errorf("allowedValues = %v, want a pointer to an empty slice", decoded.AllowedValues)
	}
}
