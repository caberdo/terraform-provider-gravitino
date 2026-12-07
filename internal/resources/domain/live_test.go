package domain_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/acceptance"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// checkDomainNames asserts that the list contains every wanted domain without
// pinning the total. A Gravitino 2.0.0 metalake already holds the built-in
// "General" domain, and a live server may keep domains other tests created, so
// an exact count is not stable; membership of the created domains is.
func checkDomainNames(resourceName string, want ...string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource %s not found in state", resourceName)
		}

		count, err := strconv.Atoi(rs.Primary.Attributes["domains.#"])
		if err != nil {
			return fmt.Errorf("reading domains.# of %s: %w", resourceName, err)
		}

		got := make([]string, 0, count)
		present := make(map[string]struct{}, count)
		for i := 0; i < count; i++ {
			name := rs.Primary.Attributes[fmt.Sprintf("domains.%d.name", i)]
			got = append(got, name)
			present[name] = struct{}{}
		}
		for _, name := range want {
			if _, ok := present[name]; !ok {
				return fmt.Errorf("%s does not list domain %q; listed %d domain(s): %v", resourceName, name, count, got)
			}
		}
		return nil
	}
}

// TestLiveAccDomainResource exercises the domain resource against a real
// Gravitino 2.0.0 server: create with a new backing tag, publish, nest a child
// under it, read the membership data sources, then rename the parent and change
// comment and properties in place.
//
// The domain API only exists from Gravitino 2.0.0 on, so the test skips on an
// older server instead of failing.
func TestLiveAccDomainResource(t *testing.T) {
	acceptance.SkipBefore(t, 2, 0, 0, "gravitino_domain")

	mlName := acceptance.UniqueName("domml")
	topName := acceptance.UniqueName("dom")
	renamedTop := topName + "_renamed"
	childName := acceptance.UniqueName("subdom")
	topTag := acceptance.UniqueName("domtag")
	childTag := acceptance.UniqueName("subdomtag")

	cfg := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live domain metalake"
}

resource "gravitino_domain" "top" {
  metalake   = gravitino_metalake.this.name
  name       = %[2]q
  comment    = "live top domain"
  status     = "published"
  properties = { team = "finance" }

  backing_tag = {
    name   = %[4]q
    create = true
  }
}

resource "gravitino_domain" "child" {
  metalake = gravitino_metalake.this.name
  name     = %[3]q
  parent   = gravitino_domain.top.name
  status   = "published"

  backing_tag = {
    name   = %[5]q
    create = true
  }
}

data "gravitino_domains" "all" {
  metalake   = gravitino_metalake.this.name
  depends_on = [gravitino_domain.child]
}

data "gravitino_domain" "top" {
  metalake = gravitino_metalake.this.name
  name     = gravitino_domain.top.name
}

data "gravitino_domain_objects" "top" {
  metalake   = gravitino_metalake.this.name
  domain     = gravitino_domain.top.name
  depends_on = [gravitino_domain.child]
}
`, mlName, topName, childName, topTag, childTag)

	renamedCfg := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live domain metalake"
}

resource "gravitino_domain" "top" {
  metalake   = gravitino_metalake.this.name
  name       = %[2]q
  comment    = "live top domain renamed"
  status     = "published"
  properties = { team = "finance", region = "eu" }

  backing_tag = {
    name   = %[4]q
    create = true
  }
}

resource "gravitino_domain" "child" {
  metalake = gravitino_metalake.this.name
  name     = %[3]q
  parent   = gravitino_domain.top.name
  status   = "published"

  backing_tag = {
    name   = %[5]q
    create = true
  }
}
`, mlName, renamedTop, childName, topTag, childTag)

	resource.Test(t, resource.TestCase{
		PreCheck:                 acceptance.LivePreCheck(t),
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_domain.top", "id", mlName+"."+topName),
					resource.TestCheckResourceAttr("gravitino_domain.top", "status", "published"),
					resource.TestCheckResourceAttr("gravitino_domain.top", "backing_tag.name", topTag),
					resource.TestCheckResourceAttr("gravitino_domain.top", "properties.team", "finance"),
					resource.TestCheckResourceAttr("gravitino_domain.child", "parent", topName),
					resource.TestCheckResourceAttr("gravitino_domain.child", "status", "published"),
					resource.TestCheckResourceAttrSet("gravitino_domain.top", "audit.creator"),
					// The list includes both the created domains; the metalake may
					// also hold the built-in "General" domain, so do not pin a total.
					checkDomainNames("data.gravitino_domains.all", topName, childName),
					resource.TestCheckResourceAttr("data.gravitino_domain.top", "status", "published"),
					resource.TestCheckResourceAttr("data.gravitino_domain.top", "backing_tag.name", topTag),
					resource.TestCheckResourceAttr("data.gravitino_domain_objects.top", "objects.#", "0"),
				),
			},
			{
				// Renaming the parent changes the child's parent attribute in
				// place; the comment and properties update through the same PUT.
				Config: renamedCfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_domain.top", "id", mlName+"."+renamedTop),
					resource.TestCheckResourceAttr("gravitino_domain.top", "comment", "live top domain renamed"),
					resource.TestCheckResourceAttr("gravitino_domain.top", "properties.region", "eu"),
					resource.TestCheckResourceAttr("gravitino_domain.child", "parent", renamedTop),
				),
			},
		},
	})
}
