package domain_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/provider"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func domainTestAccProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"gravitino": providerserver.NewProtocol6WithError(provider.New("test")()),
	}
}

// fakeDomainServer keeps one domain in memory and implements the endpoints of
// domains.yaml the resource uses, so a TestAcc step exercises the whole chain:
// provider Configure, plan, apply, refresh and destroy.
type fakeDomainServer struct {
	mu     sync.Mutex
	domain models.Domain
	exists bool
}

func newFakeDomainServer() *fakeDomainServer {
	return &fakeDomainServer{}
}

func (f *fakeDomainServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")

	path := r.URL.Path
	switch {
	case path == "/api/version":
		fmt.Fprint(w, `{"code":0,"version":{"version":"2.0.0","compileDate":"2026-01-01","gitCommit":"abc"}}`)
		return
	case r.Method == http.MethodPost && path == "/api/metalakes/ml/domains":
		var req models.DomainCreateRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		comment := ""
		if req.Comment != nil {
			comment = *req.Comment
		}
		f.domain = models.Domain{
			Name:       req.Name,
			Comment:    comment,
			Properties: req.Properties,
			Status:     models.DomainStatusDraft,
			Parent:     req.Parent,
			Audit:      fakeAudit(),
		}
		if req.BackingTag != nil {
			f.domain.BackingTag = &models.DomainBackingTag{Name: req.BackingTag.Name}
		}
		f.exists = true
		f.writeDomain(w)
		return
	}

	if !f.exists {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code": 1003, "type": "NoSuchDomainException", "message": "no such domain"}`)
		return
	}

	switch {
	case r.Method == http.MethodGet:
		f.writeDomain(w)
	case r.Method == http.MethodDelete && strings.HasSuffix(path, "/parent"):
		f.domain.Parent = nil
		f.writeDomain(w)
	case r.Method == http.MethodDelete:
		f.exists = false
		fmt.Fprint(w, `{"code": 0, "dropped": true}`)
	case r.Method == http.MethodPut && strings.HasSuffix(path, "/parent"):
		var req models.DomainParentSetRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.domain.Parent = &req.Parent
		f.writeDomain(w)
	case r.Method == http.MethodPut && strings.HasSuffix(path, "/backingTag"):
		var req models.DomainBackingTagSetRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.BackingTag == nil {
			f.domain.BackingTag = nil
		} else {
			f.domain.BackingTag = &models.DomainBackingTag{Name: req.BackingTag.Name}
		}
		f.writeDomain(w)
	case r.Method == http.MethodPut:
		var req models.DomainUpdatesRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.applyUpdates(req.Updates)
		f.writeDomain(w)
	case r.Method == http.MethodPatch:
		var req models.DomainSetRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.domain.Status = req.Status
		f.writeDomain(w)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		fmt.Fprint(w, `{"code": 1000, "type": "RESTException", "message": "unsupported method"}`)
	}
}

// applyUpdates decodes the polymorphic updates array by its @type discriminator.
func (f *fakeDomainServer) applyUpdates(updates []interface{}) {
	for _, raw := range updates {
		encoded, err := json.Marshal(raw)
		if err != nil {
			continue
		}
		var discriminator struct {
			Type string `json:"@type"`
		}
		if err := json.Unmarshal(encoded, &discriminator); err != nil {
			continue
		}

		switch discriminator.Type {
		case "rename":
			var req models.RenameDomainRequest
			_ = json.Unmarshal(encoded, &req)
			f.domain.Name = req.NewName
		case "updateComment":
			var req models.UpdateDomainCommentRequest
			_ = json.Unmarshal(encoded, &req)
			if req.NewComment != nil {
				f.domain.Comment = *req.NewComment
			} else {
				f.domain.Comment = ""
			}
		case "setProperty":
			var req models.SetDomainPropertyRequest
			_ = json.Unmarshal(encoded, &req)
			if f.domain.Properties == nil {
				f.domain.Properties = map[string]string{}
			}
			f.domain.Properties[req.Property] = req.Value
		case "removeProperty":
			var req models.RemoveDomainPropertyRequest
			_ = json.Unmarshal(encoded, &req)
			delete(f.domain.Properties, req.Property)
		}
	}
}

