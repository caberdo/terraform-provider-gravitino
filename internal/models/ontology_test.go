package models

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func testOntologyDefinition() OntologyDefinition {
	description := "A customer"
	multiplicity := OntologyMultiplicityOneToOne
	roleName := "customer"
	return OntologyDefinition{
		AIContext:   json.RawMessage(`{"summary":"Sales"}`),
		Prefixes:    map[string]string{"ex": "https://example.com/"},
		Requires:    []string{"COUNT[Customer] > 0"},
		Annotations: map[string]json.RawMessage{"decimal": json.RawMessage(`1.234567890123456789`)},
		Ontology: []OntologyConcept{
			{
				Concept:     "Customer",
				Type:        OntologyConceptTypeEntity,
				Description: &description,
				Extends:     []string{"Party"},
				IdentifyBy:  []string{"id"},
				DerivedBy:   []string{"Customer == id"},
				Requires:    []string{"Customer.id != ''"},
				IRI:         stringOrNil("https://example.com/Customer"),
				Annotations: map[string]json.RawMessage{"source": json.RawMessage(`"ossie"`)},
				Relationships: []OntologyRelationship{
					{
						Name:         "id",
						Multiplicity: &multiplicity,
						Description:  &description,
						Verbalizes:   []string{"{Customer} is identified by {CustomerId}"},
						DerivedBy:    []string{"id == id"},
						Requires:     []string{"id != ''"},
						IRI:          stringOrNil("https://example.com/Customer/id"),
						Annotations:  map[string]json.RawMessage{"kind": json.RawMessage(`true`)},
						Roles:        []OntologyRole{{Concept: "CustomerId", Name: &roleName, Annotations: map[string]json.RawMessage{"x": json.RawMessage(`1`)}}},
					},
				},
			},
		},
	}
}

func testMappingDefinition() OntologyMappingDefinition {
	expression := "RUNWAY.airport_code"
	return OntologyMappingDefinition{
		ConceptMappings: []OntologyConceptMapping{
			{
				Concept: "Runway",
				ObjectMappings: []OntologyObjectMapping{
					{
						Concept:    "Runway",
						Expression: &expression,
						ReferentMappings: []OntologyReferentMapping{
							{Relationship: "airport", ReferentMappings: []OntologyReferentMapping{{Relationship: "code", Expression: &expression}}},
						},
					},
				},
				LinkMappings: []OntologyLinkMapping{
					{
						ObjectMapping: OntologyObjectMapping{ReferentMappings: []OntologyReferentMapping{{Relationship: "code", Expression: &expression}}},
						Relationship:  &expression,
						Children: []OntologyLinkMapping{
							{ObjectMapping: OntologyObjectMapping{Concept: "RunwayLength", Expression: &expression}},
						},
					},
				},
			},
		},
		NonportableExtensions: []OntologyMappingExtension{
			{VendorName: "vendor", Data: map[string]json.RawMessage{"flag": json.RawMessage(`{"nested":true}`)}},
		},
	}
}

