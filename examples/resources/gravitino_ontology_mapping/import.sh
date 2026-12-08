# Import an existing mapping by metalake, catalog, schema, semantic model and
# mapping name. The semantic model name must not contain a dot; the mapping name
# may.
terraform import gravitino_ontology_mapping.flights my_metalake.my_catalog.aviation.Flights.flights_mapping
