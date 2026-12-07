data "gravitino_semantic_model_ossie" "sales" {
  metalake = gravitino_metalake.example.name
  catalog  = gravitino_catalog.hive.name
  schema   = gravitino_schema.example.name
  name     = "sales_model"
  format   = "yaml"
}

output "sales_ossie_document" {
  value = data.gravitino_semantic_model_ossie.sales.document
}
