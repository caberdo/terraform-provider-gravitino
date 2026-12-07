package semantic_model_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/models/modeltest"
	semanticmodel "github.com/gravitino/terraform-provider-gravitino/internal/resources/semantic_model"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func newOssieResource(t *testing.T, serverURL string) *semanticmodel.SemanticModelOssieResource {
	t.Helper()
	c, err := client.New(serverURL, nil)
	if err != nil {
		t.Fatalf("client.New() error = %v", err)
	}
	r := semanticmodel.NewOssie().(*semanticmodel.SemanticModelOssieResource)
	r.SetClient(c)
	return r
}

func ossieSchema(t *testing.T, r *semanticmodel.SemanticModelOssieResource) rschema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

const testOssieDocument = `version: "0.2.0.dev0"
name: sales_model
datasets:
  - name: orders
    source: sales.mart.orders
    fields: []
`

func ossieCreateModel(t *testing.T) models.SemanticModelOssieResourceTFModel {
	t.Helper()
	return models.SemanticModelOssieResourceTFModel{
		ID:          types.StringUnknown(),
		Metalake:    types.StringValue("ml"),
		Catalog:     types.StringValue("sales"),
		Schema:      types.StringValue("mart"),
		Document:    types.StringValue(testOssieDocument),
		Format:      types.StringValue("yaml"),
		Name:        types.StringUnknown(),
		Comment:     types.StringUnknown(),
		Definition:  types.ObjectUnknown(models.SemanticModelDefinitionAttrTypes()),
		Properties:  types.MapUnknown(types.StringType),
		Revision:    types.Int64Unknown(),
		Status:      types.StringUnknown(),
		PublishedBy: types.StringUnknown(),
		PublishedAt: types.StringUnknown(),
		Audit:       types.ObjectUnknown(models.AuditAttrTypes),
	}
}

func ossieStateModel(t *testing.T, ctx context.Context) models.SemanticModelOssieResourceTFModel {
	t.Helper()
	state := ossieCreateModel(t)
	state.ID = types.StringValue("ml.sales.mart.sales_model")
	state.Name = types.StringValue("sales_model")
	state.Comment = types.StringValue("Governed sales definitions")
	state.Definition = definitionValue(t, ctx, testResponseDefinition())
	state.Properties = types.MapValueMust(types.StringType, map[string]attr.Value{
		"ossie-version": types.StringValue("0.2.0.dev0"),
	})
	state.Revision = types.Int64Value(2)
	state.Status = types.StringValue(models.SemanticModelStatusPublished)
	state.PublishedBy = types.StringValue("gravitino")
	state.PublishedAt = types.StringValue("2026-01-02T00:00:00Z")
	audit, auditDiags := models.AuditToObjectValue(ctx, testAudit())
	if auditDiags.HasError() {
		t.Fatalf("failed to build audit: %v", auditDiags)
	}
	state.Audit = audit
	return state
}

func TestSemanticModelOssieResourceMetadata(t *testing.T) {
	var resp resource.MetadataResponse
	semanticmodel.NewOssie().Metadata(context.Background(), resource.MetadataRequest{}, &resp)
	if resp.TypeName != "gravitino_semantic_model_ossie" {
		t.Errorf("type name = %q, want gravitino_semantic_model_ossie", resp.TypeName)
	}
}

func TestSemanticModelOssieResourceSchema(t *testing.T) {
	schemaObj := ossieSchema(t, newOssieResource(t, "http://127.0.0.1:1"))

	if !strings.Contains(schemaObj.Description, "Requires Gravitino >= 2.0.0") {
		t.Errorf("resource description must name the version gate, got %q", schemaObj.Description)
	}
	document := schemaObj.Attributes["document"].(rschema.StringAttribute)
	if !document.Required || len(document.PlanModifiers) == 0 {
		t.Error("document must be required and force a replacement")
	}
	format := schemaObj.Attributes["format"].(rschema.StringAttribute)
	if format.Default == nil || len(format.Validators) == 0 {
		t.Error("format must default to yaml and enforce yaml/json")
	}
	for _, name := range []string{"name", "comment", "definition", "properties", "revision", "status", "published_by", "published_at", "audit"} {
		attribute, ok := schemaObj.Attributes[name]
		if !ok {
			t.Errorf("schema is missing %q", name)
			continue
		}
		if !attribute.IsComputed() {
			t.Errorf("%s must be computed", name)
		}
	}
}

