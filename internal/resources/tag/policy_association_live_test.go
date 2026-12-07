package tag_test

import (
	"fmt"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/acceptance"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestLiveAccTagPolicyAssociation exercises the tag-policy association against a
// real Gravitino server. It creates the metalake, policy and tag first, then
// attaches the policy with both selector types.
func TestLiveAccTagPolicyAssociation(t *testing.T) {
	acceptance.SkipBefore(t, 2, 0, 0, "tag-policy associations")

	mlName := acceptance.UniqueName("tpalml")
	tagName := acceptance.UniqueName("tpa")
	policyName := acceptance.UniqueName("tppol")

	config := func(selectorType, selectorValue string) string {
		selector := fmt.Sprintf("selector_type = %q", selectorType)
		if selectorValue != "" {
			selector += fmt.Sprintf("\n  selector_value = %q", selectorValue)
		}
		return fmt.Sprintf(`
resource "gravitino_metalake" "this" {
  name    = %[1]q
  comment = "live tag-policy association metalake"
}

resource "gravitino_policy" "this" {
  metalake    = gravitino_metalake.this.name
  name        = %[2]q
  comment     = "live tag-policy association policy"
  policy_type = "custom"
  enabled     = true

  supported_object_types = ["TABLE"]
  custom_rules = {
    "effect" = "allow"
  }
}

resource "gravitino_tag" "this" {
  metalake       = gravitino_metalake.this.name
  name           = %[3]q
  comment        = "live tag-policy association tag"
  allowed_values = ["finance", "engineering"]
}

resource "gravitino_tag_policy_association" "this" {
  metalake = gravitino_metalake.this.name
  tag      = gravitino_tag.this.name
  policy   = gravitino_policy.this.name
  %[4]s
}
`, mlName, policyName, tagName, selector)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 acceptance.LivePreCheck(t),
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config("ALL_VALUES", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_tag_policy_association.this", "selector_type", "ALL_VALUES"),
					resource.TestCheckResourceAttr("gravitino_tag_policy_association.this", "id",
						mlName+"."+tagName+"."+policyName+".ALL_VALUES"),
				),
			},
			{
				// A changed selector forces a replacement: the old association
				// is deleted and the new one is attached.
				Config: config("TAG_VALUE", "finance"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_tag_policy_association.this", "selector_type", "TAG_VALUE"),
					resource.TestCheckResourceAttr("gravitino_tag_policy_association.this", "selector_value", "finance"),
					resource.TestCheckResourceAttr("gravitino_tag_policy_association.this", "id",
						mlName+"."+tagName+"."+policyName+".TAG_VALUE.finance"),
				),
			},
		},
	})
}
