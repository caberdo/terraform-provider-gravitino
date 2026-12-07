package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func versionServer(t *testing.T, version string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"code":    0,
			"version": map[string]string{"version": version},
		})
	}))
	t.Cleanup(server.Close)
	return server
}

// TestDetectServerVersionRejectsUnparsableVersion asserts a server that reports
// something that is not a version leaves the client without a version, so the
// gates stay permissive instead of assuming an ancient server.
func TestDetectServerVersionRejectsUnparsableVersion(t *testing.T) {
	server := versionServer(t, "not-a-version")

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := c.DetectServerVersion(context.Background()); err == nil {
		t.Fatal("DetectServerVersion() = nil error, want an error")
	}
	if got := c.ServerVersion(); got != "" {
		t.Errorf("ServerVersion() = %q, want empty", got)
	}
	if !c.SupportsExternalType() {
		t.Error("SupportsExternalType() = false, want true when the version is unknown")
	}
}

func TestDetectServerVersion(t *testing.T) {
	server := versionServer(t, "1.3.0")

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if got := c.ServerVersion(); got != "" {
		t.Errorf("ServerVersion() before detection = %q, want empty", got)
	}

	if err := c.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}

	if got := c.ServerVersion(); got != "1.3.0" {
		t.Errorf("ServerVersion() = %q, want 1.3.0", got)
	}
	if !c.AtLeast(1, 3, 0) {
		t.Error("AtLeast(1, 3, 0) = false, want true on 1.3.0")
	}
	if c.AtLeast(1, 3, 1) {
		t.Error("AtLeast(1, 3, 1) = true, want false on 1.3.0")
	}
	if c.SupportsExternalType() {
		t.Error("SupportsExternalType() = true, want false on 1.3.0")
	}
	if c.SupportsGravitino200DataTypes() {
		t.Error("SupportsGravitino200DataTypes() = true, want false on 1.3.0")
	}
}

func TestDetectServerVersionEnablesGravitino200DataTypes(t *testing.T) {
	server := versionServer(t, "2.0.0")

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := c.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}

	if !c.SupportsGravitino200DataTypes() {
		t.Error("SupportsGravitino200DataTypes() = false, want true on 2.0.0")
	}
}

func TestDetectServerVersionEnablesExternalTypeOn131(t *testing.T) {
	server := versionServer(t, "1.3.1")

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := c.DetectServerVersion(context.Background()); err != nil {
		t.Fatalf("DetectServerVersion() error = %v", err)
	}

	if !c.SupportsExternalType() {
		t.Error("SupportsExternalType() = false, want true on 1.3.1")
	}
	if c.AtLeast(1, 4, 0) {
		t.Error("AtLeast(1, 4, 0) = true, want false on 1.3.1")
	}
}

// TestVersionGatesArePermissiveWhenDetectionFails asserts a failed probe does
// not reject features: an unknown server version is treated as current.
func TestVersionGatesArePermissiveWhenDetectionFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := c.DetectServerVersion(context.Background()); err == nil {
		t.Fatal("DetectServerVersion() = nil error, want an error")
	}

	if got := c.ServerVersion(); got != "" {
		t.Errorf("ServerVersion() = %q, want empty", got)
	}
	if !c.SupportsExternalType() {
		t.Error("SupportsExternalType() = false, want true when the version is unknown")
	}
	if !c.SupportsGravitino200DataTypes() {
		t.Error("SupportsGravitino200DataTypes() = false, want true when the version is unknown")
	}
	if !c.AtLeast(99, 0, 0) {
		t.Error("AtLeast(99, 0, 0) = false, want true when the version is unknown")
	}
}

