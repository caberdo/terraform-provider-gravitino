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

// TestAccTagValues drives the value-bearing association through Terraform Core.
// It creates a tag first and uses that tag's computed id as the assignment
// value, so the assignments block plans a value that is only known after apply;
// a second step changes the value. The mock enforces the media-type contract:
// a value-bearing request must arrive with the v2 Content-Type.
func TestAccTagValues(t *testing.T) {
	var (
		mu              sync.Mutex
		tags            = map[string]*string{}
		lastContentType string
	)

	type tagValueEntry struct {
		Name  string  `json:"name"`
		Value *string `json:"value"`
	}

	apply := func(entries []json.RawMessage, add bool) {
		for _, raw := range entries {
			var name string
			if err := json.Unmarshal(raw, &name); err == nil {
				value := (*string)(nil)
				if add {
					tags[name] = value
				} else {
					delete(tags, name)
				}
				continue
			}
			var entry tagValueEntry
			if err := json.Unmarshal(raw, &entry); err != nil {
				continue
			}
			if add {
				tags[entry.Name] = entry.Value
			} else {
				delete(tags, entry.Name)
			}
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/version":
			fmt.Fprint(w, `{"code":0,"version":{"version":"2.0.0"}}`)

		case r.Method == http.MethodPost && r.URL.Path == "/api/metalakes/ml/tags":
			var body struct {
				Name string `json:"name"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			fmt.Fprintf(w, `{"code":0,"tag":{"name":%q,"audit":{"creator":"gravitino","createTime":"2023-12-08T03:41:25.595Z"},"inherited":false}}`, body.Name)

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/metalakes/ml/tags/"):
			name := strings.TrimPrefix(r.URL.Path, "/api/metalakes/ml/tags/")
			fmt.Fprintf(w, `{"code":0,"tag":{"name":%q,"audit":{"creator":"gravitino","createTime":"2023-12-08T03:41:25.595Z"},"inherited":false}}`, name)

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/metalakes/ml/tags/"):
			fmt.Fprint(w, `{"code":0,"dropped":true}`)

		case r.Method == http.MethodPost && r.URL.Path == "/api/metalakes/ml/objects/TABLE/sales.orders/tags":
			mu.Lock()
			lastContentType = r.Header.Get("Content-Type")
			var body struct {
				TagsToAdd    []json.RawMessage `json:"tagsToAdd"`
				TagsToRemove []json.RawMessage `json:"tagsToRemove"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			apply(body.TagsToRemove, false)
			apply(body.TagsToAdd, true)
			names := make([]string, 0, len(tags))
			for name := range tags {
				names = append(names, name)
			}
			mu.Unlock()
			encoded, _ := json.Marshal(names)
			fmt.Fprintf(w, `{"code":0,"names":%s}`, encoded)

		case r.Method == http.MethodGet && r.URL.Path == "/api/metalakes/ml/objects/TABLE/sales.orders/tags":
			mu.Lock()
			entries := make([]string, 0, len(tags))
			for name, value := range tags {
				if value == nil {
					entries = append(entries, fmt.Sprintf(`{"name":%q,"inherited":false}`, name))
					continue
				}
				entries = append(entries, fmt.Sprintf(`{"name":%q,"assignmentValues":[%q],"inherited":false}`, name, *value))
			}
			mu.Unlock()
			fmt.Fprintf(w, `{"code":0,"tags":[%s]}`, strings.Join(entries, ","))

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
resource "gravitino_tag" "env" {
  metalake = "ml"
  name     = "env"
}

resource "gravitino_tag_association" "this" {
  metalake         = "ml"
  object_type      = "TABLE"
  object_full_name = "sales.orders"
  tags             = []
  assignments = [
    {
      name  = gravitino_tag.env.name
      value = gravitino_tag.env.id
    },
  ]
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_tag.env", "id", "ml.env"),
					// allowed_values is omitted: the computed attribute must
					// settle on a known null, never on an unknown value.
					resource.TestCheckNoResourceAttr("gravitino_tag.env", "allowed_values"),
					resource.TestCheckResourceAttr("gravitino_tag_association.this", "tags.#", "0"),
					resource.TestCheckResourceAttr("gravitino_tag_association.this", "assignments.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs("gravitino_tag_association.this", "assignments.*", map[string]string{
						"name":  "env",
						"value": "ml.env",
					}),
				),
			},
			{
				// A changed value must reach the server through the v2 payload
				// and survive the refresh without a diff.
				Config: `
resource "gravitino_tag" "env" {
  metalake = "ml"
  name     = "env"
}

resource "gravitino_tag_association" "this" {
  metalake         = "ml"
  object_type      = "TABLE"
  object_full_name = "sales.orders"
  tags             = []
  assignments = [
    {
      name  = gravitino_tag.env.name
      value = "${gravitino_tag.env.id}-v2"
    },
  ]
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_tag_association.this", "assignments.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs("gravitino_tag_association.this", "assignments.*", map[string]string{
						"name":  "env",
						"value": "ml.env-v2",
					}),
					func(*terraform.State) error {
						mu.Lock()
						defer mu.Unlock()
						if lastContentType != "application/vnd.gravitino.v2+json" {
							return fmt.Errorf("last association Content-Type = %q, want the v2 media type", lastContentType)
						}
						return nil
					},
				),
			},
		},
	})
}
