data "gravitino_semantic_model_metrics" "identifiers" {
  metalake = gravitino_metalake.example.name
  catalog  = gravitino_catalog.hive.name
  schema   = gravitino_schema.example.name
}

data "gravitino_semantic_model_metrics" "definitions" {
  metalake = gravitino_metalake.example.name
  catalog  = gravitino_catalog.hive.name
  schema   = gravitino_schema.example.name
  details  = true
}

output "metric_names" {
  value = [for identifier in data.gravitino_semantic_model_metrics.identifiers.identifiers : identifier.name]
}

output "metric_expressions" {
  value = [
    for entry in data.gravitino_semantic_model_metrics.definitions.metrics : entry.metric.expression
  ]
}