// TestCheckDataTypesSupported covers the 2.0.0 data-type gate at the client
// boundary: a column type that only 2.0.0 accepts is rejected on an older
// server and accepted when the server reports 2.0.0.
func TestCheckDataTypesSupported(t *testing.T) {
	columns := []models.ColumnTFSDK{
		{Name: types.StringValue("payload"), Type: types.StringValue("variant")},
	}

	for _, tt := range []struct {
		version    string
		wantReject bool
	}{
		{version: "1.3.1", wantReject: true},
		{version: "2.0.0", wantReject: false},
	} {
		t.Run(tt.version, func(t *testing.T) {
			server := versionServer(t, tt.version)
			c, err := New(server.URL, nil)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			if err := c.DetectServerVersion(context.Background()); err != nil {
				t.Fatalf("DetectServerVersion() error = %v", err)
			}

			var diags diag.Diagnostics
			c.CheckDataTypesSupported(columns, &diags)

			if got := diags.HasError(); got != tt.wantReject {
				t.Fatalf("CheckDataTypesSupported() diagnostics = %v, want error = %v", diags, tt.wantReject)
			}
			if tt.wantReject && !strings.Contains(diags[0].Detail(), tt.version) {
				t.Errorf("detail = %q, want the detected server version", diags[0].Detail())
			}
		})
	}
}

// TestCheckMetadataObjectTypeSupportedReusesDetectedVersion asserts the 1.3.1
// object type check reuses the version detected at Configure instead of probing
// GET /api/version again, and keeps failing closed for VIEW and FUNCTION.
func TestCheckMetadataObjectTypeSupportedReusesDetectedVersion(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"code":    0,
			"version": map[string]string{"version": "1.3.0"},
		})
	}))
	t.Cleanup(server.Close)

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := c.CheckMetadataObjectTypeSupported(context.Background(), "TABLE"); err != nil {
		t.Fatalf("CheckMetadataObjectTypeSupported(TABLE) = %v, want no error", err)
	}
	if requests != 0 {
		t.Errorf("an object type that exists since 1.3.0 must not probe the version, got %d requests", requests)
	}

	if err := c.CheckMetadataObjectTypeSupported(context.Background(), "VIEW"); err == nil {
		t.Fatal("CheckMetadataObjectTypeSupported(VIEW) = nil error, want an error on 1.3.0")
	}
	if requests != 1 {
		t.Errorf("requests = %d, want one probe when no version was detected", requests)
	}
	if got := c.ServerVersion(); got != "1.3.0" {
		t.Errorf("ServerVersion() = %q, want the probed version", got)
	}

	if err := c.CheckMetadataObjectTypeSupported(context.Background(), "FUNCTION"); err == nil {
		t.Fatal("CheckMetadataObjectTypeSupported(FUNCTION) = nil error, want an error on 1.3.0")
	}
	if requests != 1 {
		t.Errorf("a detected version must be reused, got %d requests", requests)
	}
}

// TestCheckMetadataObjectTypeSupportedGatesGravitino200Values asserts the
// 2.0.0-only object types are rejected with a diagnostic naming 2.0.0 on every
// older supported release and accepted on 2.0.0, while the 1.3.1 gate keeps
// working.
func TestCheckMetadataObjectTypeSupportedGatesGravitino200Values(t *testing.T) {
	objectTypes := []string{"SEMANTIC_MODEL", "ONTOLOGY", "DOMAIN", "GLOSSARY_TERM", "KNOWLEDGE_BASE_ARTICLE"}

	for _, version := range []string{"1.1.1", "1.2.1", "1.3.0", "1.3.1"} {
		c, err := New(versionServer(t, version).URL, nil)
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		for _, objectType := range objectTypes {
			err := c.CheckMetadataObjectTypeSupported(context.Background(), objectType)
			if err == nil {
				t.Fatalf("%s on %s: CheckMetadataObjectTypeSupported(%s) = nil, want a version diagnostic", objectType, version, objectType)
			}
			for _, want := range []string{objectType, "Gravitino 2.0.0", version} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%s on %s: error %q must mention %q", objectType, version, err, want)
				}
			}
		}
		if version == "1.3.0" {
			if err := c.CheckMetadataObjectTypeSupported(context.Background(), "VIEW"); err == nil {
				t.Error("VIEW must still be rejected on 1.3.0")
			}
		}
	}

	c, err := New(versionServer(t, "2.0.0").URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	for _, objectType := range append(objectTypes, "VIEW", "FUNCTION", "TABLE") {
		if err := c.CheckMetadataObjectTypeSupported(context.Background(), objectType); err != nil {
			t.Errorf("CheckMetadataObjectTypeSupported(%s) on 2.0.0 = %v, want no error", objectType, err)
		}
	}
}

