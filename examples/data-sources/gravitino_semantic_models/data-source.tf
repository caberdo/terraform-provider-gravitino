data "gravitino_semantic_models" "all" {
  metalake = gravitino_metalake.example.name
  catalog  = gravitino_catalog.hive.name
  schema   = gravitino_schema.example.name
}

output "semantic_model_names" {
  value = [for model in data.gravitino_semantic_models.all.semantic_models : model.name]
}
