package models

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// TestDataTypeMarshalPrimitive asserts a primitive column type is sent as the
// bare JSON string documented by the PrimitiveType examples of datatype.yaml.
// Gravitino silently decodes the object form as an unparsed type, which is why
// the wire format matters.
func TestDataTypeMarshalPrimitive(t *testing.T) {
	for _, name := range []string{"boolean", "integer", "long", "decimal(10,2)", "varchar(255)", "timestamp(3)", "byte unsigned", "binary"} {
		encoded, err := json.Marshal(DataType{Type: name})
		if err != nil {
			t.Fatalf("marshal %q: %v", name, err)
		}
		if string(encoded) != `"`+name+`"` {
			t.Errorf("marshal %q = %s", name, encoded)
		}
	}
}

// TestDataTypeMarshalStruct asserts the structured kinds are sent as the JSON
// objects of datatype.yaml with the field names of the spec.
func TestDataTypeMarshalStruct(t *testing.T) {
	nullable := false
	dataType := DataType{
		Type: DataTypeStruct,
		Fields: []StructField{
			{Name: "position", Type: DataType{Type: "string"}},
			{
				Name:     "contact",
				Type:     DataType{Type: DataTypeList, ElementType: &DataType{Type: "integer"}, ContainsNull: &nullable},
				Nullable: &nullable,
			},
		},
	}

	if err := dataType.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}

	encoded, err := json.Marshal(dataType)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	expected := `{"fields":[{"name":"position","type":"string"},{"name":"contact","nullable":false,` +
		`"type":{"containsNull":false,"elementType":"integer","type":"list"}}],"type":"struct"}`
	if string(encoded) != expected {
		t.Errorf("marshal struct =\n%s\nwant\n%s", encoded, expected)
	}
}

// TestDataTypeRoundTripUnmarshal asserts the types Gravitino reports decode and
// re-encode to the same canonical form.
func TestDataTypeRoundTripUnmarshal(t *testing.T) {
	tests := map[string]string{
		"primitive":         `"varchar(255)"`,
		"object primitive":  `{"type":"integer"}`,
		"struct":            `{"type":"struct","fields":[{"name":"id","type":"integer","nullable":false,"comment":"The id"}]}`,
		"list":              `{"type":"list","elementType":"integer","containsNull":false}`,
		"map":               `{"type":"map","keyType":"string","valueType":"integer","valueContainsNull":false}`,
		"union":             `{"type":"union","types":["string","integer"]}`,
		"unparsed":          `{"type":"unparsed","unparsedType":"unknown-type"}`,
		"unparsed in array": `{"type":"unparsed","unparsedType":["unknown-type"]}`,
		"external":          `{"type":"external","catalogString":"user-defined"}`,
	}

	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			var dataType DataType
			if err := json.Unmarshal([]byte(raw), &dataType); err != nil {
				t.Fatalf("unmarshal %s: %v", raw, err)
			}
			if err := dataType.Validate(); err != nil {
				t.Fatalf("validate: %v", err)
			}

			canonical := dataType.String()
			if canonical == "" {
				t.Fatal("String() must not be empty")
			}

			reparsed, err := ParseDataType(canonical)
			if err != nil {
				t.Fatalf("ParseDataType(%q): %v", canonical, err)
			}
			if reparsed.String() != canonical {
				t.Errorf("the canonical form is not stable: %q -> %q", canonical, reparsed.String())
			}

			if !dataType.IsStructured() && canonical != dataType.Type {
				t.Errorf("String() = %q, want the bare primitive name %q", canonical, dataType.Type)
			}
		})
	}
}

// TestDataTypeMarshalObjectPrimitiveIsNormalised asserts the object form of a
// primitive type decodes to the primitive and is re-encoded as the bare string.
func TestDataTypeMarshalObjectPrimitiveIsNormalised(t *testing.T) {
	var dataType DataType
	if err := json.Unmarshal([]byte(`{"type":"integer"}`), &dataType); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if dataType.String() != "integer" {
		t.Errorf("String() = %q, want integer", dataType.String())
	}
}