func TestSemanticModelOssieResourceModelsMatchSchema(t *testing.T) {
	resp := &resource.SchemaResponse{}
	semanticmodel.NewOssie().Schema(context.Background(), resource.SchemaRequest{}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", resp.Diagnostics)
	}
	modeltest.AssertSchemaMatches(t, models.SemanticModelOssieResourceTFModel{}, resp.Schema.Attributes, resp.Schema.Blocks)
}

func TestSemanticModelOssieResourceCreate(t *testing.T) {
	ctx := context.Background()
	var (
		received  []byte
		mediaType string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models/ossie" {
			http.NotFound(w, r)
			return
		}
		mediaType = r.Header.Get("Content-Type")
		received, _ = io.ReadAll(r.Body)
		writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: testSemanticModel("sales_model")})
	}))
	defer server.Close()

	r := newOssieResource(t, server.URL)
	schemaObj := ossieSchema(t, r)
	plan := ossieCreateModel(t)
	raw := objectToRaw(t, ctx, schemaObj, plan)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: schemaObj, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}

	if string(received) != testOssieDocument {
		t.Errorf("import body was re-encoded\n got: %q\nwant: %q", string(received), testOssieDocument)
	}
	if mediaType != client.SemanticModelOssieYAML {
		t.Errorf("Content-Type = %q, want %q", mediaType, client.SemanticModelOssieYAML)
	}

	var state models.SemanticModelOssieResourceTFModel
	if diags := resp.State.Get(ctx, &state); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	if state.Name.ValueString() != "sales_model" {
		t.Errorf("name = %q, want sales_model", state.Name.ValueString())
	}
	if state.ID.ValueString() != "ml.sales.mart.sales_model" {
		t.Errorf("id = %q, want ml.sales.mart.sales_model", state.ID.ValueString())
	}
	if state.Definition.IsNull() {
		t.Error("definition must be read from the imported model")
	}
}

// TestSemanticModelOssieResourceCreateJSON proves the format selects the JSON
// media type.
func TestSemanticModelOssieResourceCreateJSON(t *testing.T) {
	ctx := context.Background()
	mediaType := ""

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaType = r.Header.Get("Content-Type")
		writeJSON(w, models.SemanticModelResponse{Code: 0, SemanticModel: testSemanticModel("sales_model")})
	}))
	defer server.Close()

	r := newOssieResource(t, server.URL)
	schemaObj := ossieSchema(t, r)
	plan := ossieCreateModel(t)
	plan.Format = types.StringValue("json")
	plan.Document = types.StringValue(`{"version":"0.2.0.dev0","name":"sales_model","datasets":[]}`)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: schemaObj, Raw: objectToRaw(t, ctx, schemaObj, plan)}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create diagnostics: %v", resp.Diagnostics)
	}
	if mediaType != client.SemanticModelOssieJSON {
		t.Errorf("Content-Type = %q, want %q", mediaType, client.SemanticModelOssieJSON)
	}
}