func TestOntologyDefinitionTFSDKRoundTrip(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics

	definition := testOntologyDefinition()
	obj := OntologyDefinitionToObject(ctx, &definition, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	decoded := OntologyDefinitionFromObject(ctx, obj, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	want, _ := json.Marshal(definition)
	got, err := json.Marshal(decoded)
	if err != nil {
		t.Fatalf("failed to marshal the decoded definition: %v", err)
	}
	if string(want) != string(got) {
		t.Fatalf("round trip changed the definition:\n want %s\n  got %s", want, got)
	}
}

func TestOntologyDefinitionFromObjectHandlesNullAndUnknown(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics

	if got := OntologyDefinitionFromObject(ctx, types.ObjectNull(OntologyDefinitionAttrTypes()), &diags); got != nil {
		t.Fatalf("a null object must yield nil, got %v", got)
	}
	if got := OntologyDefinitionFromObject(ctx, types.ObjectUnknown(OntologyDefinitionAttrTypes()), &diags); got != nil {
		t.Fatalf("an unknown object must yield nil, got %v", got)
	}
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
}

func TestOntologyAnnotationsAcceptEveryJSONValue(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics

	definition := testOntologyDefinition()
	definition.Annotations = map[string]json.RawMessage{
		"text":   json.RawMessage(`"a string"`),
		"number": json.RawMessage(`12.5`),
		"object": json.RawMessage(`{"k":[1,2,3]}`),
		"array":  json.RawMessage(`[true,null]`),
	}
	obj := OntologyDefinitionToObject(ctx, &definition, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	var model OntologyDefinitionTFSDK
	if diags := obj.As(ctx, &model, basetypes.ObjectAsOptions{}); diags.HasError() {
		t.Fatalf("failed to decode the definition: %v", diags)
	}
	for key, want := range definition.Annotations {
		element, ok := model.Annotations.Elements()[key]
		if !ok {
			t.Fatalf("missing annotation %q", key)
		}
		value, ok := element.(jsontypes.Normalized)
		if !ok {
			t.Fatalf("annotation %q = %T, want jsontypes.Normalized", key, element)
		}
		if value.ValueString() != string(want) {
			t.Errorf("annotation %q = %q, want %q", key, value.ValueString(), string(want))
		}
	}
}

func TestOntologyReferentMappingsJSON(t *testing.T) {
	encoded, err := OntologyReferentMappingsToJSON([]OntologyReferentMapping{
		{Relationship: "airport", ReferentMappings: []OntologyReferentMapping{{Relationship: "code", Expression: stringOrNil("AIRPORT.code")}}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	decoded, err := OntologyReferentMappingsFromJSON(encoded)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(decoded) != 1 || decoded[0].Relationship != "airport" || len(decoded[0].ReferentMappings) != 1 {
		t.Fatalf("unexpected round trip: %v", decoded)
	}

	if encoded, err := OntologyReferentMappingsToJSON(nil); err != nil || encoded != "" {
		t.Fatalf("an empty subtree must encode as empty text, got %q (%v)", encoded, err)
	}
	if decoded, err := OntologyReferentMappingsFromJSON(""); err != nil || decoded != nil {
		t.Fatalf("empty text must decode to nil, got %v (%v)", decoded, err)
	}
	if _, err := OntologyReferentMappingsFromJSON("not json"); err == nil {
		t.Fatal("expected invalid JSON to be rejected")
	}
}

func TestOntologyLinkMappingsJSON(t *testing.T) {
	relationship := "length"
	encoded, err := OntologyLinkMappingsToJSON([]OntologyLinkMapping{
		{
			ObjectMapping: OntologyObjectMapping{Concept: "Runway", Expression: stringOrNil("RUNWAY.id")},
			Relationship:  &relationship,
			Children: []OntologyLinkMapping{
				{ObjectMapping: OntologyObjectMapping{Concept: "RunwayLength", Expression: stringOrNil("RUNWAY.length")}},
			},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := OntologyLinkMappingsFromJSON(encoded); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := OntologyLinkMappingsFromJSON("{}"); err == nil {
		t.Fatal("expected a JSON object to be rejected as child list")
	}
}

func TestOntologyMappingDefinitionTFSDKRoundTrip(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics

	definition := testMappingDefinition()
	obj := OntologyMappingDefinitionToObject(ctx, &definition, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	decoded := OntologyMappingDefinitionFromObject(ctx, obj, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	want, _ := json.Marshal(definition)
	got, err := json.Marshal(decoded)
	if err != nil {
		t.Fatalf("failed to marshal the decoded definition: %v", err)
	}
	if string(want) != string(got) {
		t.Fatalf("round trip changed the definition:\n want %s\n  got %s", want, got)
	}
	if len(decoded.ConceptMappings) != 1 || len(decoded.ConceptMappings[0].LinkMappings[0].Children) != 1 {
		t.Fatalf("the recursive children must survive: %v", decoded)
	}
}

// TestOntologyMappingDefinitionRejectsIncompleteMappings covers the API's anyOf
// rules for concept and object mappings.
func TestOntologyMappingDefinitionRejectsIncompleteMappings(t *testing.T) {
	ctx := context.Background()

	objectMappingTypes := types.ObjectType{AttrTypes: OntologyObjectMappingAttrTypes()}
	conceptMappingTypes := types.ObjectType{AttrTypes: OntologyConceptMappingAttrTypes()}
	nullObjectMappings := types.ListNull(objectMappingTypes)
	nullLinkMappings := types.ListNull(types.ObjectType{AttrTypes: OntologyLinkMappingAttrTypes()})

	conceptWithoutMappings := types.ObjectValueMust(OntologyConceptMappingAttrTypes(), map[string]attr.Value{
		"concept":         types.StringValue("Runway"),
		"object_mappings": nullObjectMappings,
		"link_mappings":   nullLinkMappings,
	})
	emptyObjectMapping := types.ObjectValueMust(OntologyObjectMappingAttrTypes(), map[string]attr.Value{
		"concept":           types.StringValue("Runway"),
		"expression":        types.StringNull(),
		"referent_mappings": jsontypes.NewNormalizedNull(),
	})
	conceptWithEmptyObjectMapping := types.ObjectValueMust(OntologyConceptMappingAttrTypes(), map[string]attr.Value{
		"concept":         types.StringValue("Runway"),
		"object_mappings": types.ListValueMust(objectMappingTypes, []attr.Value{emptyObjectMapping}),
		"link_mappings":   nullLinkMappings,
	})

	for _, tc := range []struct {
		name            string
		conceptMappings types.List
	}{
		{name: "concept mapping without mappings", conceptMappings: types.ListValueMust(conceptMappingTypes, []attr.Value{conceptWithoutMappings})},
		{name: "object mapping without expression or referents", conceptMappings: types.ListValueMust(conceptMappingTypes, []attr.Value{conceptWithEmptyObjectMapping})},
	} {
		definition := OntologyMappingDefinitionTFSDK{
			ConceptMappings:       tc.conceptMappings,
			NonportableExtensions: types.ListNull(types.ObjectType{AttrTypes: OntologyMappingExtensionAttrTypes()}),
		}
		obj, diags := types.ObjectValueFrom(ctx, OntologyMappingDefinitionAttrTypes(), definition)
		if diags.HasError() {
			t.Fatalf("%s: failed to build the object: %v", tc.name, diags)
		}
		var decodeDiags diag.Diagnostics
		if got := OntologyMappingDefinitionFromObject(ctx, obj, &decodeDiags); got != nil {
			t.Errorf("%s: expected nil, got %v", tc.name, got)
		}
		if !decodeDiags.HasError() {
			t.Errorf("%s: expected a diagnostic", tc.name)
		}
	}
}

func TestOntologyUpdateRequests(t *testing.T) {
	comment := "hello"
	cases := []struct {
		update interface{}
		want   map[string]interface{}
	}{
		{NewRenameOntologyRequest("new"), map[string]interface{}{"@type": "rename", "newName": "new"}},
		{NewUpdateOntologyCommentRequest(&comment), map[string]interface{}{"@type": "updateComment", "newComment": &comment}},
		{NewSetOntologyPropertyRequest("k", "v"), map[string]interface{}{"@type": "setProperty", "property": "k", "value": "v"}},
		{NewRemoveOntologyPropertyRequest("k"), map[string]interface{}{"@type": "removeProperty", "property": "k"}},
		{NewRenameOntologyMappingRequest("new"), map[string]interface{}{"@type": "rename", "newName": "new"}},
		{NewUpdateOntologyMappingCommentRequest(nil), map[string]interface{}{"@type": "updateComment", "newComment": nil}},
		{NewSetOntologyMappingPropertyRequest("k", "v"), map[string]interface{}{"@type": "setProperty", "property": "k", "value": "v"}},
		{NewRemoveOntologyMappingPropertyRequest("k"), map[string]interface{}{"@type": "removeProperty", "property": "k"}},
	}
	for _, tc := range cases {
		got, ok := tc.update.(map[string]interface{})
		if !ok {
			t.Fatalf("update = %T, want map", tc.update)
		}
		if len(got) != len(tc.want) {
			t.Errorf("update = %v, want %v", got, tc.want)
		}
		for key, want := range tc.want {
			if want == nil {
				// A cleared comment is an explicit JSON null: the map holds a
				// nil *string, which is not the nil interface.
				if ptr, ok := got[key].(*string); !ok || ptr != nil {
					t.Errorf("update[%q] = %v, want a nil *string", key, got[key])
				}
				continue
			}
			if got[key] != want {
				t.Errorf("update[%q] = %v, want %v", key, got[key], want)
			}
		}
	}

	definitionUpdate, ok := NewReplaceOntologyDefinitionRequest(testOntologyDefinition()).(map[string]interface{})
	if !ok || definitionUpdate["@type"] != "replaceDefinition" {
		t.Errorf("unexpected definition update: %v", definitionUpdate)
	}
	mappingUpdate, ok := NewReplaceOntologyMappingDefinitionRequest(testMappingDefinition()).(map[string]interface{})
	if !ok || mappingUpdate["@type"] != "replaceDefinition" {
		t.Errorf("unexpected mapping definition update: %v", mappingUpdate)
	}
}
