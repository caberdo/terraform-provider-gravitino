package fileset_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/provider"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func filesetTestAccProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"gravitino": providerserver.NewProtocol6WithError(provider.New("test")()),
	}
}

// filesetTypeServer is a small stateful Gravitino mock for the fileset type
// conversion: it serves GET /api/version, creates, reads, updates and drops one
// fileset under ml/cat/sch/fs, and records what each step asked for.
type filesetTypeServer struct {
	mu        sync.Mutex
	version   string
	fileset   *models.Fileset
	posts     int
	puts      int
	deletes   int
	putTypes  []string
	putBodies []string
}

func (s *filesetTypeServer) filesetPath() string {
	return "/api/metalakes/ml/catalogs/cat/schemas/sch/filesets"
}

func (s *filesetTypeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/vnd.gravitino.v1+json")

	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/version":
		_, _ = fmt.Fprintf(w, `{"code":0,"version":{"version":%q}}`, s.version)

	case r.Method == http.MethodPost && r.URL.Path == s.filesetPath():
		var req models.FilesetCreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t := "invalid create payload: " + err.Error()
			http.Error(w, t, http.StatusBadRequest)
			return
		}
		s.posts++
		s.fileset = &models.Fileset{
			Name:            req.Name,
			Type:            req.Type,
			Comment:         req.Comment,
			StorageLocation: req.StorageLocation,
			Properties:      req.Properties,
			Audit:           &models.Audit{Creator: "anonymous", LastModifier: "anonymous"},
		}
		_ = json.NewEncoder(w).Encode(models.FilesetResponse{Code: 0, Fileset: *s.fileset})

	case r.Method == http.MethodGet && r.URL.Path == s.filesetPath()+"/fs":
		if s.fileset == nil {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(specNoSuchFilesetBody))
			return
		}
		_ = json.NewEncoder(w).Encode(models.FilesetResponse{Code: 0, Fileset: *s.fileset})

	case r.Method == http.MethodPut && r.URL.Path == s.filesetPath()+"/fs":
		raw, _ := io.ReadAll(r.Body)
		s.puts++
		s.putBodies = append(s.putBodies, string(raw))

		var req models.FilesetUpdateRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			http.Error(w, "invalid update payload: "+err.Error(), http.StatusBadRequest)
			return
		}
		for _, update := range req.Updates {
			fields, _ := update.(map[string]interface{})
			updateType, _ := fields["@type"].(string)
			s.putTypes = append(s.putTypes, updateType)
			switch updateType {
			case "updateType":
				newType, _ := fields["newType"].(string)
				s.fileset.Type = newType
			case "updateComment":
				newComment, _ := fields["newComment"].(string)
				s.fileset.Comment = newComment
			case "rename":
				newName, _ := fields["newName"].(string)
				s.fileset.Name = newName
			case "setProperty":
				property, _ := fields["property"].(string)
				value, _ := fields["value"].(string)
				if s.fileset.Properties == nil {
					s.fileset.Properties = map[string]string{}
				}
				s.fileset.Properties[property] = value
			case "removeProperty":
				property, _ := fields["property"].(string)
				delete(s.fileset.Properties, property)
			}
		}
		_ = json.NewEncoder(w).Encode(models.FilesetResponse{Code: 0, Fileset: *s.fileset})

	case r.Method == http.MethodDelete && r.URL.Path == s.filesetPath()+"/fs":
		s.deletes++
		s.fileset = nil
		_, _ = w.Write([]byte(`{"code":0,"dropped":true}`))

	default:
		http.NotFound(w, r)
	}
}

func filesetTypeConfig(filesetType string) string {
	return fmt.Sprintf(`
resource "gravitino_fileset" "this" {
  metalake         = "ml"
  catalog          = "cat"
  schema           = "sch"
  name             = "fs"
  type             = %q
  comment          = "This is a comment"
  storage_location = "s3://bucket/path"
  properties = {
    key1 = "value1"
  }
}
`, filesetType)
}

