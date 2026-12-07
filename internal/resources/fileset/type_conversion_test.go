package fileset_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	res "github.com/gravitino/terraform-provider-gravitino/internal/resources/fileset"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The payloads below follow the v2.0.0 OpenAPI spec: the FilesetResponse
// example of docs/open-api/filesets.yaml and the spec's own
// UpdateFilesetTypeRequest example ({"@type": "updateType", "newType": "..."}).

const specFilesetTypeVersion200 = `{"code":0,"version":{"version":"2.0.0","compileDate":"2026-01-01","gitCommit":"abc"}}`

func specFilesetResponseWithType(name, filesetType string) string {
	return `{"code": 0, "fileset": {
		"name": "` + name + `",
		"type": "` + filesetType + `",
		"comment": "This is a comment",
		"storageLocation": "s3://bucket/path",
		"properties": {"key1": "value1", "key2": "value2"}
	}}`
}

// unitFilesetVersionServer serves GET /api/version with the given version and
// records every request path.
type unitFilesetVersionRecorder struct {
	mu      sync.Mutex
	methods []string
	paths   []string
	bodies  []string
}

func (rec *unitFilesetVersionRecorder) record(r *http.Request) string {
	raw, _ := io.ReadAll(r.Body)
	rec.mu.Lock()
	defer rec.mu.Unlock()
	rec.methods = append(rec.methods, r.Method)
	rec.paths = append(rec.paths, r.URL.Path)
	rec.bodies = append(rec.bodies, string(raw))
	return string(raw)
}

func (rec *unitFilesetVersionRecorder) requests() []string {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return append([]string(nil), rec.paths...)
}

func (rec *unitFilesetVersionRecorder) requestBodies() ([]string, []string) {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return append([]string(nil), rec.methods...), append([]string(nil), rec.bodies...)
}

func unitFilesetModifyPlan(t *testing.T, r *res.FilesetResource, s resourceSchema.Schema, state, plan res.FilesetResourceModel) *resource.ModifyPlanResponse {
	t.Helper()

	resp := &resource.ModifyPlanResponse{Plan: unitFilesetPlan(t, s, plan)}
	r.ModifyPlan(context.Background(), resource.ModifyPlanRequest{
		Plan:  unitFilesetPlan(t, s, plan),
		State: unitFilesetState(t, s, state),
	}, resp)
	return resp
}

func unitFilesetTypeState(t *testing.T, s resourceSchema.Schema, filesetType string) res.FilesetResourceModel {
	t.Helper()

	state := unitFilesetModel(t, s)
	state.Comment = types.StringValue("This is a comment")
	state.Type = types.StringValue(filesetType)
	state.StorageLocation = types.StringValue("s3://bucket/path")
	state.Properties = types.MapValueMust(types.StringType, map[string]attr.Value{
		"key1": types.StringValue("value1"),
		"key2": types.StringValue("value2"),
	})
	return state
}

func unitFilesetReplacesPath(resp *resource.ModifyPlanResponse, name string) bool {
	for _, p := range resp.RequiresReplace {
		if p.String() == name {
			return true
		}
	}
	return false
}

func unitFilesetHasWarning(resp *resource.ModifyPlanResponse, substr string) bool {
	for _, d := range resp.Diagnostics.Warnings() {
		if strings.Contains(d.Summary(), substr) || strings.Contains(d.Detail(), substr) {
			return true
		}
	}
	return false
}