func (f *fakeDomainServer) writeDomain(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(models.DomainResponse{Code: 0, Domain: f.domain})
}

func fakeAudit() *models.Audit {
	created := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	return &models.Audit{Creator: "user", CreateTime: &created}
}

// TestAccDomainResource drives create, in-place updates (comment, properties,
// status, parent and backing tag), import and destroy through Terraform Core
// against the stateful mock.
func TestAccDomainResource(t *testing.T) {
	server := httptest.NewServer(newFakeDomainServer())
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: domainTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_domain" "this" {
  metalake   = "ml"
  name       = "Finance"
  comment    = "Finance domain"
  properties = { owner = "finance-team" }

  backing_tag = {
    name = "finance"
  }
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_domain.this", "id", "ml.Finance"),
					resource.TestCheckResourceAttr("gravitino_domain.this", "status", "draft"),
					resource.TestCheckNoResourceAttr("gravitino_domain.this", "parent"),
					resource.TestCheckResourceAttr("gravitino_domain.this", "backing_tag.name", "finance"),
					resource.TestCheckResourceAttr("gravitino_domain.this", "backing_tag.create", "false"),
					resource.TestCheckResourceAttr("gravitino_domain.this", "properties.owner", "finance-team"),
					resource.TestCheckResourceAttrSet("gravitino_domain.this", "audit.creator"),
				),
			},
			{
				Config: `
resource "gravitino_domain" "this" {
  metalake   = "ml"
  name       = "Finance_2026"
  comment    = "Updated comment"
  status     = "published"
  parent     = "Business"
  properties = { owner = "finance-team", region = "eu" }

  backing_tag = {
    name   = "finance_v2"
    create = false
  }
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_domain.this", "id", "ml.Finance_2026"),
					resource.TestCheckResourceAttr("gravitino_domain.this", "name", "Finance_2026"),
					resource.TestCheckResourceAttr("gravitino_domain.this", "comment", "Updated comment"),
					resource.TestCheckResourceAttr("gravitino_domain.this", "status", "published"),
					resource.TestCheckResourceAttr("gravitino_domain.this", "parent", "Business"),
					resource.TestCheckResourceAttr("gravitino_domain.this", "backing_tag.name", "finance_v2"),
					resource.TestCheckResourceAttr("gravitino_domain.this", "properties.region", "eu"),
				),
			},
			{
				ResourceName:      "gravitino_domain.this",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccDomainResource_PlansUnknownNestedAttributes proves a domain whose
// backing tag name is resolved during apply still plans: the nested object is
// held as a framework value, not a Go struct.
func TestAccDomainResource_PlansUnknownNestedAttributes(t *testing.T) {
	t.Setenv("GRAVITINO_URI", "http://127.0.0.1:1")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: domainTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "terraform_data" "tag" {
  input = "finance"
}

resource "gravitino_domain" "this" {
  metalake = "ml"
  name     = "Finance"

  backing_tag = {
    name = terraform_data.tag.output
  }
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// TestAccDomainResource_RejectsOlderServer proves the whole chain end to end:
// provider Configure records the 1.3.1 version and the create fails with the
// version diagnostic instead of an opaque API error. The mock serves no domain
// endpoint, so any other request would surface a different error.
func TestAccDomainResource_RejectsOlderServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")
		if r.URL.Path == "/api/version" {
			fmt.Fprint(w, `{"code":0,"version":{"version":"1.3.1","compileDate":"2026-01-01","gitCommit":"abc"}}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	t.Setenv("GRAVITINO_URI", server.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: domainTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "gravitino_domain" "this" {
  metalake = "ml"
  name     = "Finance"

  backing_tag = {
    name = "finance"
  }
}
`,
				ExpectError: regexp.MustCompile(`requires Gravitino >= 2\.0\.0`),
			},
		},
	})
}
