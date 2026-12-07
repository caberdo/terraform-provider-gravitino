resource "gravitino_fileset" "managed" {
  metalake = gravitino_metalake.example.name
  catalog  = gravitino_catalog.fileset.name
  schema   = gravitino_schema.example.name
  name     = "ml_datasets"
  type     = "managed"
  comment  = "Managed fileset for ML training data"
}

resource "gravitino_fileset" "external" {
  metalake        = gravitino_metalake.example.name
  catalog         = gravitino_catalog.fileset.name
  schema          = gravitino_schema.example.name
  name            = "raw_data"
  type            = "external"
  storage_location = "s3a://datalake/raw"
  comment         = "External fileset for raw data ingestion"
  properties = {
    "read-only" = "true"
  }
}

# On Gravitino 2.0.0 or newer, changing `type` on this resource converts the
# fileset in place through the updateType request: it keeps its identity,
# storage location and files. Converting to "external" keeps the data when the
# fileset is later destroyed; converting to "managed" hands the data to
# Gravitino, which then deletes it on destroy. On an older server the change
# cannot be applied in place, so Terraform replaces the fileset and destroys
# its data with it.
