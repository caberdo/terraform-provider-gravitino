# A custom policy is applied to metadata objects (catalogs, schemas, tables,
# filesets, topics, models) and managed through the custom policy content.
resource "gravitino_policy" "data_retention" {
  metalake = gravitino_metalake.example.name
  name     = "data_retention"
  comment  = "Retain data for compliance"

  policy_type = "custom"
  enabled     = true

  # One or more of CATALOG, SCHEMA, TABLE, FILESET, TOPIC, MODEL.
  supported_object_types = ["CATALOG", "SCHEMA", "TABLE"]

  properties = {
    key1 = "value1"
  }

  # The API accepts any JSON value per rule; because this map is string-typed in
  # Terraform, non-string server values are rendered as their JSON encoding
  # (the server value 123 is read back as "123").
  custom_rules = {
    rule1 = "123"
  }
}

# Gravitino 2.0.0 adds built-in policy types. Set exactly the content block
# that matches policy_type; the provider rejects content of another type.
resource "gravitino_policy" "compaction" {
  metalake    = gravitino_metalake.example.name
  name        = "compaction"
  comment     = "Compact small files every night"
  policy_type = "system_iceberg_compaction"
  enabled     = true

  iceberg_compaction {
    time_trigger      = "0 0 * * * ?"
    max_partition_num = 5
    rewrite_strategy  = "binpack"
  }
}

# system_row_filter, system_column_mask and system_access_control are
# experimental in Gravitino 2.0.0.
resource "gravitino_policy" "analyst_access" {
  metalake    = gravitino_metalake.example.name
  name        = "analyst_access"
  policy_type = "system_access_control"
  enabled     = true

  access_control {
    privileges       = ["SELECT_TABLE"]
    applicable_roles = ["analyst"]
  }
}
