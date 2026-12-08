package policy_test

import (
	"fmt"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/acceptance"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestLiveAccPolicyResource exercises the custom policy resource against a real
// Gravitino server.
//
// The assertions on supported_object_types pin the case handling: Gravitino accepts any
// casing on input but always serialises the values in lower case, so the provider has to
// canonicalise what it reads back, otherwise every apply fails with "Provider produced
// inconsistent result after apply".
func TestLiveAccPolicyResource(t *testing.T) {
	mlName := acceptance.UniqueName("polml")
	polName := acceptance.UniqueName("pol")

	cfg := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live policy metalake"
}

resource "gravitino_policy" "this" {
  metalake    = gravitino_metalake.this.name
  name        = %[2]q
  comment     = "live policy"
  policy_type = "custom"
  enabled     = true

  supported_object_types = ["SCHEMA", "TABLE"]
  custom_rules = {
    "effect"   = "allow"
    "subjects" = "analytics-team"
  }
}
`, mlName, polName)

	updatedCfg := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live policy metalake"
}

resource "gravitino_policy" "this" {
  metalake    = gravitino_metalake.this.name
  name        = %[2]q
  comment     = "live policy updated"
  policy_type = "custom"
  enabled     = false

  supported_object_types = ["SCHEMA"]
  custom_rules = {
    "effect"   = "allow"
    "subjects" = "analytics-team,reporting-users"
  }
}
`, mlName, polName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 acceptance.LivePreCheck(t),
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_policy.this", "name", polName),
					resource.TestCheckResourceAttr("gravitino_policy.this", "policy_type", "custom"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "enabled", "true"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "supported_object_types.#", "2"),
					resource.TestCheckTypeSetElemAttr("gravitino_policy.this", "supported_object_types.*", "SCHEMA"),
					resource.TestCheckTypeSetElemAttr("gravitino_policy.this", "supported_object_types.*", "TABLE"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "custom_rules.effect", "allow"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "id", mlName+"."+polName),
					resource.TestCheckResourceAttrSet("gravitino_policy.this", "audit.creator"),
				),
			},
			{
				Config: updatedCfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_policy.this", "comment", "live policy updated"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "enabled", "false"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "supported_object_types.#", "1"),
					resource.TestCheckTypeSetElemAttr("gravitino_policy.this", "supported_object_types.*", "SCHEMA"),
				),
			},
		},
	})
}

// TestLiveAccPolicyResourceCompaction exercises a built-in maintenance policy
// against a real Gravitino server. The built-in policy types were added by
// 2.0.0, so the test skips on an older server.
func TestLiveAccPolicyResourceCompaction(t *testing.T) {
	acceptance.SkipBefore(t, 2, 0, 0, "the built-in system_iceberg_compaction policy type")

	mlName := acceptance.UniqueName("polml")
	polName := acceptance.UniqueName("compact")

	cfg := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live built-in policy metalake"
}

resource "gravitino_policy" "this" {
  metalake    = gravitino_metalake.this.name
  name        = %[2]q
  comment     = "live compaction policy"
  policy_type = "system_iceberg_compaction"
  enabled     = true

  iceberg_compaction {
    time_trigger      = "0 0 * * * ?"
    max_partition_num = 5
    rewrite_strategy  = "binpack"
  }
}
`, mlName, polName)

	updatedCfg := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live built-in policy metalake"
}

resource "gravitino_policy" "this" {
  metalake    = gravitino_metalake.this.name
  name        = %[2]q
  comment     = "live compaction policy updated"
  policy_type = "system_iceberg_compaction"
  enabled     = true

  iceberg_compaction {
    time_trigger      = "0 0 * * * ?"
    max_partition_num = 7
    rewrite_strategy  = "binpack"
  }
}
`, mlName, polName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 acceptance.LivePreCheck(t),
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_policy.this", "policy_type", "system_iceberg_compaction"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "iceberg_compaction.max_partition_num", "5"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "iceberg_compaction.time_trigger", "0 0 * * * ?"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "supported_object_types.#", "0"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "id", mlName+"."+polName),
				),
			},
			{
				Config: updatedCfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_policy.this", "comment", "live compaction policy updated"),
					resource.TestCheckResourceAttr("gravitino_policy.this", "iceberg_compaction.max_partition_num", "7"),
				),
			},
		},
	})
}

// TestLiveAccPolicyResourceAccessControl exercises an experimental built-in
// access-control policy against a real Gravitino 2.0.0 server.
func TestLiveAccPolicyResourceAccessControl(t *testing.T) {
	acceptance.SkipBefore(t, 2, 0, 0, "the built-in system_access_control policy type")

	mlName := acceptance.UniqueName("polml")
	polName := acceptance.UniqueName("access")
	roleName := acceptance.UniqueName("polrole")

	cfg := fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live access-control policy metalake"
}

# The access-control policy validates that every named role exists, so create one
# first instead of naming a role the fresh metalake does not have.
resource "gravitino_role" "this" {
  metalake = gravitino_metalake.this.name
  name     = %[3]q

  securable_objects = [
    {
      full_name = gravitino_metalake.this.name
      type      = "METALAKE"
      privileges = [
        { name = "CREATE_CATALOG", condition = "ALLOW" },
      ]
    },
  ]
}

resource "gravitino_policy" "this" {
  metalake    = gravitino_metalake.this.name
  name        = %[2]q
  comment     = "live access-control policy"
  policy_type = "system_access_control"
  enabled     = true

  access_control {
    privileges       = ["SELECT_TABLE"]
    applicable_roles = [gravitino_role.this.name]
  }
}
`, mlName, polName, roleName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 acceptance.LivePreCheck(t),
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_policy.this", "policy_type", "system_access_control"),
					resource.TestCheckTypeSetElemAttr("gravitino_policy.this", "access_control.privileges.*", "SELECT_TABLE"),
					resource.TestCheckTypeSetElemAttr("gravitino_policy.this", "access_control.applicable_roles.*", roleName),
					resource.TestCheckResourceAttr("gravitino_policy.this", "supported_object_types.#", "0"),
				),
			},
		},
	})
}