// TestFilesetResourceModifyPlanConvertsTypeInPlaceOn200 proves that a type
// change on Gravitino 2.0.0 is planned in place: no attribute forces a
// replacement, so Terraform keeps the fileset.
func TestFilesetResourceModifyPlanConvertsTypeInPlaceOn200(t *testing.T) {
	for _, tc := range []struct{ from, to string }{
		{from: "managed", to: "external"},
		{from: "external", to: "managed"},
	} {
		t.Run(tc.from+"_to_"+tc.to, func(t *testing.T) {
			rec := &unitFilesetVersionRecorder{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rec.record(r)
				w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
				if r.URL.Path == "/api/version" {
					_, _ = w.Write([]byte(specFilesetTypeVersion200))
					return
				}
				http.NotFound(w, r)
			}))
			defer server.Close()

			r := unitFilesetResource(t, server.URL)
			s := unitFilesetSchema(t, r)

			state := unitFilesetTypeState(t, s, tc.from)
			plan := state
			plan.Type = types.StringValue(tc.to)

			resp := unitFilesetModifyPlan(t, r, s, state, plan)
			if resp.Diagnostics.HasError() {
				t.Fatalf("modify plan diagnostics: %v", resp.Diagnostics)
			}
			if unitFilesetReplacesPath(resp, "type") {
				t.Errorf("a %s -> %s change on Gravitino 2.0.0 must not force a replacement", tc.from, tc.to)
			}
			if len(resp.RequiresReplace) != 0 {
				t.Errorf("no attribute must force a replacement, got %v", resp.RequiresReplace)
			}
		})
	}
}

// TestFilesetResourceModifyPlanReplacesTypeOnOlderServer proves that a server
// without the updateType request still plans the replacement, and that the plan
// explains why.
func TestFilesetResourceModifyPlanReplacesTypeOnOlderServer(t *testing.T) {
	for _, version := range []string{"1.1.1", "1.2.1", "1.3.0", "1.3.1"} {
		t.Run(version, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
				if r.URL.Path == "/api/version" {
					_, _ = w.Write([]byte(`{"code":0,"version":{"version":"` + version + `"}}`))
					return
				}
				http.NotFound(w, r)
			}))
			defer server.Close()

			r := unitFilesetResource(t, server.URL)
			s := unitFilesetSchema(t, r)

			state := unitFilesetTypeState(t, s, "managed")
			plan := state
			plan.Type = types.StringValue("external")

			resp := unitFilesetModifyPlan(t, r, s, state, plan)
			if resp.Diagnostics.HasError() {
				t.Fatalf("modify plan diagnostics: %v", resp.Diagnostics)
			}
			if !unitFilesetReplacesPath(resp, "type") {
				t.Fatalf("a type change on Gravitino %s must force a replacement, got %v", version, resp.RequiresReplace)
			}
			if !unitFilesetHasWarning(resp, "Gravitino >= 2.0.0") {
				t.Errorf("the replacement must explain that the in-place conversion requires Gravitino >= 2.0.0, got %v", resp.Diagnostics.Warnings())
			}
			if !unitFilesetHasWarning(resp, version) {
				t.Errorf("the warning must name the server version %q, got %v", version, resp.Diagnostics.Warnings())
			}
		})
	}
}

// TestFilesetResourceModifyPlanTypeUnchanged sends no request and forces no
// replacement when the type does not change: the version is only resolved when
// the attribute actually changes.
func TestFilesetResourceModifyPlanTypeUnchanged(t *testing.T) {
	rec := &unitFilesetVersionRecorder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			_, _ = w.Write([]byte(specFilesetTypeVersion200))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	r := unitFilesetResource(t, server.URL)
	s := unitFilesetSchema(t, r)

	state := unitFilesetTypeState(t, s, "managed")
	plan := state
	plan.Comment = types.StringValue("new comment")

	resp := unitFilesetModifyPlan(t, r, s, state, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("modify plan diagnostics: %v", resp.Diagnostics)
	}
	if len(resp.RequiresReplace) != 0 {
		t.Errorf("an unchanged type must not force a replacement, got %v", resp.RequiresReplace)
	}
	if got := rec.requests(); len(got) != 0 {
		t.Errorf("an unchanged type must not resolve the version, got requests %v", got)
	}
}

