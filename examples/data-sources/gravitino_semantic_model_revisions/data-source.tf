data "gravitino_semantic_model_revisions" "sales" {
  metalake = gravitino_metalake.example.name
  catalog  = gravitino_catalog.hive.name
  schema   = gravitino_schema.example.name
  name     = "sales_model"
}

output "sales_latest_revision" {
  value = data.gravitino_semantic_model_revisions.sales.revisions[0].revision
}