// TestCheckMetadataObjectTypeSupportedFailsClosedOnUnknownVersion asserts a
// 2.0.0-only object type is never sent to a server whose version cannot be
// established.
func TestCheckMetadataObjectTypeSupportedFailsClosedOnUnknownVersion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "version endpoint is blocked", http.StatusForbidden)
	}))
	t.Cleanup(server.Close)

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	err = c.CheckMetadataObjectTypeSupported(context.Background(), "SEMANTIC_MODEL")
	if err == nil {
		t.Fatal("CheckMetadataObjectTypeSupported(SEMANTIC_MODEL) = nil, want a version-lookup error")
	}
	if !strings.Contains(err.Error(), "cannot verify") {
		t.Errorf("error = %q, want the version-lookup failure", err)
	}
}

// TestCheckPolicyObjectTypesSupportedGatesGravitino200Values covers the
// supportedObjectTypes gate: 1.3.1 values need 1.3.1, 2.0.0 values need 2.0.0,
// and the highest unmet requirement wins.
func TestCheckPolicyObjectTypesSupportedGatesGravitino200Values(t *testing.T) {
	cases := []struct {
		name        string
		version     string
		objectTypes []string
		wantError   string
	}{
		{"2.0.0 value on 1.3.1", "1.3.1", []string{"SEMANTIC_MODEL"}, "Gravitino >= 2.0.0"},
		{"2.0.0 value on 1.3.0", "1.3.0", []string{"ONTOLOGY"}, "Gravitino >= 2.0.0"},
		{"2.0.0 value wins over 1.3.1 value", "1.3.0", []string{"VIEW", "SEMANTIC_MODEL"}, "Gravitino >= 2.0.0"},
		{"1.3.1 value on 1.3.0", "1.3.0", []string{"VIEW", "FUNCTION"}, "Gravitino >= 1.3.1"},
		{"1.3.1 values on 1.3.1", "1.3.1", []string{"VIEW", "FUNCTION"}, ""},
		{"2.0.0 values on 2.0.0", "2.0.0", []string{"SEMANTIC_MODEL", "ONTOLOGY", "VIEW"}, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := New(versionServer(t, tc.version).URL, nil)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}

			err = c.CheckPolicyObjectTypesSupported(context.Background(), tc.objectTypes)
			if tc.wantError == "" {
				if err != nil {
					t.Fatalf("CheckPolicyObjectTypesSupported(%v) on %s = %v, want no error", tc.objectTypes, tc.version, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("CheckPolicyObjectTypesSupported(%v) on %s = nil, want %q", tc.objectTypes, tc.version, tc.wantError)
			}
			if !strings.Contains(err.Error(), tc.wantError) || !strings.Contains(err.Error(), tc.version) {
				t.Errorf("error = %q, want %q and the server version %s", err, tc.wantError, tc.version)
			}
		})
	}
}

