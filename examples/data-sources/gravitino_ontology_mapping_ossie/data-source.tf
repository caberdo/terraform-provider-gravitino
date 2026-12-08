# Export a mapping as a standalone Ossie document. The document is returned
# verbatim, so it can be written to disk and imported again without loss.
data "gravitino_ontology_mapping_ossie" "flights" {
  metalake       = "example_metalake"
  catalog        = "example_catalog"
  schema         = "aviation"
  semantic_model = "Flights"
  mapping        = "flights_mapping"
  format         = "json"
}

output "flights_mapping_ossie" {
  value = data.gravitino_ontology_mapping_ossie.flights.document
}
