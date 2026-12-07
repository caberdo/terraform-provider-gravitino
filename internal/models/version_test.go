package models

import (
	"strings"
	"testing"
)

func TestServerVersionAtLeast(t *testing.T) {
	cases := []struct {
		version string
		want    bool
	}{
		{"1.3.1", true},
		{"1.3.0", false},
		{"1.2.9", false},
		{"1.4.0", true},
		{"2.0.0", true},
		{"v1.3.1", true},
		{"1.3.1-incubating", true},
		{"1.4.0-SNAPSHOT", true},
		{"1.3.1+build7", true},
		{" 1.3.1 ", true},
		{"1.3", false},
		{"1", false},
		{"", false},
		{"not-a-version", false},
		{"1.x.1", false},
	}

	for _, tc := range cases {
		if got := ServerVersionAtLeast(tc.version, 1, 3, 1); got != tc.want {
			t.Errorf("ServerVersionAtLeast(%q, 1, 3, 1) = %v, want %v", tc.version, got, tc.want)
		}
	}
}

func TestObjectTypeRequiresGravitino131(t *testing.T) {
	for _, objectType := range []string{"VIEW", "FUNCTION", "view", " function "} {
		if !ObjectTypeRequiresGravitino131(objectType) {
			t.Errorf("ObjectTypeRequiresGravitino131(%q) = false, want true", objectType)
		}
	}
	for _, objectType := range []string{
		"TABLE", "COLUMN", "MODEL", "ROLE", "METALAKE", "CATALOG", "SCHEMA", "FILESET", "TOPIC",
		"SEMANTIC_MODEL", "ONTOLOGY", "DOMAIN", "GLOSSARY_TERM", "KNOWLEDGE_BASE_ARTICLE", "",
	} {
		if ObjectTypeRequiresGravitino131(objectType) {
			t.Errorf("ObjectTypeRequiresGravitino131(%q) = true, want false", objectType)
		}
	}
}

func TestObjectTypeRequiresGravitino200(t *testing.T) {
	for _, objectType := range []string{
		"SEMANTIC_MODEL", "ONTOLOGY", "DOMAIN", "GLOSSARY_TERM", "KNOWLEDGE_BASE_ARTICLE",
		"semantic_model", " ontology ", "domain", " glossary_term ", "knowledge_base_article",
	} {
		if !ObjectTypeRequiresGravitino200(objectType) {
			t.Errorf("ObjectTypeRequiresGravitino200(%q) = false, want true", objectType)
		}
	}
	for _, objectType := range []string{
		"VIEW", "FUNCTION", "TABLE", "COLUMN", "MODEL", "ROLE", "METALAKE", "CATALOG", "SCHEMA",
		"FILESET", "TOPIC", "TAG", "POLICY", "JOB_TEMPLATE", "",
	} {
		if ObjectTypeRequiresGravitino200(objectType) {
			t.Errorf("ObjectTypeRequiresGravitino200(%q) = true, want false", objectType)
		}
	}
}

func TestIndexTypeRequiresGravitino131(t *testing.T) {
	for _, indexType := range []string{"data_skipping_minmax", "DATA_SKIPPING_MINMAX", " data_skipping_bloom_filter ", "data_skipping_set"} {
		if !IndexTypeRequiresGravitino131(indexType) {
			t.Errorf("IndexTypeRequiresGravitino131(%q) = false, want true", indexType)
		}
	}
	for _, indexType := range []string{"primary_key", "unique_key", "PRIMARY_KEY", ""} {
		if IndexTypeRequiresGravitino131(indexType) {
			t.Errorf("IndexTypeRequiresGravitino131(%q) = true, want false", indexType)
		}
	}
	// The 2.0.0 types are not 1.3.1 types: the two gates must not overlap.
	for _, indexType := range []string{"data_skipping_ngrambfv1", "data_skipping_tokenbfv1", "data_skipping_text", "data_skipping_vector_similarity", "data_skipping_annoy", "data_skipping_usearch"} {
		if IndexTypeRequiresGravitino131(indexType) {
			t.Errorf("IndexTypeRequiresGravitino131(%q) = true, want false", indexType)
		}
	}
}