func TestParseDataType(t *testing.T) {
	valid := []string{
		"integer",
		"varchar(255)",
		"decimal(10,2)",
		"  date  ",
		`"string"`,
		"variant",
		"null",
		"geometry",
		"geography",
		"geometry(3857)",
		`geometry("EPSG:4326")`,
		`geography("EPSG:4326","spherical")`,
		"geography(EPSG:4326,spherical)",
		`GEOGRAPHY("OGC:CRS84", "vincenty")`,
		`{"type":"struct","fields":[{"name":"id","type":"integer"}]}`,
		`{"type":"external","catalogString":"user-defined"}`,
	}
	for _, value := range valid {
		if _, err := ParseDataType(value); err != nil {
			t.Errorf("ParseDataType(%q) = %v, want no error", value, err)
		}
	}

	invalid := []string{
		"",
		"   ",
		"{",
		`{"fields":[{"name":"id","type":"integer"}]}`,
		`{"type":"struct","fields":[]}`,
		`{"type":"list"}`,
		`{"type":"map","keyType":"string"}`,
		`{"type":"union","types":[]}`,
		`{"type":"unparsed"}`,
		`{"type":"external"}`,
		`{"type":"external","catalogString":"  "}`,
		"decimal(10,2",
		"1invalid",
		"geometry()",
		"geometry((3857))",
		`geography("EPSG:4326","spherical"`,
	}
	for _, value := range invalid {
		if _, err := ParseDataType(value); err == nil {
			t.Errorf("ParseDataType(%q) = nil, want an error", value)
		}
	}
}

func TestLiteralMarshal(t *testing.T) {
	dataType := DataType{Type: "varchar(255)"}
	encoded, err := json.Marshal(NewLiteral(dataType, "default_name"))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	expected := `{"dataType":"varchar(255)","type":"literal","value":"default_name"}`
	if string(encoded) != expected {
		t.Errorf("marshal literal = %s, want %s", encoded, expected)
	}
}

func TestColumnPositionMarshal(t *testing.T) {
	tests := map[string]struct {
		position ColumnPosition
		expected string
	}{
		"first":   {FirstColumnPosition(), `"first"`},
		"default": {DefaultColumnPosition(), `"default"`},
		"after":   {AfterColumnPosition("id"), `{"after":"id"}`},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			encoded, err := json.Marshal(tt.position)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(encoded) != tt.expected {
				t.Errorf("marshal = %s, want %s", encoded, tt.expected)
			}
		})
	}
}

// TestTableUpdateRequestMarshalsOnlyItsOwnFields asserts every update request
// carries exactly the members of its schema: Gravitino rejects an unknown @type
// and the union members must not leak into each other.
func TestTableUpdateRequestMarshalsOnlyItsOwnFields(t *testing.T) {
	dataType := DataType{Type: "long"}
	position := AfterColumnPosition("id")
	literal := NewLiteral(DataType{Type: "integer"}, "7")

	tests := map[string]struct {
		update   TableUpdateRequest
		expected string
	}{
		"rename": {
			update:   NewRenameTableRequest("new_name"),
			expected: `{"@type":"rename","newName":"new_name"}`,
		},
		"updateComment": {
			update:   NewUpdateTableCommentRequest("comment"),
			expected: `{"@type":"updateComment","newComment":"comment"}`,
		},
		"setProperty": {
			update:   NewSetTablePropertyRequest("key", "value"),
			expected: `{"@type":"setProperty","property":"key","value":"value"}`,
		},
		"removeProperty": {
			update:   NewRemoveTablePropertyRequest("key"),
			expected: `{"@type":"removeProperty","property":"key"}`,
		},
		"updateColumnType": {
			update:   NewUpdateTableColumnTypeRequest([]string{"age"}, dataType),
			expected: `{"@type":"updateColumnType","fieldName":["age"],"newType":"long"}`,
		},
		"updateColumnComment": {
			update:   NewUpdateTableColumnCommentRequest([]string{"age"}, "c"),
			expected: `{"@type":"updateColumnComment","fieldName":["age"],"newComment":"c"}`,
		},
		"updateColumnPosition": {
			update:   NewUpdateTableColumnPositionRequest([]string{"age"}, position),
			expected: `{"@type":"updateColumnPosition","fieldName":["age"],"newPosition":{"after":"id"}}`,
		},
		"updateColumnNullability": {
			update:   NewUpdateTableColumnNullabilityRequest([]string{"age"}, false),
			expected: `{"@type":"updateColumnNullability","fieldName":["age"],"nullable":false}`,
		},
		"updateColumnDefaultValue": {
			update:   NewUpdateTableColumnDefaultValueRequest([]string{"age"}, &literal),
			expected: `{"@type":"updateColumnDefaultValue","fieldName":["age"],"newDefaultValue":{"dataType":"integer","type":"literal","value":"7"}}`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			encoded, err := json.Marshal(tt.update)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(encoded) != tt.expected {
				t.Errorf("marshal =\n%s\nwant\n%s", encoded, tt.expected)
			}
		})
	}
}