// TestFilesetResourceModifyPlanUnknownVersionPlansInPlace keeps the fileset when
// the server version cannot be detected: a blocked version endpoint must not
// turn a conversion the server may serve into a destroy-and-recreate. The plan
// warns instead, and Update names the required version when the server turns out
// to be too old.
func TestFilesetResourceModifyPlanUnknownVersionPlansInPlace(t *testing.T) {
	rec := &unitFilesetVersionRecorder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		http.NotFound(w, r)
	}))
	defer server.Close()

	r := unitFilesetResource(t, server.URL)
	s := unitFilesetSchema(t, r)

	state := unitFilesetTypeState(t, s, "managed")
	plan := state
	plan.Type = types.StringValue("external")

	resp := unitFilesetModifyPlan(t, r, s, state, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("modify plan diagnostics: %v", resp.Diagnostics)
	}
	if len(resp.RequiresReplace) != 0 {
		t.Errorf("an undetected version must plan the change in place, got %v", resp.RequiresReplace)
	}
	if !unitFilesetHasWarning(resp, "Gravitino >= 2.0.0") {
		t.Errorf("the plan must name the required version, got %v", resp.Diagnostics.Warnings())
	}
	if len(rec.requests()) != 1 || rec.requests()[0] != "/api/version" {
		t.Errorf("expected exactly one version probe, got %v", rec.requests())
	}
}

