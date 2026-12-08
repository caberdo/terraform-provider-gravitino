data "gravitino_ontology_mapping" "flights" {
  metalake       = "example_metalake"
  catalog        = "example_catalog"
  schema         = "aviation"
  semantic_model = "Flights"
  name           = "flights_mapping"
}
