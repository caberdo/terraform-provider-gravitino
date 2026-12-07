package tag_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAccTagPolicyAssociationResource drives create, refresh and destroy
// through Terraform Core on a mock that reports Gravitino 2.0.0. It covers both
// selector types and the replacement a selector change forces (Gravitino has no
// update endpoint), and records the DELETE so destroy is proven against the real
// endpoint rather than a state drop.
func TestAccTagPolicyAssociationResource(t *testing.T) {
	var (
		mu        sync.Mutex
		selectors = map[string]string{}
		created   []string
		deleted   []string
	)

	const pathPrefix = "/api/metalakes/ml/tags/PII/policies"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/version":
			fmt.Fprint(w, `{"code":0,"version":{"version":"2.0.0","compileDate":"2026-01-01","gitCommit":"abc"}}`)

		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, pathPrefix+"/"):
			policy := strings.TrimPrefix(r.URL.Path, pathPrefix+"/")
			var body struct {
				Selector struct {
					Type  string  `json:"type"`
					Value *string `json:"value"`
				} `json:"selector"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			selector := body.Selector.Type
			if body.Selector.Value != nil {
				selector += ":" + *body.Selector.Value
			}
			mu.Lock()
			selectors[policy] = selector
			created = append(created, policy+"="+selector)
			mu.Unlock()
			fmt.Fprintf(w, `{"code":0,"policy":%q,"tag":"PII","selector":{"type":%q}}`, policy, body.Selector.Type)

		case r.Method == http.MethodGet && r.URL.Path == pathPrefix:
			mu.Lock()
			entries := make([]string, 0, len(selectors))
			for policy, selector := range selectors {
				parts := strings.SplitN(selector, ":", 2)
				selectorJSON := fmt.Sprintf(`{"type":%q}`, parts[0])
				if len(parts) == 2 {
					selectorJSON = fmt.Sprintf(`{"type":%q,"value":%q}`, parts[0], parts[1])
				}
				entries = append(entries, fmt.Sprintf(`{"policy":{"name":%q,"policyType":"custom","enabled":true},"selector":%s}`, policy, selectorJSON))
			}
			mu.Unlock()
			fmt.Fprintf(w, `{"code":0,"associations":[%s]}`, strings.Join(entries, ","))

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, pathPrefix+"/"):
			policy := strings.TrimPrefix(r.URL.Path, pathPrefix+"/")
			mu.Lock()
			delete(selectors, policy)
			deleted = append(deleted, policy)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)

		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: tagTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_tag_policy_association" "this" {
  metalake       = "ml"
  tag            = "PII"
  policy         = "masking"
  selector_type  = "TAG_VALUE"
  selector_value = "finance"
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_tag_policy_association.this", "id", "ml.PII.masking.TAG_VALUE.finance"),
					resource.TestCheckResourceAttr("gravitino_tag_policy_association.this", "selector_type", "TAG_VALUE"),
					resource.TestCheckResourceAttr("gravitino_tag_policy_association.this", "selector_value", "finance"),
					func(*terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						for _, entry := range created {
							if entry == "masking=TAG_VALUE:finance" {
								return nil
							}
						}
						return fmt.Errorf("created associations = %v, want masking=TAG_VALUE:finance", created)
					},
				),
			},
			{
				// Every attribute forces a replacement, so the old association is
				// deleted first and the new selector is attached with a fresh
				// POST. No update request exists in the API.
				Config: `
resource "gravitino_tag_policy_association" "this" {
  metalake      = "ml"
  tag           = "PII"
  policy        = "masking"
  selector_type = "ALL_VALUES"
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_tag_policy_association.this", "id", "ml.PII.masking.ALL_VALUES"),
					resource.TestCheckResourceAttr("gravitino_tag_policy_association.this", "selector_type", "ALL_VALUES"),
					resource.TestCheckNoResourceAttr("gravitino_tag_policy_association.this", "selector_value"),
					func(*terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if len(deleted) == 0 {
							return fmt.Errorf("changing the selector did not delete the previous association")
						}
						last := created[len(created)-1]
						if last != "masking=ALL_VALUES" {
							return fmt.Errorf("last created association = %q, want masking=ALL_VALUES", last)
						}
						return nil
					},
				),
			},
		},
		CheckDestroy: func(*terraform.State) error {
			mu.Lock()
			defer mu.Unlock()
			// One DELETE for the replacement in step 2 and one for the final
			// destroy.
			if len(deleted) != 2 || deleted[0] != "masking" || deleted[1] != "masking" {
				return fmt.Errorf("deleted associations = %v, want [masking masking]", deleted)
			}
			return nil
		},
	})
}
