package models

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestArticleUpdateRequests(t *testing.T) {
	tests := []struct {
		name   string
		update interface{}
		want   map[string]interface{}
	}{
		{
			name:   "title",
			update: NewUpdateArticleTitleRequest("Revenue guide"),
			want:   map[string]interface{}{"@type": "updateTitle", "newTitle": "Revenue guide"},
		},
		{
			name:   "body",
			update: NewUpdateArticleBodyRequest(ArticleBody{Format: ArticleFormatMarkdown, Content: "body"}),
			want:   map[string]interface{}{"@type": "updateBody", "newBody": ArticleBody{Format: ArticleFormatMarkdown, Content: "body"}},
		},
		{
			name:   "domains from nil",
			update: NewUpdateArticleDomainsRequest(nil),
			want:   map[string]interface{}{"@type": "updateDomains", "newDomains": []string{}},
		},
		{
			name:   "domains",
			update: NewUpdateArticleDomainsRequest([]string{"Finance"}),
			want:   map[string]interface{}{"@type": "updateDomains", "newDomains": []string{"Finance"}},
		},
		{
			name:   "status",
			update: NewUpdateArticleStatusRequest(ArticleStatusDraft),
			want:   map[string]interface{}{"@type": "updateStatus", "newStatus": ArticleStatusDraft},
		},
		{
			name:   "comment nil clears",
			update: NewUpdateArticleCommentRequest(nil),
			want:   map[string]interface{}{"@type": "updateComment", "newComment": (*string)(nil)},
		},
		{
			name:   "synonyms from nil",
			update: NewUpdateArticleSynonymsRequest(nil),
			want:   map[string]interface{}{"@type": "updateSynonyms", "newSynonyms": []string{}},
		},
		{
			name:   "source reference nil clears",
			update: NewUpdateArticleSourceReferenceRequest(nil),
			want:   map[string]interface{}{"@type": "updateSourceReference", "newSourceReference": (*string)(nil)},
		},
		{
			name:   "set property",
			update: NewSetArticlePropertyRequest("team", "finance"),
			want:   map[string]interface{}{"@type": "setProperty", "property": "team", "value": "finance"},
		},
		{
			name:   "remove property",
			update: NewRemoveArticlePropertyRequest("team"),
			want:   map[string]interface{}{"@type": "removeProperty", "property": "team"},
		},
		{
			name:   "add terms",
			update: NewAddArticleTermsRequest([]string{"net-revenue"}),
			want:   map[string]interface{}{"@type": "addTerms", "terms": []string{"net-revenue"}},
		},
		{
			name:   "remove terms",
			update: NewRemoveArticleTermsRequest([]string{"net-revenue"}),
			want:   map[string]interface{}{"@type": "removeTerms", "terms": []string{"net-revenue"}},
		},
		{
			name:   "add objects",
			update: NewAddArticleObjectsRequest([]ArticleObjectIdentifier{{Type: "TABLE", Namespace: []string{"sales"}, Name: "orders"}}),
			want: map[string]interface{}{"@type": "addObjects", "objects": []ArticleObjectIdentifier{
				{Type: "TABLE", Namespace: []string{"sales"}, Name: "orders"},
			}},
		},
		{
			name:   "remove objects",
			update: NewRemoveArticleObjectsRequest([]ArticleObjectIdentifier{{Type: "TABLE", Namespace: []string{"sales"}, Name: "orders"}}),
			want: map[string]interface{}{"@type": "removeObjects", "objects": []ArticleObjectIdentifier{
				{Type: "TABLE", Namespace: []string{"sales"}, Name: "orders"},
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := tt.update.(map[string]interface{})
			if !ok {
				t.Fatalf("update = %T, want map", tt.update)
			}
			if got["@type"] != tt.want["@type"] {
				t.Errorf("@type = %v, want %v", got["@type"], tt.want["@type"])
			}
			for key, want := range tt.want {
				if key == "@type" {
					continue
				}
				if !attrValuesEqual(got[key], want) {
					t.Errorf("%s = %#v, want %#v", key, got[key], want)
				}
			}
		})
	}
}

func attrValuesEqual(got, want interface{}) bool {
	switch want := want.(type) {
	case []string:
		gotValues, ok := got.([]string)
		if !ok || len(gotValues) != len(want) {
			return false
		}
		for i := range want {
			if gotValues[i] != want[i] {
				return false
			}
		}
		return true
	case ArticleBody:
		gotBody, ok := got.(ArticleBody)
		return ok && gotBody == want
	case []ArticleObjectIdentifier:
		gotObjects, ok := got.([]ArticleObjectIdentifier)
		if !ok || len(gotObjects) != len(want) {
			return false
		}
		for i := range want {
			if gotObjects[i].Type != want[i].Type || gotObjects[i].Name != want[i].Name {
				return false
			}
		}
		return true
	case *string:
		gotPointer, ok := got.(*string)
		return ok && gotPointer == nil && want == nil
	default:
		return got == want
	}
}

func TestArticleBodyConversions(t *testing.T) {
	ctx := context.Background()
	body := ArticleBody{Format: ArticleFormatHTML, Content: "<p>Revenue</p>"}

	api := ArticleBodyToAPI(ArticleBodyToTFSDK(body))
	if api != body {
		t.Errorf("round trip = %#v, want %#v", api, body)
	}
	if empty := ArticleBodyToAPI(nil); empty != (ArticleBody{}) {
		t.Errorf("nil body = %#v, want empty", empty)
	}

	value := ArticleBodyToObject(ctx, ArticleBodyToTFSDK(body), &diag.Diagnostics{})
	var diags diag.Diagnostics
	decoded := ArticleBodyFromObject(ctx, value, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if decoded == nil || decoded.Format.ValueString() != body.Format || decoded.Content.ValueString() != body.Content {
		t.Errorf("decoded = %#v", decoded)
	}

	if decoded := ArticleBodyFromObject(ctx, types.ObjectNull(ArticleBodyAttrTypes()), &diags); decoded != nil {
		t.Errorf("null object = %#v, want nil", decoded)
	}
	if decoded := ArticleBodyFromObject(ctx, types.ObjectUnknown(ArticleBodyAttrTypes()), &diags); decoded != nil {
		t.Errorf("unknown object = %#v, want nil", decoded)
	}
	if null := ArticleBodyToObject(ctx, nil, &diags); !null.IsNull() {
		t.Error("nil body must encode a null object")
	}
}

func TestArticleObjectConversions(t *testing.T) {
	ctx := context.Background()
	objects := []ArticleObjectIdentifier{
		{Type: "TABLE", Namespace: []string{"iceberg", "sales"}, Name: "orders"},
		{Type: "CATALOG", Namespace: []string{}, Name: "iceberg"},
	}

	value := ArticleObjectsToList(ctx, ArticleObjectsToTFSDK(objects), &diag.Diagnostics{})
	var diags diag.Diagnostics
	decoded := ArticleObjectsFromList(ctx, value, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	api := ArticleObjectsToAPI(decoded)
	if len(api) != len(objects) || ArticleObjectKey(api[0]) != ArticleObjectKey(objects[0]) {
		t.Errorf("round trip = %#v, want %#v", api, objects)
	}

	if result := ArticleObjectsFromList(ctx, types.ListNull(types.ObjectType{AttrTypes: ArticleObjectAttrTypes()}), &diags); result != nil {
		t.Errorf("null list = %#v, want nil", result)
	}
	if result := ArticleObjectsFromList(ctx, types.ListUnknown(types.ObjectType{AttrTypes: ArticleObjectAttrTypes()}), &diags); result != nil {
		t.Errorf("unknown list = %#v, want nil", result)
	}
	if result := ArticleObjectsToList(ctx, nil, &diags); !result.IsNull() {
		t.Error("nil slice must encode a null list")
	}

	// A nil namespace converts to a null list and back to no components.
	withNilNamespace := ArticleObjectsToTFSDK([]ArticleObjectIdentifier{{Type: "CATALOG", Name: "iceberg"}})
	if !withNilNamespace[0].Namespace.IsNull() {
		t.Errorf("nil namespace = %v, want null list", withNilNamespace[0].Namespace)
	}

	// Canonical type spelling makes the key stable for case-insensitive input.
	if ArticleObjectKey(ArticleObjectIdentifier{Type: "table", Namespace: []string{"sales"}, Name: "orders"}) !=
		ArticleObjectKey(ArticleObjectIdentifier{Type: "TABLE", Namespace: []string{"sales"}, Name: "orders"}) {
		t.Error("object key must canonicalise the type")
	}
}

func TestArticleTermConversions(t *testing.T) {
	ctx := context.Background()
	terms := []ArticleTerm{{Name: "net-revenue", Status: "APPROVED"}}

	value := ArticleTermsToList(ctx, ArticleTermsToTFSDK(terms), &diag.Diagnostics{})
	if len(value.Elements()) != 1 {
		t.Fatalf("terms = %d, want 1", len(value.Elements()))
	}
	if names := ArticleTermNames(terms); len(names) != 1 || names[0] != "net-revenue" {
		t.Errorf("names = %v", names)
	}
	if result := ArticleTermsToList(ctx, nil, &diag.Diagnostics{}); !result.IsNull() {
		t.Error("nil terms must encode a null list")
	}
}

func TestArticleOwnerToObject(t *testing.T) {
	ctx := context.Background()
	var diags diag.Diagnostics

	null := ArticleOwnerToObject(ctx, nil, &diags)
	if !null.IsNull() {
		t.Error("nil owner must encode a null object")
	}

	owner := ArticleOwnerToObject(ctx, &ArticleOwner{Name: "finance-team", Type: "group"}, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	attributes := owner.Attributes()
	if attributes["type"].(types.String).ValueString() != "GROUP" {
		t.Errorf("type = %v, want the canonical GROUP", attributes["type"])
	}
}

func TestArticleSummaryAttrTypes(t *testing.T) {
	typesMap := ArticleSummaryAttrTypes()
	for _, name := range []string{"name", "title", "status", "domains", "owner", "terms", "terms_has_more", "audit"} {
		if _, ok := typesMap[name]; !ok {
			t.Errorf("summary attr types are missing %q", name)
		}
	}
	if _, ok := typesMap["domains"].(types.SetType); !ok {
		t.Errorf("domains = %T, want a set", typesMap["domains"])
	}
	if objectType, ok := typesMap["owner"].(types.ObjectType); !ok {
		t.Errorf("owner = %T, want an object", typesMap["owner"])
	} else if !objectType.AttrTypes["name"].Equal(types.StringType) {
		t.Error("owner.name must be a string")
	}
}
