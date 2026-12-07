data "gravitino_semantic_model" "sales" {
  metalake = gravitino_metalake.example.name
  catalog  = gravitino_catalog.hive.name
  schema   = gravitino_schema.example.name
  name     = "sales_model"
}

output "sales_total_revenue_expression" {
  value = data.gravitino_semantic_model.sales.definition.metrics[0].expression
}
