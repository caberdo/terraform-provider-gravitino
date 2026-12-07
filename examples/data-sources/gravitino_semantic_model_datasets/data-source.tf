data "gravitino_semantic_model_datasets" "orders" {
  metalake         = gravitino_metalake.example.name
  object_type      = "table"
  object_full_name = "${gravitino_catalog.hive.name}.${gravitino_schema.example.name}.orders"
}

output "orders_datasets" {
  value = [for dataset in data.gravitino_semantic_model_datasets.orders.datasets : dataset.name]
}