func TestIndexTypeRequiresGravitino200(t *testing.T) {
	for _, indexType := range []string{
		"data_skipping_ngrambfv1",
		"DATA_SKIPPING_TOKENBFV1",
		" data_skipping_text ",
		"data_skipping_vector_similarity",
		"data_skipping_annoy",
		"data_skipping_usearch",
	} {
		if !IndexTypeRequiresGravitino200(indexType) {
			t.Errorf("IndexTypeRequiresGravitino200(%q) = false, want true", indexType)
		}
	}
	for _, indexType := range []string{
		"primary_key",
		"unique_key",
		"PRIMARY_KEY",
		"data_skipping_minmax",
		"data_skipping_bloom_filter",
		"data_skipping_set",
		"",
	} {
		if IndexTypeRequiresGravitino200(indexType) {
			t.Errorf("IndexTypeRequiresGravitino200(%q) = true, want false", indexType)
		}
	}
}

// TestPrivilegeRequiresGravitino200 asserts the 2.0.0 privilege gate covers
// exactly the 19 names that Gravitino 2.0.0 added to roles.yaml.
func TestPrivilegeRequiresGravitino200(t *testing.T) {
	requires200 := []string{
		"PROBE_TABLE_LIKE", "USE_SECRETS", "INCLUDE_CREDENTIAL_SECRETS", "VIEW_TAG",
		"VIEW_POLICY", "VIEW_SECRET_PROVIDERS", "CREATE_VIEW", "SELECT_VIEW",
		"CREATE_SEMANTIC_MODEL", "USE_SEMANTIC_MODEL", "MODIFY_SEMANTIC_MODEL",
		"MANAGE_DOMAIN", "USE_DOMAIN", "CREATE_ONTOLOGY", "USE_ONTOLOGY",
		"MODIFY_ONTOLOGY", "VIEW_DEFINITION", "CREATE_DEFINITION", "MANAGE_DEFINITIONS",
	}
	for _, privilege := range requires200 {
		for _, spelling := range []string{privilege, strings.ToLower(privilege), " " + privilege + " "} {
			if !PrivilegeRequiresGravitino200(spelling) {
				t.Errorf("PrivilegeRequiresGravitino200(%q) = false, want true", spelling)
			}
		}
	}
	if len(requires200) != 19 {
		t.Fatalf("the 2.0.0 privilege list has %d values, want the 19 the issue names", len(requires200))
	}

	for _, privilege := range []string{
		"CREATE_CATALOG", "USE_CATALOG", "CREATE_SCHEMA", "USE_SCHEMA", "CREATE_TABLE",
		"MODIFY_TABLE", "SELECT_TABLE", "CREATE_FILESET", "WRITE_FILESET", "READ_FILESET",
		"CREATE_TOPIC", "PRODUCE_TOPIC", "CONSUME_TOPIC", "MANAGE_USERS", "MANAGE_GROUPS",
		"CREATE_ROLE", "MANAGE_GRANTS", "REGISTER_MODEL", "LINK_MODEL_VERSION", "USE_MODEL",
		"REGISTER_FUNCTION", "EXECUTE_FUNCTION", "MODIFY_FUNCTION", "CREATE_TAG", "APPLY_TAG",
		"CREATE_POLICY", "APPLY_POLICY", "REGISTER_JOB_TEMPLATE", "USE_JOB_TEMPLATE",
		"RUN_JOB", "", "SELECT",
	} {
		if PrivilegeRequiresGravitino200(privilege) {
			t.Errorf("PrivilegeRequiresGravitino200(%q) = true, want false", privilege)
		}
	}
}

// TestAllPrivilegesMatchSpec pins AllPrivileges to the Gravitino v2.0.0
// roles.yaml#/components/schemas/Privilege enum order.
func TestAllPrivilegesMatchSpec(t *testing.T) {
	want := []string{
		"CREATE_CATALOG", "USE_CATALOG", "CREATE_SCHEMA", "USE_SCHEMA", "CREATE_TABLE",
		"PROBE_TABLE_LIKE", "MODIFY_TABLE", "SELECT_TABLE", "CREATE_FILESET",
		"WRITE_FILESET", "READ_FILESET", "CREATE_TOPIC", "PRODUCE_TOPIC",
		"CONSUME_TOPIC", "MANAGE_USERS", "MANAGE_GROUPS", "CREATE_ROLE",
		"MANAGE_GRANTS", "REGISTER_MODEL", "LINK_MODEL_VERSION", "USE_MODEL",
		"USE_SECRETS", "INCLUDE_CREDENTIAL_SECRETS", "REGISTER_FUNCTION",
		"EXECUTE_FUNCTION", "MODIFY_FUNCTION", "CREATE_TAG", "APPLY_TAG", "VIEW_TAG",
		"CREATE_POLICY", "APPLY_POLICY", "VIEW_POLICY", "VIEW_SECRET_PROVIDERS",
		"REGISTER_JOB_TEMPLATE", "USE_JOB_TEMPLATE", "RUN_JOB", "CREATE_VIEW",
		"SELECT_VIEW", "CREATE_SEMANTIC_MODEL", "USE_SEMANTIC_MODEL",
		"MODIFY_SEMANTIC_MODEL", "MANAGE_DOMAIN", "USE_DOMAIN", "CREATE_ONTOLOGY",
		"USE_ONTOLOGY", "MODIFY_ONTOLOGY", "VIEW_DEFINITION", "CREATE_DEFINITION",
		"MANAGE_DEFINITIONS",
	}
	assertStringSlice(t, "AllPrivileges", AllPrivileges, want)
}