// TestTableUpdateRequestUnsupportedType asserts an update type the provider does
// not model is refused instead of being sent with the wrong members.
func TestTableUpdateRequestUnsupportedType(t *testing.T) {
	_, err := json.Marshal(TableUpdateRequest{Type: "deleteColumn"})
	if err == nil {
		t.Fatal("expected an error for an unsupported update type")
	}
	if !strings.Contains(err.Error(), "deleteColumn") {
		t.Errorf("error = %v", err)
	}
}

func TestPartitionMarshalUsesSpecFieldNames(t *testing.T) {
	partition := Partition{
		Type:       PartitionTypeIdentity,
		FieldNames: [][]string{{"hive_col_name2"}, {"hive_col_name3"}},
		Values: []Literal{
			NewLiteral(DataType{Type: "date"}, "2023-01-02"),
			NewLiteral(DataType{Type: "string"}, "gravitino_it_test2"),
		},
	}

	encoded, err := json.Marshal(AddPartitionsRequest{Partitions: []Partition{partition}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	expected := `{"partitions":[{"type":"identity","fieldNames":[["hive_col_name2"],["hive_col_name3"]],` +
		`"values":[{"dataType":"date","type":"literal","value":"2023-01-02"},` +
		`{"dataType":"string","type":"literal","value":"gravitino_it_test2"}]}]}`
	if string(encoded) != expected {
		t.Errorf("marshal =\n%s\nwant\n%s", encoded, expected)
	}
}

// TestDataTypeMarshalExternal asserts the external type is sent with the
// catalogString property of datatype.yaml#/ExternalType.
func TestDataTypeMarshalExternal(t *testing.T) {
	dataType := DataType{Type: DataTypeExternal, CatalogString: "user-defined"}
	if err := dataType.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}

	encoded, err := json.Marshal(dataType)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	expected := `{"catalogString":"user-defined","type":"external"}`
	if string(encoded) != expected {
		t.Errorf("marshal external =\n%s\nwant\n%s", encoded, expected)
	}
}

// TestDataTypeExternalRoundTrip asserts the external type Gravitino 1.3.1
// reports decodes to the catalogString property and re-encodes unchanged. The
// example in datatype.yaml spells the field "externalType"; the declared
// property, catalogString, is authoritative.
func TestDataTypeExternalRoundTrip(t *testing.T) {
	const canonical = `{"catalogString":"user-defined","type":"external"}`

	var dataType DataType
	if err := json.Unmarshal([]byte(`{"type":"external","catalogString":"user-defined"}`), &dataType); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if dataType.Type != DataTypeExternal {
		t.Errorf("type = %q, want %q", dataType.Type, DataTypeExternal)
	}
	if dataType.CatalogString != "user-defined" {
		t.Errorf("catalogString = %q, want user-defined", dataType.CatalogString)
	}
	if !dataType.IsStructured() {
		t.Error("the external type must be structured")
	}
	if err := dataType.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if dataType.String() != canonical {
		t.Errorf("String() = %s, want %s", dataType.String(), canonical)
	}
	if !dataType.UsesExternalType() {
		t.Error("UsesExternalType() = false, want true")
	}

	reparsed, err := ParseDataType(canonical)
	if err != nil {
		t.Fatalf("ParseDataType(%q): %v", canonical, err)
	}
	if reparsed.CatalogString != "user-defined" || reparsed.String() != canonical {
		t.Errorf("round trip = %#v", reparsed)
	}
}

// TestUsesExternalType asserts the external variant is detected in nested types.
func TestUsesExternalType(t *testing.T) {
	external := DataType{Type: DataTypeExternal, CatalogString: "user-defined"}

	tests := map[string]struct {
		dataType DataType
		want     bool
	}{
		"primitive": {DataType{Type: "integer"}, false},
		"unparsed":  {DataType{Type: DataTypeUnparsed, UnparsedType: "unknown-type"}, false},
		"external":  {external, true},
		"list":      {DataType{Type: DataTypeList, ElementType: &external}, true},
		"map key":   {DataType{Type: DataTypeMap, KeyType: &external, ValueType: &DataType{Type: "string"}}, true},
		"union":     {DataType{Type: DataTypeUnion, Types: []DataType{{Type: "string"}, external}}, true},
		"struct":    {DataType{Type: DataTypeStruct, Fields: []StructField{{Name: "location", Type: external}}}, true},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := test.dataType.UsesExternalType(); got != test.want {
				t.Errorf("UsesExternalType() = %v, want %v", got, test.want)
			}
		})
	}
}

