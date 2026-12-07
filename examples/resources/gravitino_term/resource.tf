# A glossary term lives directly in a metalake. Term names are single path
# segments and may contain dots, so "session.events" is one term, not a nested
# name.
resource "gravitino_term" "session_events" {
  metalake   = gravitino_metalake.example.name
  name       = "session.events"
  definition = "A single interaction of a user with the product."
  status     = "APPROVED"

  synonyms = ["session event", "user event"]
  domains  = ["General"]
  broader  = ["event"]
  related  = ["page_view"]

  links = [{
    label = "Analytics handbook"
    url   = "https://example.com/handbook/session-events"
  }]

  source_ref = "https://example.com/glossary/session-events"

  properties = {
    owner_team = "analytics"
  }
}