// TestCheckRoleValuesSupportedGatesGravitino200Values covers the role value
// gate: the 19 privileges and 3 securable object types that Gravitino 2.0.0
// added to roles.yaml are rejected with a diagnostic naming them on every older
// supported release, accepted on 2.0.0, and never sent to a server of unknown
// version. The 1.3.1 values must keep working without a version probe.
func TestCheckRoleValuesSupportedGatesGravitino200Values(t *testing.T) {
	newPrivileges := []string{
		"PROBE_TABLE_LIKE", "USE_SECRETS", "INCLUDE_CREDENTIAL_SECRETS", "VIEW_TAG",
		"VIEW_POLICY", "VIEW_SECRET_PROVIDERS", "CREATE_VIEW", "SELECT_VIEW",
		"CREATE_SEMANTIC_MODEL", "USE_SEMANTIC_MODEL", "MODIFY_SEMANTIC_MODEL",
		"MANAGE_DOMAIN", "USE_DOMAIN", "CREATE_ONTOLOGY", "USE_ONTOLOGY",
		"MODIFY_ONTOLOGY", "VIEW_DEFINITION", "CREATE_DEFINITION", "MANAGE_DEFINITIONS",
	}
	newObjectTypes := []string{"DOMAIN", "SEMANTIC_MODEL", "ONTOLOGY"}

	restricted := func() []models.SecurableObject {
		objects := make([]models.SecurableObject, 0, len(newPrivileges)+len(newObjectTypes))
		for _, privilege := range newPrivileges {
			objects = append(objects, models.SecurableObject{
				FullName:   "ml",
				Type:       models.ObjectTypeMetalake,
				Privileges: []models.Privilege{{Name: privilege, Condition: "ALLOW"}},
			})
		}
		for _, objectType := range newObjectTypes {
			objects = append(objects, models.SecurableObject{
				FullName:   "ml",
				Type:       objectType,
				Privileges: []models.Privilege{{Name: "SELECT_TABLE", Condition: "ALLOW"}},
			})
		}
		return objects
	}

	for _, version := range []string{"1.1.1", "1.2.1", "1.3.0", "1.3.1"} {
		c, err := New(versionServer(t, version).URL, nil)
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		err = c.CheckRoleValuesSupported(context.Background(), restricted())
		if err == nil {
			t.Fatalf("on %s: CheckRoleValuesSupported() = nil, want every 2.0.0 value rejected", version)
		}
		wantValues := append([]string{"Gravitino >= 2.0.0", version}, newPrivileges...)
		wantValues = append(wantValues, newObjectTypes...)
		for _, want := range wantValues {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("on %s: error %q must mention %q", version, err, want)
			}
		}
	}

	c, err := New(versionServer(t, "2.0.0").URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := c.CheckRoleValuesSupported(context.Background(), restricted()); err != nil {
		t.Errorf("CheckRoleValuesSupported() on 2.0.0 = %v, want no error", err)
	}

	// The 1.3.1 values stay valid on every supported release and cost no probe.
	for _, version := range []string{"1.3.0", "1.3.1", "2.0.0"} {
		probes := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			probes++
			w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
			_, _ = w.Write([]byte(`{"code":0,"version":{"version":"` + version + `"}}`))
		}))
		t.Cleanup(server.Close)

		c, err := New(server.URL, nil)
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		legacy := []models.SecurableObject{
			{
				FullName:   "ml",
				Type:       models.ObjectTypeMetalake,
				Privileges: []models.Privilege{{Name: "CREATE_CATALOG", Condition: "ALLOW"}},
			},
			{
				FullName:   "catalog1.schema1.table1",
				Type:       models.ObjectTypeTable,
				Privileges: []models.Privilege{{Name: "SELECT_TABLE", Condition: "ALLOW"}, {Name: "MODIFY_TABLE", Condition: "DENY"}},
			},
			{
				FullName:   "catalog1.schema1.table1",
				Type:       models.ObjectTypeFunction,
				Privileges: []models.Privilege{{Name: "EXECUTE_FUNCTION", Condition: "ALLOW"}},
			},
		}
		if err := c.CheckRoleValuesSupported(context.Background(), legacy); err != nil {
			t.Errorf("on %s: CheckRoleValuesSupported(1.3.1 values) = %v, want no error", version, err)
		}
		if probes != 0 {
			t.Errorf("on %s: a configuration without 2.0.0 values must not probe GET /api/version, got %d requests", version, probes)
		}
	}
}

