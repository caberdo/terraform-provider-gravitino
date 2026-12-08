package catalog_test

import (
	"fmt"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/acceptance"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestLiveAccCatalogResource(t *testing.T) {
	mlName := acceptance.UniqueName("catml")
	catName := acceptance.UniqueName("hive")
	principal := acceptance.ExpectedPrincipal(t)

	cfg := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live catalog metalake"
}

resource "gravitino_catalog" "this" {
  metalake         = gravitino_metalake.this.name
  name             = %[2]q
  type             = "relational"
  catalog_provider = "hive"
  comment          = "live hive catalog"
  properties = {
    "metastore.uris" = "thrift://live-dummy:9083"
  }
}
`, mlName, catName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 acceptance.LivePreCheck(t),
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_catalog.this", "name", catName),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "type", "relational"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "catalog_provider", "hive"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "comment", "live hive catalog"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "id", mlName+"."+catName),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "properties.metastore.uris", "thrift://live-dummy:9083"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "audit.creator", principal),
					resource.TestCheckResourceAttrSet("gravitino_catalog.this", "audit.create_time"),
				),
			},
		},
	})
}

// TestLiveAccCatalogResourceHiddenProperties proves against a real Gravitino
// server that a hidden catalog property (an S3 credential) keeps its configured
// value in state. Gravitino 2.0.0 masks hidden property values as "******" in
// API responses and omits reserved+hidden properties; storing the mask made the
// apply fail with "inconsistent values for sensitive attribute". The implicit
// post-apply plan check also proves the masked read does not create a diff.
func TestLiveAccCatalogResourceHiddenProperties(t *testing.T) {
	mlName := acceptance.UniqueName("secretml")
	catName := acceptance.UniqueName("secretcat")

	cfg := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name = %[1]q
}

resource "gravitino_catalog" "this" {
  metalake         = gravitino_metalake.this.name
  name             = %[2]q
  type             = "fileset"
  catalog_provider = "fileset"
  properties = {
    "s3-access-key-id"     = "AKIA_LIVE_TEST"
    "s3-secret-access-key" = "LIVE_TEST_SECRET"
  }
}
`, mlName, catName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 acceptance.LivePreCheck(t),
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_catalog.this", "properties.%", "2"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "properties.s3-access-key-id", "AKIA_LIVE_TEST"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "properties.s3-secret-access-key", "LIVE_TEST_SECRET"),
					resource.TestCheckNoResourceAttr("gravitino_catalog.this", "properties.in-use"),
				),
			},
		},
	})
}

// TestLiveAccCatalogResourceUpdateProperties exercises the parts of the catalog
// resource that the Hive-based live test cannot reach on a server without a
// Hive metastore: a fileset-provider catalog with properties, an in-place
// comment/property update, a rename and an import. The server adds its own
// "in-use" property, which must never leak into state.
func TestLiveAccCatalogResourceUpdateProperties(t *testing.T) {
	mlName := acceptance.UniqueName("catuml")
	catName := acceptance.UniqueName("fileset")
	newCatName := catName + "_renamed"

	cfgCreate := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live catalog update metalake"
}

resource "gravitino_catalog" "this" {
  metalake         = gravitino_metalake.this.name
  name             = %[2]q
  type             = "fileset"
  catalog_provider = "fileset"
  comment          = "live fileset catalog"
  properties = {
    env = "dev"
  }
}
`, mlName, catName)

	cfgUpdate := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live catalog update metalake"
}

resource "gravitino_catalog" "this" {
  metalake         = gravitino_metalake.this.name
  name             = %[2]q
  type             = "fileset"
  catalog_provider = "fileset"
  comment          = "live fileset catalog (updated)"
  properties = {
    env   = "prod"
    extra = "value"
  }
}
`, mlName, newCatName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 acceptance.LivePreCheck(t),
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfgCreate,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_catalog.this", "id", mlName+"."+catName),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "comment", "live fileset catalog"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "properties.%", "1"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "properties.env", "dev"),
					resource.TestCheckNoResourceAttr("gravitino_catalog.this", "properties.in-use"),
				),
			},
			{
				Config: cfgUpdate,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_catalog.this", "id", mlName+"."+newCatName),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "name", newCatName),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "comment", "live fileset catalog (updated)"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "properties.%", "2"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "properties.env", "prod"),
					resource.TestCheckResourceAttr("gravitino_catalog.this", "properties.extra", "value"),
					resource.TestCheckNoResourceAttr("gravitino_catalog.this", "properties.in-use"),
				),
			},
			{
				ResourceName:      "gravitino_catalog.this",
				ImportState:       true,
				ImportStateId:     mlName + "." + newCatName,
				ImportStateVerify: true,
			},
		},
	})
}