// TestExternalTypeColumnDiagnostics asserts one diagnostic per external column,
// pointing at the column type and naming the server version.
func TestExternalTypeColumnDiagnostics(t *testing.T) {
	columns := []ColumnTFSDK{
		{Name: types.StringValue("id"), Type: types.StringValue("long")},
		{Name: types.StringValue("custom"), Type: types.StringValue(`{"catalogString":"user-defined","type":"external"}`)},
		{Name: types.StringValue("tags"), Type: types.StringValue(`{"elementType":{"catalogString":"geo","type":"external"},"type":"list"}`)},
	}

	diags := ExternalTypeColumnDiagnostics(columns, "1.3.0", false)
	if len(diags) != 2 {
		t.Fatalf("diagnostics = %v, want 2", diags)
	}

	for i, want := range []string{"column[1].type", "column[2].type"} {
		withPath, ok := diags[i].(diag.DiagnosticWithPath)
		if !ok {
			t.Fatalf("diagnostic %d has no path: %T", i, diags[i])
		}
		if got := withPath.Path().String(); got != want {
			t.Errorf("path %d = %q, want %q", i, got, want)
		}
	}
	if !strings.Contains(diags[0].Detail(), "custom") || !strings.Contains(diags[0].Detail(), "1.3.0") {
		t.Errorf("detail = %q", diags[0].Detail())
	}

	unknown := ExternalTypeColumnDiagnostics([]ColumnTFSDK{
		{Name: types.StringValue("x"), Type: types.StringUnknown()},
		{Name: types.StringNull(), Type: types.StringValue("integer")},
	}, "1.3.0", false)
	if len(unknown) != 0 {
		t.Errorf("unknown and primitive column types produced diagnostics: %v", unknown)
	}

	supported := ExternalTypeColumnDiagnostics(columns, "1.3.1", true)
	if len(supported) != 0 {
		t.Errorf("a server that supports the variant produced diagnostics: %v", supported)
	}
}

// TestPrimitiveTypeRequiresGravitino200 pins the primitive names datatype.yaml
// added in v2.0.0, including the parameterised geometry and geography forms.
func TestPrimitiveTypeRequiresGravitino200(t *testing.T) {
	for _, typeName := range []string{
		"variant",
		"VARIANT",
		" null ",
		"geometry",
		"geometry(3857)",
		`geometry("EPSG:4326")`,
		"geography",
		"geography(EPSG:4326,spherical)",
	} {
		if !PrimitiveTypeRequiresGravitino200(typeName) {
			t.Errorf("PrimitiveTypeRequiresGravitino200(%q) = false, want true", typeName)
		}
	}
	for _, typeName := range []string{
		"integer",
		"varchar(255)",
		"decimal(10,2)",
		"byte unsigned",
		"timestamp_tz(3)",
		"external",
		"",
	} {
		if PrimitiveTypeRequiresGravitino200(typeName) {
			t.Errorf("PrimitiveTypeRequiresGravitino200(%q) = true, want false", typeName)
		}
	}
}