// TestCheckRoleValuesSupportedNamesBothKinds asserts the diagnostic names the
// offending privileges and object types, sorted and deduplicated, when one
// configuration uses both.
func TestCheckRoleValuesSupportedNamesBothKinds(t *testing.T) {
	c, err := New(versionServer(t, "1.3.1").URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	objects := []models.SecurableObject{
		{
			FullName: "domain1",
			Type:     "domain",
			Privileges: []models.Privilege{
				{Name: "use_domain", Condition: "ALLOW"},
				{Name: "MANAGE_DOMAIN", Condition: "ALLOW"},
			},
		},
		{
			FullName:   "ml",
			Type:       "METALAKE",
			Privileges: []models.Privilege{{Name: "USE_DOMAIN", Condition: "DENY"}},
		},
	}

	err = c.CheckRoleValuesSupported(context.Background(), objects)
	if err == nil {
		t.Fatal("CheckRoleValuesSupported() = nil, want a version diagnostic")
	}
	want := `role privilege(s) MANAGE_DOMAIN, USE_DOMAIN and securable object type(s) DOMAIN require Gravitino >= 2.0.0, but the server reports version "1.3.1"`
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}

// TestCheckRoleValuesSupportedFailsClosedOnUnknownVersion asserts a 2.0.0-only
// role value is never sent to a server whose version cannot be established.
func TestCheckRoleValuesSupportedFailsClosedOnUnknownVersion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "version endpoint is blocked", http.StatusForbidden)
	}))
	t.Cleanup(server.Close)

	c, err := New(server.URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	err = c.CheckRoleValuesSupported(context.Background(), []models.SecurableObject{{
		FullName:   "domain1",
		Type:       "DOMAIN",
		Privileges: []models.Privilege{{Name: "MANAGE_DOMAIN", Condition: "ALLOW"}},
	}})
	if err == nil {
		t.Fatal("CheckRoleValuesSupported() = nil, want a version-lookup error")
	}
	if !strings.Contains(err.Error(), "cannot verify that role privilege(s) MANAGE_DOMAIN and securable object type(s) DOMAIN are supported by the server") {
		t.Errorf("error = %q, want the version-lookup failure naming the values", err)
	}
}

// TestCheckRoleValuesSupportedUnparsableVersion checks an unparsable version
// fails closed with the usual 2.0.0 diagnostic.
func TestCheckRoleValuesSupportedUnparsableVersion(t *testing.T) {
	c, err := New(versionServer(t, "not-a-version").URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	err = c.CheckRoleValuesSupported(context.Background(), []models.SecurableObject{{
		FullName:   "ml",
		Type:       "METALAKE",
		Privileges: []models.Privilege{{Name: "USE_SECRETS", Condition: "ALLOW"}},
	}})
	if err == nil {
		t.Fatal("CheckRoleValuesSupported() = nil, want a version diagnostic")
	}
	for _, want := range []string{"role privilege(s) USE_SECRETS", "Gravitino >= 2.0.0", "not-a-version"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q must mention %q", err, want)
		}
	}
}

// TestCheckRoleValuesSupportedObjectTypeOnly covers the diagnostic for a role
// whose only 2.0.0 value is the securable object type.
func TestCheckRoleValuesSupportedObjectTypeOnly(t *testing.T) {
	c, err := New(versionServer(t, "1.3.0").URL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	err = c.CheckRoleValuesSupported(context.Background(), []models.SecurableObject{{
		FullName:   "semantic_model1",
		Type:       "SEMANTIC_MODEL",
		Privileges: []models.Privilege{{Name: "SELECT_TABLE", Condition: "ALLOW"}},
	}})
	if err == nil {
		t.Fatal("CheckRoleValuesSupported() = nil, want a version diagnostic")
	}
	want := `role securable object type(s) SEMANTIC_MODEL require Gravitino >= 2.0.0, but the server reports version "1.3.0"`
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}