// TestFilesetResourceUpdateConvertsTypeInPlace drives the full 2.0.0 path: a
// type change that ModifyPlan leaves in place is sent as one updateType request,
// the server response is merged into state, and storage_location, properties and
// the identity are untouched by the conversion.
func TestFilesetResourceUpdateConvertsTypeInPlace(t *testing.T) {
	for _, tc := range []struct{ from, to string }{
		{from: "managed", to: "external"},
		{from: "external", to: "managed"},
	} {
		t.Run(tc.from+"_to_"+tc.to, func(t *testing.T) {
			rec := &unitFilesetVersionRecorder{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := rec.record(r)
				w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")

				switch {
				case r.URL.Path == "/api/version":
					_, _ = w.Write([]byte(specFilesetTypeVersion200))
				case r.Method == http.MethodPut && r.URL.Path == "/api/metalakes/my_metalake/catalogs/my_catalog/schemas/my_schema/filesets/fileset1":
					// Apply the spec's updateType example, as the server does.
					var req models.FilesetUpdateRequest
					if err := json.Unmarshal([]byte(body), &req); err != nil {
						t.Errorf("invalid update payload %q: %v", body, err)
					}
					_, _ = w.Write([]byte(specFilesetResponseWithType("fileset1", tc.to)))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			r := unitFilesetResource(t, server.URL)
			s := unitFilesetSchema(t, r)

			state := unitFilesetTypeState(t, s, tc.from)
			plan := state
			plan.Type = types.StringValue(tc.to)
			plan.Audit = types.ObjectUnknown(res.AuditAttrTypes)
			plan.ID = types.StringUnknown()

			// The plan modifier runs first, exactly as Terraform Core drives it.
			planResp := unitFilesetModifyPlan(t, r, s, state, plan)
			if planResp.Diagnostics.HasError() {
				t.Fatalf("modify plan diagnostics: %v", planResp.Diagnostics)
			}
			if len(planResp.RequiresReplace) != 0 {
				t.Fatalf("Gravitino 2.0.0 must apply the conversion in place, got %v", planResp.RequiresReplace)
			}

			resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
			r.Update(context.Background(), resource.UpdateRequest{
				Plan:  unitFilesetPlan(t, s, plan),
				State: unitFilesetState(t, s, state),
			}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("update diagnostics: %v", resp.Diagnostics)
			}

			methods, bodies := rec.requestBodies()
			putBody := ""
			for i, method := range methods {
				if method == http.MethodPut {
					putBody = bodies[i]
				}
				if method == http.MethodPost || method == http.MethodDelete {
					t.Errorf("an in-place conversion must not recreate the fileset, got %s %s", method, rec.requests()[i])
				}
			}
			unitAssertJSONUpdatesEqual(t, []string{
				`{"@type": "updateType", "newType": "` + tc.to + `"}`,
			}, putBody)

			var got res.FilesetResourceModel
			if d := resp.State.Get(context.Background(), &got); d.HasError() {
				t.Fatalf("state: %v", d)
			}
			if got.Type.ValueString() != tc.to {
				t.Errorf("type = %q, want %q", got.Type.ValueString(), tc.to)
			}
			// The conversion changes neither the storage location, the
			// properties nor the identity.
			if got.StorageLocation.ValueString() != "s3://bucket/path" {
				t.Errorf("storage_location = %q, want the configured value", got.StorageLocation.ValueString())
			}
			props := map[string]string{}
			if d := got.Properties.ElementsAs(context.Background(), &props, false); d.HasError() {
				t.Fatalf("properties: %v", d)
			}
			wantProps := map[string]string{"key1": "value1", "key2": "value2"}
			if len(props) != len(wantProps) || props["key1"] != wantProps["key1"] || props["key2"] != wantProps["key2"] {
				t.Errorf("properties = %v, want %v", props, wantProps)
			}
			if got.ID.ValueString() != "my_metalake.my_catalog.my_schema.fileset1" {
				t.Errorf("id = %q, want the unchanged compound id", got.ID.ValueString())
			}
			if got.Name.ValueString() != "fileset1" {
				t.Errorf("name = %q, want the unchanged fileset name", got.Name.ValueString())
			}
		})
	}
}

// TestFilesetResourceUpdateTypeGateNamesTheVersion proves the Update guard: a
// type change that reaches Update on a server older than 2.0.0 (a plan built
// elsewhere, a direct framework call) fails with an explicit version diagnostic
// instead of the server's opaque 400, and sends no request.
func TestFilesetResourceUpdateTypeGateNamesTheVersion(t *testing.T) {
	rec := &unitFilesetVersionRecorder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"1.3.1"}}`))
			return
		}
		http.Error(w, "an in-place type change must not be sent", http.StatusBadRequest)
	}))
	defer server.Close()

	r := unitFilesetResource(t, server.URL)
	s := unitFilesetSchema(t, r)

	// Detect the version the way provider.Configure does.
	if _, err := r.Client.ResolveServerVersion(context.Background()); err != nil {
		t.Fatalf("resolve version: %v", err)
	}

	state := unitFilesetTypeState(t, s, "managed")
	plan := state
	plan.Type = types.StringValue("external")

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan:  unitFilesetPlan(t, s, plan),
		State: unitFilesetState(t, s, state),
	}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected a version diagnostic for a type change on Gravitino 1.3.1")
	}
	detail := resp.Diagnostics.Errors()[0].Detail()
	if !strings.Contains(detail, "Gravitino >= 2.0.0") {
		t.Errorf("detail = %q, want the required version", detail)
	}
	if !strings.Contains(detail, "1.3.1") {
		t.Errorf("detail = %q, want the reported server version", detail)
	}
	methods, _ := rec.requestBodies()
	for _, method := range methods {
		if method == http.MethodPut {
			t.Error("no update request may be sent when the server cannot change the type")
		}
	}
}

// TestFilesetResourceUpdateSkipsUnchangedType sends no updateType request when
// the planned type equals the state, e.g. when a rename and a property update are
// the only changes.
func TestFilesetResourceUpdateSkipsUnchangedType(t *testing.T) {
	rec := &unitFilesetVersionRecorder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.record(r)
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_, _ = w.Write([]byte(specFilesetResponseBody))
	}))
	defer server.Close()

	r := unitFilesetResource(t, server.URL)
	s := unitFilesetSchema(t, r)

	state := unitFilesetTypeState(t, s, "managed")
	plan := state
	plan.Comment = types.StringValue("new comment")

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan:  unitFilesetPlan(t, s, plan),
		State: unitFilesetState(t, s, state),
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("update diagnostics: %v", resp.Diagnostics)
	}

	_, bodies := rec.requestBodies()
	for _, body := range bodies {
		if strings.Contains(body, "updateType") {
			t.Errorf("an unchanged type must not send updateType, got %s", body)
		}
	}
}