// TestUsesGravitino200Primitive asserts the 2.0.0-only primitives are detected
// in nested types, and that the reported name is the offending primitive rather
// than the enclosing structure.
func TestUsesGravitino200Primitive(t *testing.T) {
	tests := map[string]struct {
		dataType DataType
		want     bool
		wantName string
	}{
		"primitive":          {DataType{Type: "integer"}, false, ""},
		"variant":            {DataType{Type: "variant"}, true, "variant"},
		"null":               {DataType{Type: "null"}, true, "null"},
		"geometry":           {DataType{Type: "geometry(3857)"}, true, "geometry(3857)"},
		"geography":          {DataType{Type: "geography(EPSG:4326,spherical)"}, true, "geography(EPSG:4326,spherical)"},
		"external":           {DataType{Type: DataTypeExternal, CatalogString: "user-defined"}, false, ""},
		"list":               {DataType{Type: DataTypeList, ElementType: &DataType{Type: "geography"}}, true, "geography"},
		"map value":          {DataType{Type: DataTypeMap, KeyType: &DataType{Type: "string"}, ValueType: &DataType{Type: "variant"}}, true, "variant"},
		"map key":            {DataType{Type: DataTypeMap, KeyType: &DataType{Type: "geometry"}, ValueType: &DataType{Type: "string"}}, true, "geometry"},
		"union":              {DataType{Type: DataTypeUnion, Types: []DataType{{Type: "string"}, {Type: "null"}}}, true, "null"},
		"struct":             {DataType{Type: DataTypeStruct, Fields: []StructField{{Name: "location", Type: DataType{Type: "geography"}}}}, true, "geography"},
		"list of primitives": {DataType{Type: DataTypeList, ElementType: &DataType{Type: "integer"}}, false, ""},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := test.dataType.UsesGravitino200Primitive(); got != test.want {
				t.Errorf("UsesGravitino200Primitive() = %v, want %v", got, test.want)
			}
			if got := test.dataType.Gravitino200Primitive(); got != test.wantName {
				t.Errorf("Gravitino200Primitive() = %q, want %q", got, test.wantName)
			}
		})
	}
}

// TestGravitino200TypeColumnDiagnostics asserts one diagnostic per column that
// uses a 2.0.0-only primitive, pointing at the column type and naming the
// offending primitive and the server version.
func TestGravitino200TypeColumnDiagnostics(t *testing.T) {
	columns := []ColumnTFSDK{
		{Name: types.StringValue("id"), Type: types.StringValue("long")},
		{Name: types.StringValue("payload"), Type: types.StringValue("variant")},
		{Name: types.StringValue("location"), Type: types.StringValue(`geography("EPSG:4326","spherical")`)},
		{Name: types.StringValue("places"), Type: types.StringValue(`{"elementType":"geometry","type":"list"}`)},
	}

	diags := Gravitino200TypeColumnDiagnostics(columns, "1.3.1", false)
	if len(diags) != 3 {
		t.Fatalf("diagnostics = %v, want 3", diags)
	}

	for i, want := range []string{"column[1].type", "column[2].type", "column[3].type"} {
		withPath, ok := diags[i].(diag.DiagnosticWithPath)
		if !ok {
			t.Fatalf("diagnostic %d has no path: %T", i, diags[i])
		}
		if got := withPath.Path().String(); got != want {
			t.Errorf("path %d = %q, want %q", i, got, want)
		}
	}
	if !strings.Contains(diags[0].Detail(), "variant") || !strings.Contains(diags[0].Detail(), "1.3.1") {
		t.Errorf("detail = %q", diags[0].Detail())
	}
	if !strings.Contains(diags[2].Detail(), "geometry") {
		t.Errorf("nested list detail = %q, want the nested primitive", diags[2].Detail())
	}
	if !strings.Contains(diags[0].Summary(), "2.0.0") {
		t.Errorf("summary = %q, want the required server version", diags[0].Summary())
	}

	unknown := Gravitino200TypeColumnDiagnostics([]ColumnTFSDK{
		{Name: types.StringValue("x"), Type: types.StringUnknown()},
		{Name: types.StringNull(), Type: types.StringValue("integer")},
	}, "1.3.1", false)
	if len(unknown) != 0 {
		t.Errorf("unknown and primitive column types produced diagnostics: %v", unknown)
	}

	supported := Gravitino200TypeColumnDiagnostics(columns, "2.0.0", true)
	if len(supported) != 0 {
		t.Errorf("a server that supports the types produced diagnostics: %v", supported)
	}
}

// TestParseDataTypeRejectsBareStructuredKind asserts a bare kind name is not a
// primitive type. Without the guard the name matches the primitive pattern,
// Validate is bypassed, and a malformed object ({"catalogString":"","type":
// "external"}) is sent to Gravitino instead of a clear error.
func TestParseDataTypeRejectsBareStructuredKind(t *testing.T) {
	for _, name := range []string{DataTypeExternal, DataTypeStruct, DataTypeList, DataTypeMap, DataTypeUnion, DataTypeUnparsed} {
		for _, value := range []string{name, `"` + name + `"`, " " + name + " "} {
			_, err := ParseDataType(value)
			if err == nil {
				t.Errorf("ParseDataType(%q) = nil error, want an error", value)
				continue
			}
			if !strings.Contains(err.Error(), "JSON object") {
				t.Errorf("ParseDataType(%q) error = %v, want the JSON object hint", value, err)
			}
		}
	}
}