// TestAccFilesetResource_TypeConversionInPlace proves through Terraform Core
// that Gravitino 2.0.0 converts managed -> external -> managed without dropping
// the fileset: no create or delete follows the first one, every step sends one
// updateType request, and the storage location, properties and identity stay
// unchanged.
func TestAccFilesetResource_TypeConversionInPlace(t *testing.T) {
	server := &filesetTypeServer{version: "2.0.0"}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	t.Setenv("GRAVITINO_URI", httpServer.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: filesetTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: filesetTypeConfig("managed"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_fileset.this", "type", "managed"),
					resource.TestCheckResourceAttr("gravitino_fileset.this", "id", "ml.cat.sch.fs"),
				),
			},
			{
				Config: filesetTypeConfig("external"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_fileset.this", "type", "external"),
					resource.TestCheckResourceAttr("gravitino_fileset.this", "id", "ml.cat.sch.fs"),
					resource.TestCheckResourceAttr("gravitino_fileset.this", "storage_location", "s3://bucket/path"),
					resource.TestCheckResourceAttr("gravitino_fileset.this", "properties.key1", "value1"),
				),
			},
			{
				Config: filesetTypeConfig("managed"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_fileset.this", "type", "managed"),
					resource.TestCheckResourceAttr("gravitino_fileset.this", "id", "ml.cat.sch.fs"),
					resource.TestCheckResourceAttr("gravitino_fileset.this", "storage_location", "s3://bucket/path"),
					resource.TestCheckResourceAttr("gravitino_fileset.this", "properties.key1", "value1"),
				),
			},
		},
	})

	server.mu.Lock()
	defer server.mu.Unlock()
	if server.posts != 1 {
		t.Errorf("created the fileset %d times, want exactly 1: an in-place conversion must not recreate it", server.posts)
	}
	// The test framework destroys the resource once at the end; a type change
	// that replaced the fileset would show a second drop.
	if server.deletes != 1 {
		t.Errorf("dropped the fileset %d times, want 1 (the final destroy only): an in-place conversion must not drop it", server.deletes)
	}
	want := []string{"updateType", "updateType"}
	if len(server.putTypes) != len(want) {
		t.Fatalf("update requests = %v, want %v", server.putTypes, want)
	}
	for i := range want {
		if server.putTypes[i] != want[i] {
			t.Errorf("update %d = %q, want %q", i, server.putTypes[i], want[i])
		}
	}
	for i, body := range server.putBodies {
		wantType := "external"
		if i == 1 {
			wantType = "managed"
		}
		unitAssertJSONUpdatesEqual(t, []string{
			`{"@type": "updateType", "newType": "` + wantType + `"}`,
		}, body)
	}
}

// TestAccFilesetResource_TypeChangeReplacesOnOldServer proves through Terraform
// Core that a server older than 2.0.0 still replaces the fileset: the plan is a
// destroy-and-create, so no updateType request is ever sent.
func TestAccFilesetResource_TypeChangeReplacesOnOldServer(t *testing.T) {
	server := &filesetTypeServer{version: "1.3.1"}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	t.Setenv("GRAVITINO_URI", httpServer.URL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: filesetTestAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: filesetTypeConfig("managed"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_fileset.this", "type", "managed"),
				),
			},
			{
				Config: filesetTypeConfig("external"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gravitino_fileset.this", "type", "external"),
					resource.TestCheckResourceAttr("gravitino_fileset.this", "storage_location", "s3://bucket/path"),
				),
			},
		},
	})

	server.mu.Lock()
	defer server.mu.Unlock()
	if server.puts != 0 {
		t.Errorf("sent %d update requests (%v); Gravitino 1.3.1 cannot change the type and must be replaced", server.puts, server.putTypes)
	}
	// One drop for the replacement plus the test framework's final destroy.
	if server.deletes != 2 {
		t.Errorf("drops = %d, want 2 (the replacement and the final destroy): the type change must replace the fileset", server.deletes)
	}
	if server.posts != 2 {
		t.Errorf("creates = %d, want 2: the replacement must recreate the fileset", server.posts)
	}
}
