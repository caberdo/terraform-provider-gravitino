# An ontology mapping maps the concepts and relationships of an ontology onto a
# semantic model. The API nests mappings under a semantic model, so the resource
# keeps that scope. Requires Gravitino >= 2.0.0.
resource "gravitino_ontology_mapping" "flights" {
  metalake       = gravitino_metalake.example.name
  catalog        = gravitino_catalog.hive.name
  schema         = "aviation"
  semantic_model = "Flights"
  name           = "flights_mapping"
  ontology       = gravitino_ontology.flights.name
  comment        = "Maps the Flights ontology onto the Flights semantic model"

  properties = {
    team = "aviation"
  }

  definition = {
    concept_mappings = [
      {
        concept = "Airport"

        object_mappings = [
          {
            # Recursive referent mappings are JSON text, because the API nests
            # `referentMappings` inside itself. Use the API's field names.
            referent_mappings = jsonencode([
              { relationship = "code", expression = "AIRPORT.code" },
            ])
          },
        ]

        link_mappings = [
          {
            relationship = "name"

            object_mapping = {
              referent_mappings = jsonencode([
                { relationship = "code", expression = "AIRPORT.code" },
              ])
            }

            children = jsonencode([
              {
                relationship  = "name"
                objectMapping = { concept = "AirportName", expression = "AIRPORT.name" }
              },
            ])
          },
        ]
      },
    ]

    nonportable_extensions = [
      {
        vendor_name = "example-vendor"
        data = {
          rule = jsonencode({ severity = "warning" })
        }
      },
    ]
  }
}

# A mapping can also be imported from a standalone Ossie mapping document. The
# document is sent verbatim, so it can come from a var or a file("...") expression.
resource "gravitino_ontology_mapping" "flights_ossie" {
  metalake       = gravitino_metalake.example.name
  catalog        = gravitino_catalog.hive.name
  schema         = "aviation"
  semantic_model = "Flights"
  name           = "flights_mapping_ossie"
  ontology       = gravitino_ontology.flights.name

  ossie_format = "yaml"
  ossie_document = <<-YAML
    version: 0.3.0.dev0
    name: flights_mapping_ossie
    ontology_ref:
      name: Flights
  YAML
}
