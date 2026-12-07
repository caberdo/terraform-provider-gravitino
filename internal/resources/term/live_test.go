package term_test

import (
	"fmt"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/acceptance"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestLiveAccTermResource exercises the glossary term resource and the read
// data sources against a real Gravitino server. It skips on a server that
// predates 2.0.0, which introduced the terms API.
func TestLiveAccTermResource(t *testing.T) {
	acceptance.SkipBefore(t, 2, 0, 0, "the gravitino_term resource")

	mlName := acceptance.UniqueName("termml")
	// A dotted name proves that the term name stays one path segment.
	termName := acceptance.UniqueName("term") + ".events"

	config := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live glossary term metalake"
}

resource "gravitino_term" "this" {
  metalake   = gravitino_metalake.this.name
  name       = %[2]q
  definition = "A single interaction of a user with the product."

  synonyms = ["session event"]
  domains  = ["General"]

  links = [{
    label = "Handbook"
    url   = "https://example.com/handbook/session-events"
  }]

  properties = {
    owner_team = "analytics"
  }
}

data "gravitino_term" "this" {
  metalake = gravitino_metalake.this.name
  name     = gravitino_term.this.name
}

data "gravitino_terms" "this" {
  metalake      = gravitino_metalake.this.name
  # Referencing the resource makes the data source wait for the create; with a
  # literal the read can run first and legitimately return no terms.
  name_contains = gravitino_term.this.name
}

data "gravitino_term_revision" "this" {
  metalake = gravitino_metalake.this.name
  term     = gravitino_term.this.name
}
`, mlName, termName)

	updatedConfig := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live glossary term metalake"
}

resource "gravitino_term" "this" {
  metalake   = gravitino_metalake.this.name
  name       = %[2]q
  definition = "A revised definition of a user session event."

  synonyms = ["session event", "user event"]
  domains  = ["General"]

  links = [{
    url = "https://example.com/new"
  }]

  properties = {
    owner_team = "marketing"
    retention  = "30d"
  }
}

data "gravitino_term" "this" {
  metalake = gravitino_metalake.this.name
  name     = gravitino_term.this.name
}

data "gravitino_terms" "this" {
  metalake      = gravitino_metalake.this.name
  # Referencing the resource makes the data source wait for the create; with a
  # literal the read can run first and legitimately return no terms.
  name_contains = gravitino_term.this.name
}

data "gravitino_term_revision" "this" {
  metalake = gravitino_metalake.this.name
  term     = gravitino_term.this.name
}
`, mlName, termName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 acceptance.LivePreCheck(t),
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_term.this", "name", termName),
					resource.TestCheckResourceAttr("gravitino_term.this", "id", mlName+"."+termName),
					resource.TestCheckResourceAttr("gravitino_term.this", "definition", "A single interaction of a user with the product."),
					resource.TestCheckTypeSetElemAttr("gravitino_term.this", "synonyms.*", "session event"),
					resource.TestCheckResourceAttr("gravitino_term.this", "links.0.url", "https://example.com/handbook/session-events"),
					resource.TestCheckResourceAttr("gravitino_term.this", "properties.owner_team", "analytics"),
					resource.TestCheckResourceAttrSet("gravitino_term.this", "revision_token"),
					resource.TestCheckResourceAttrSet("gravitino_term.this", "status"),
					resource.TestCheckResourceAttrSet("gravitino_term.this", "audit.creator"),

					resource.TestCheckResourceAttr("data.gravitino_term.this", "name", termName),
					resource.TestCheckResourceAttr("data.gravitino_term.this", "definition", "A single interaction of a user with the product."),
					resource.TestCheckResourceAttr("data.gravitino_terms.this", "terms.#", "1"),
					resource.TestCheckResourceAttrSet("data.gravitino_term_revision.this", "revision"),
					resource.TestCheckResourceAttrSet("data.gravitino_term_revision.this", "publication.state"),
				),
			},
			{
				Config: updatedConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_term.this", "definition", "A revised definition of a user session event."),
					resource.TestCheckResourceAttr("gravitino_term.this", "synonyms.#", "2"),
					resource.TestCheckResourceAttr("gravitino_term.this", "links.0.url", "https://example.com/new"),
					resource.TestCheckResourceAttr("gravitino_term.this", "properties.retention", "30d"),
				),
			},
			{
				ResourceName:      "gravitino_term.this",
				ImportState:       true,
				ImportStateId:     mlName + "." + termName,
				ImportStateVerify: true,
				// The server returns publication metadata only on the create or
				// update response; a GET omits it, so an import cannot rebuild it.
				ImportStateVerifyIgnore: []string{"publication"},
			},
		},
	})
}
