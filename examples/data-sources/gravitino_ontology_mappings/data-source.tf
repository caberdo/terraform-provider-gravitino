# List the mappings of one semantic model.
data "gravitino_ontology_mappings" "flights" {
  metalake       = "example_metalake"
  catalog        = "example_catalog"
  schema         = "aviation"
  semantic_model = "Flights"
}

# List every mapping that references an ontology.
data "gravitino_ontology_mappings" "by_ontology" {
  metalake = "example_metalake"
  ontology = "Flights"
}
