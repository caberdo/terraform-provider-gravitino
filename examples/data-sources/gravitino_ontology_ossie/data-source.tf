# Export an ontology as a standalone Ossie document. The document is returned
# verbatim, so it can be written to disk and imported again without loss.
data "gravitino_ontology_ossie" "flights" {
  metalake = "example_metalake"
  ontology = "Flights"
  format   = "yaml"
}

output "flights_ossie" {
  value = data.gravitino_ontology_ossie.flights.document
}