// TestAllObjectTypesMatchSpec pins AllObjectTypes to the Gravitino v2.0.0
// roles.yaml SecurableObject.type enum order.
func TestAllObjectTypesMatchSpec(t *testing.T) {
	want := []string{
		"METALAKE", "DOMAIN", "CATALOG", "SCHEMA", "TABLE", "FILESET", "TOPIC",
		"ROLE", "MODEL", "SEMANTIC_MODEL", "ONTOLOGY", "FUNCTION", "TAG", "POLICY",
		"JOB_TEMPLATE",
	}
	assertStringSlice(t, "AllObjectTypes", AllObjectTypes, want)
}

// TestStatisticsObjectTypesMatchSpec pins the statistics metadataObjectType
// enum to the Gravitino v2.0.0 openapi.yaml parameter order.
func TestStatisticsObjectTypesMatchSpec(t *testing.T) {
	want := []string{
		"METALAKE", "CATALOG", "SCHEMA", "TABLE", "VIEW", "SEMANTIC_MODEL", "ONTOLOGY",
		"COLUMN", "FILESET", "TOPIC", "MODEL", "FUNCTION", "ROLE",
	}
	assertStringSlice(t, "StatisticsObjectTypes", StatisticsObjectTypes, want)
}

// TestCredentialObjectTypesMatchSpec pins the credentials metadataObjectType
// enum to the Gravitino v2.0.0 openapi.yaml parameter order.
func TestCredentialObjectTypesMatchSpec(t *testing.T) {
	want := []string{
		"METALAKE", "CATALOG", "SCHEMA", "TABLE", "VIEW", "SEMANTIC_MODEL", "ONTOLOGY",
		"COLUMN", "FILESET", "TOPIC", "MODEL", "FUNCTION", "ROLE",
	}
	assertStringSlice(t, "CredentialObjectTypes", CredentialObjectTypes, want)
}

// TestPolicyObjectTypesMatchSpec pins PolicyObjectTypes to the Gravitino v2.0.0
// policies.yaml PolicyContentBase.supportedObjectTypes order.
func TestPolicyObjectTypesMatchSpec(t *testing.T) {
	want := []string{
		"CATALOG", "SCHEMA", "TABLE", "FILESET", "TOPIC", "MODEL",
		"SEMANTIC_MODEL", "ONTOLOGY", "VIEW", "FUNCTION",
	}
	assertStringSlice(t, "PolicyObjectTypes", PolicyObjectTypes, want)
}

// TestTagObjectTypesMatchSpec pins TagObjectTypes to the Gravitino v2.0.0
// openapi.yaml metadataObjectType order, minus METALAKE and ROLE, which cannot
// carry a tag.
func TestTagObjectTypesMatchSpec(t *testing.T) {
	want := []string{
		"CATALOG", "SCHEMA", "TABLE", "VIEW", "SEMANTIC_MODEL", "ONTOLOGY",
		"COLUMN", "FILESET", "TOPIC", "MODEL", "FUNCTION",
	}
	assertStringSlice(t, "TagObjectTypes", TagObjectTypes, want)
}

// TestOwnerObjectTypesMatchSpec pins OwnerObjectTypes to the Gravitino v2.0.0
// owners.yaml metadataObjectTypeOfOwner order.
func TestOwnerObjectTypesMatchSpec(t *testing.T) {
	want := []string{
		"METALAKE", "DOMAIN", "GLOSSARY_TERM", "KNOWLEDGE_BASE_ARTICLE",
		"CATALOG", "SCHEMA", "TABLE", "FILESET", "TOPIC", "ROLE",
	}
	assertStringSlice(t, "OwnerObjectTypes", OwnerObjectTypes, want)
}

func assertStringSlice(t *testing.T, name string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s has %d values, want %d: %v", name, len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %q, want %q", name, i, got[i], want[i])
		}
	}
}
