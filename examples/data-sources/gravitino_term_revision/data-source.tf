# Omit revision to read the newest visible revision.
data "gravitino_term_revision" "session_events_latest" {
  metalake = "example_metalake"
  term     = "session.events"
}

# Or pin a business revision ID returned by the revisions endpoint.
data "gravitino_term_revision" "session_events_revision" {
  metalake = "example_metalake"
  term     = "session.events"
  revision = 7
}