func TestSemanticModelOssieResourceReadNotFound(t *testing.T) {
	ctx := context.Background()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, models.ErrorResponse{Code: 1003, Type: "NoSuchSemanticModelException", Message: "Semantic Model does not exist"})
	}))
	defer server.Close()

	r := newOssieResource(t, server.URL)
	schemaObj := ossieSchema(t, r)
	state := ossieStateModel(t, ctx)
	raw := objectToRaw(t, ctx, schemaObj, state)

	resp := &resource.ReadResponse{State: tfsdk.State{Schema: schemaObj, Raw: raw}}
	r.Read(ctx, resource.ReadRequest{State: tfsdk.State{Schema: schemaObj, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read diagnostics: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("a 404 must remove the resource from state")
	}
}

func TestSemanticModelOssieResourceDelete(t *testing.T) {
	ctx := context.Background()
	called := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/api/metalakes/ml/catalogs/sales/schemas/mart/semantic-models/sales_model" {
			http.NotFound(w, r)
			return
		}
		called = true
		writeJSON(w, models.DropResponse{Code: 0, Dropped: true})
	}))
	defer server.Close()

	r := newOssieResource(t, server.URL)
	schemaObj := ossieSchema(t, r)
	state := ossieStateModel(t, ctx)
	raw := objectToRaw(t, ctx, schemaObj, state)

	resp := &resource.DeleteResponse{State: tfsdk.State{Schema: schemaObj, Raw: raw}}
	r.Delete(ctx, resource.DeleteRequest{State: tfsdk.State{Schema: schemaObj, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("delete diagnostics: %v", resp.Diagnostics)
	}
	if !called {
		t.Error("the drop request was not sent")
	}
}

func TestSemanticModelOssieResourceImportState(t *testing.T) {
	ctx := context.Background()
	schemaObj := ossieSchema(t, newOssieResource(t, "http://127.0.0.1:1"))

	for _, testCase := range []struct {
		id        string
		wantName  string
		expectErr bool
	}{
		{id: "ml.sales.mart.sales_model", wantName: "sales_model"},
		{id: "ml.sales", expectErr: true},
	} {
		raw, err := types.ObjectNull(objectType(t, schemaObj).AttributeTypes()).ToTerraformValue(ctx)
		if err != nil {
			t.Fatalf("failed to build empty state: %v", err)
		}
		resp := &resource.ImportStateResponse{State: tfsdk.State{Schema: schemaObj, Raw: raw}}
		r := newOssieResource(t, "http://127.0.0.1:1")
		r.ImportState(ctx, resource.ImportStateRequest{ID: testCase.id}, resp)

		if testCase.expectErr {
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error for import id %q", testCase.id)
			}
			continue
		}
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected error for import id %q: %v", testCase.id, resp.Diagnostics)
		}
		var name types.String
		if diags := resp.State.GetAttribute(ctx, path.Root("name"), &name); diags.HasError() {
			t.Fatalf("failed to read name: %v", diags)
		}
		if name.ValueString() != testCase.wantName {
			t.Errorf("name = %q, want %q", name.ValueString(), testCase.wantName)
		}
	}
}

func TestSemanticModelOssieResourceRejectedBeforeGravitino200(t *testing.T) {
	ctx := context.Background()
	called := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/version" {
			writeJSON(w, models.VersionResponse{Code: 0, Version: models.Version{Version: "1.3.1"}})
			return
		}
		called = true
		http.NotFound(w, r)
	}))
	defer server.Close()

	r := newOssieResource(t, server.URL)
	_, _ = r.Client.ResolveServerVersion(ctx)
	schemaObj := ossieSchema(t, r)
	plan := ossieCreateModel(t)

	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: schemaObj, Raw: objectToRaw(t, ctx, schemaObj, plan)}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic")
	}
	if !diagnosticsContain(resp.Diagnostics, "requires Gravitino >= 2.0.0") {
		t.Errorf("diagnostics = %v, want the 2.0.0 gate", resp.Diagnostics)
	}
	if called {
		t.Error("no API request may be sent to an unsupported server")
	}
}

// objectToRaw converts a resource model into the tftypes value Terraform Core
// passes through the framework request.
func objectToRaw[T any](t *testing.T, ctx context.Context, schemaObj rschema.Schema, model T) tftypes.Value {
	t.Helper()
	object, diags := types.ObjectValueFrom(ctx, objectType(t, schemaObj).AttributeTypes(), model)
	if diags.HasError() {
		t.Fatalf("failed to build object: %v", diags)
	}
	raw, err := object.ToTerraformValue(ctx)
	if err != nil {
		t.Fatalf("failed to convert object: %v", err)
	}
	return raw
}

// diagnosticsContain reports whether any diagnostic summary or detail contains
// want.
func diagnosticsContain(diags diag.Diagnostics, want string) bool {
	for _, diagnostic := range diags {
		if strings.Contains(diagnostic.Summary(), want) || strings.Contains(diagnostic.Detail(), want) {
			return true
		}
	}
	return false
}
