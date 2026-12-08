# An ontology is a metalake-scoped document that describes the concepts of a
# business domain and the relationships between them. Requires Gravitino
# >= 2.0.0.
resource "gravitino_ontology" "flights" {
  metalake = gravitino_metalake.example.name
  name     = "Flights"
  comment  = "Ontology of flights into and out of airports"

  properties = {
    team = "aviation"
  }

  definition = {
    ai_context = jsonencode("Conceptual model of scheduled air travel")
    prefixes   = { ex = "https://example.com/aviation/" }
    requires   = ["COUNT[Airport] > 0"]

    annotations = {
      owner = jsonencode("data-platform")
    }

    ontology = [
      {
        concept     = "Airport"
        type        = "EntityType"
        description = "An airport flights depart from or arrive at"
        identify_by = ["code"]
        annotations = {
          iri = jsonencode("https://example.com/aviation/Airport")
        }

        relationships = [
          {
            name         = "code"
            multiplicity = "OneToOne"
            verbalizes   = ["{Airport} is identified by {AirportCode}"]
            roles        = [{ concept = "AirportCode" }]
          },
          {
            name         = "name"
            multiplicity = "ManyToOne"
            verbalizes   = ["{Airport} has {AirportName}"]
            roles        = [{ concept = "AirportName", name = "name" }]
          },
        ]
      },
      {
        concept = "AirportCode"
        type    = "ValueType"
        extends = ["String"]
      },
      {
        concept = "AirportName"
        type    = "ValueType"
        extends = ["String"]
      },
    ]
  }
}

# Instead of a native definition, an ontology can be imported from a standalone
# Apache Ossie document. The document is sent verbatim, so it can come from a
# var or a file("...") expression; changing it replaces the ontology.
resource "gravitino_ontology" "flights_ossie" {
  metalake = gravitino_metalake.example.name
  name     = "FlightsOssie"

  ossie_format = "yaml"
  ossie_document = <<-YAML
    version: 0.3.0.dev0
    name: FlightsOssie
    ontology:
    - concept: Airport
      type: EntityType
  YAML
}
