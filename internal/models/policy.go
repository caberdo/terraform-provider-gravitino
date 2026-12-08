package models

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// PolicyObjectTypes are the object types of CustomPolicyContent's
// `supportedObjectTypes` (policies.yaml), which are also the object types that
// can carry a policy, in the v2.0.0 order. VIEW and FUNCTION are added by
// Gravitino 1.3.1 and SEMANTIC_MODEL and ONTOLOGY by 2.0.0; the policy resource
// and the policy association reject them client-side on older servers.
var PolicyObjectTypes = []string{"CATALOG", "SCHEMA", "TABLE", "FILESET", "TOPIC", "MODEL", "SEMANTIC_MODEL", "ONTOLOGY", "VIEW", "FUNCTION"}

// PolicyBuiltInTypes are the built-in policy types that Gravitino 2.0.0 added
// to policies.yaml, in the order of the document's Policy discriminator. The
// server accepts them case-insensitively but stores and returns the canonical
// lower-case form; the full type of each policy selects the content schema.
//
// system_row_filter, system_column_mask and system_access_control are
// experimental in 2.0.0.
var PolicyBuiltInTypes = []string{
	"system_iceberg_compaction",
	"system_iceberg_orphan_file_removal",
	"system_iceberg_rewrite_manifests",
	"system_iceberg_snapshot_expiration",
	"system_row_filter",
	"system_column_mask",
	"system_access_control",
}

// PolicyTypes are every value of PolicyCreateRequest.policyType / Policy.policyType
// of the v2.0.0 policies.yaml: `custom` plus the seven built-in types.
var PolicyTypes = append([]string{"custom"}, PolicyBuiltInTypes...)

// CanonicalPolicyType returns the canonical lower-case form of a policy type.
// policies.yaml matches known request values case-insensitively and stores and
// returns them lower-cased, so the provider normalises the configured value
// before it builds a request or writes state.
func CanonicalPolicyType(policyType string) string {
	return strings.ToLower(strings.TrimSpace(policyType))
}

// PolicyTypeRequiresGravitino200 reports whether policyType is one of the
// built-in types that Gravitino 2.0.0 introduced. They do not exist on an older
// server, which rejects them with an opaque HTTP 400.
func PolicyTypeRequiresGravitino200(policyType string) bool {
	switch CanonicalPolicyType(policyType) {
	case "system_iceberg_compaction",
		"system_iceberg_orphan_file_removal",
		"system_iceberg_rewrite_manifests",
		"system_iceberg_snapshot_expiration",
		"system_row_filter",
		"system_column_mask",
		"system_access_control":
		return true
	default:
		return false
	}
}

// NormalizePolicyObjectTypes maps the object types as returned by the API
// (measured on Gravitino 1.3.0: lower-cased, e.g. "catalog") back to the
// canonical upper-case enum values of the spec.
func NormalizePolicyObjectTypes(objectTypes []string) []string {
	if len(objectTypes) == 0 {
		return objectTypes
	}
	normalized := make([]string, len(objectTypes))
	for i, objectType := range objectTypes {
		normalized[i] = strings.ToUpper(objectType)
	}
	return normalized
}

// PolicyContent is the union of the content structures of policies.yaml. The
// policy type selects which member is set; a PolicyCreateRequest or
// UpdatePolicyContentRequest serialises only that member, and Policy decoding
// fills only that member.
//
// The custom members mirror `CustomPolicyContent`. The v1.3.0 spec allows
// arbitrary JSON values in `customRules`, so values are decoded into their
// Terraform string representation: JSON strings are unwrapped, any other JSON
// value keeps its compact JSON encoding (e.g. the number 123 becomes "123").
type PolicyContent struct {
	SupportedObjectTypes []string          `json:"supportedObjectTypes,omitempty"`
	Properties           map[string]string `json:"properties,omitempty"`
	CustomRules          map[string]string `json:"customRules,omitempty"`

	IcebergCompaction         *IcebergCompactionContent         `json:"-"`
	IcebergOrphanFileRemoval  *IcebergOrphanFileRemovalContent  `json:"-"`
	IcebergRewriteManifests   *IcebergRewriteManifestsContent   `json:"-"`
	IcebergSnapshotExpiration *IcebergSnapshotExpirationContent `json:"-"`
	RowFilter                 *RowFilterContent                 `json:"-"`
	ColumnMask                *ColumnMaskContent                `json:"-"`
	AccessControl             *AccessControlContent             `json:"-"`
}

// IcebergCompactionContent mirrors `IcebergCompactionContent` of
// policies.yaml. Pointer fields distinguish an omitted value (which lets the
// server apply its default) from an explicit zero.
type IcebergCompactionContent struct {
	TimeTrigger            *string           `json:"timeTrigger,omitempty"`
	CommitTrigger          *bool             `json:"commitTrigger,omitempty"`
	MinIntervalMs          *int64            `json:"minIntervalMs,omitempty"`
	JobOptions             map[string]string `json:"jobOptions,omitempty"`
	UpdaterOptions         map[string]string `json:"updaterOptions,omitempty"`
	MinDataFileMse         *int64            `json:"minDataFileMse,omitempty"`
	MinDeleteFileNumber    *int64            `json:"minDeleteFileNumber,omitempty"`
	DataFileMseWeight      *int64            `json:"dataFileMseWeight,omitempty"`
	DeleteFileNumberWeight *int64            `json:"deleteFileNumberWeight,omitempty"`
	MaxPartitionNum        *int64            `json:"maxPartitionNum,omitempty"`
	RewriteStrategy        *string           `json:"rewriteStrategy,omitempty"`
	SortOrder              *string           `json:"sortOrder,omitempty"`
	RewriteOptions         map[string]string `json:"rewriteOptions,omitempty"`
}

// IcebergOrphanFileRemovalContent mirrors `IcebergOrphanFileRemovalContent` of
// policies.yaml. Orphan cleanup is time-trigger-only: policies.yaml restricts
// commitTrigger to false/null and has no minIntervalMs.
type IcebergOrphanFileRemovalContent struct {
	TimeTrigger    *string           `json:"timeTrigger,omitempty"`
	CommitTrigger  *bool             `json:"commitTrigger,omitempty"`
	JobOptions     map[string]string `json:"jobOptions,omitempty"`
	UpdaterOptions map[string]string `json:"updaterOptions,omitempty"`
	OlderThanDays  *int64            `json:"olderThanDays,omitempty"`
	Location       *string           `json:"location,omitempty"`
	DryRun         *bool             `json:"dryRun,omitempty"`
}

// IcebergRewriteManifestsContent mirrors `IcebergRewriteManifestsContent` of
// policies.yaml. The threshold keys keep the spec's snake_case spelling.
type IcebergRewriteManifestsContent struct {
	TimeTrigger            *string           `json:"timeTrigger,omitempty"`
	CommitTrigger          *bool             `json:"commitTrigger,omitempty"`
	MinIntervalMs          *int64            `json:"minIntervalMs,omitempty"`
	JobOptions             map[string]string `json:"jobOptions,omitempty"`
	UpdaterOptions         map[string]string `json:"updaterOptions,omitempty"`
	ManifestCountThreshold *int64            `json:"manifest_count_threshold,omitempty"`
	SpecID                 *int64            `json:"spec_id,omitempty"`
	UseCaching             *bool             `json:"use_caching,omitempty"`
}

// IcebergSnapshotExpirationContent mirrors `IcebergSnapshotExpirationContent`
// of policies.yaml.
type IcebergSnapshotExpirationContent struct {
	TimeTrigger    *string           `json:"timeTrigger,omitempty"`
	CommitTrigger  *bool             `json:"commitTrigger,omitempty"`
	MinIntervalMs  *int64            `json:"minIntervalMs,omitempty"`
	JobOptions     map[string]string `json:"jobOptions,omitempty"`
	UpdaterOptions map[string]string `json:"updaterOptions,omitempty"`
	OlderThanDays  *int64            `json:"olderThanDays,omitempty"`
	RetainLast     *int64            `json:"retainLast,omitempty"`
	StreamResults  *bool             `json:"streamResults,omitempty"`
}

// RowFilterContent mirrors `RowFilterContent` of policies.yaml.
type RowFilterContent struct {
	Expression string `json:"expression"`
}

// ColumnMaskContent mirrors `ColumnMaskContent` of policies.yaml.
type ColumnMaskContent struct {
	Expression string `json:"expression"`
}

// AccessControlContent mirrors `AccessControlContent` of policies.yaml.
type AccessControlContent struct {
	Privileges      []string `json:"privileges"`
	ApplicableRoles []string `json:"applicableRoles"`
}

// AccessControlPrivileges are the values of AccessControlContent.privileges in
// policies.yaml v2.0.0.
var AccessControlPrivileges = []string{
	"SELECT_TABLE",
	"MODIFY_TABLE",
	"PROBE_TABLE_LIKE",
	"SELECT_VIEW",
	"READ_FILESET",
	"WRITE_FILESET",
	"CONSUME_TOPIC",
	"PRODUCE_TOPIC",
	"USE_MODEL",
	"EXECUTE_FUNCTION",
	"USE_SEMANTIC_MODEL",
	"USE_ONTOLOGY",
}

// UnmarshalJSON implements json.Unmarshaler so that `customRules` values of any
// JSON type (the spec's own examples use numbers) do not fail decoding. It is
// used for a `custom` content object; Policy.UnmarshalJSON dispatches the
// built-in content types.
func (c *PolicyContent) UnmarshalJSON(data []byte) error {
	var raw struct {
		SupportedObjectTypes []string                   `json:"supportedObjectTypes"`
		Properties           map[string]string          `json:"properties,omitempty"`
		CustomRules          map[string]json.RawMessage `json:"customRules,omitempty"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	c.SupportedObjectTypes = raw.SupportedObjectTypes
	c.Properties = raw.Properties
	c.CustomRules = nil
	if len(raw.CustomRules) > 0 {
		c.CustomRules = make(map[string]string, len(raw.CustomRules))
		for key, value := range raw.CustomRules {
			rule, err := customRuleToString(value)
			if err != nil {
				return err
			}
			c.CustomRules[key] = rule
		}
	}

	return nil
}

// MarshalForType serialises the content member selected by policyType. It is
// the inverse of Policy.UnmarshalJSON: only the canonical content of the
// policy type is sent, never the fields of another type.
func (c *PolicyContent) MarshalForType(policyType string) ([]byte, error) {
	if c == nil {
		return nil, fmt.Errorf("policy content is required")
	}

	switch CanonicalPolicyType(policyType) {
	case "custom":
		return json.Marshal(struct {
			SupportedObjectTypes []string          `json:"supportedObjectTypes"`
			Properties           map[string]string `json:"properties,omitempty"`
			CustomRules          map[string]string `json:"customRules,omitempty"`
		}{
			SupportedObjectTypes: sortedStrings(c.SupportedObjectTypes),
			Properties:           c.Properties,
			CustomRules:          c.CustomRules,
		})
	case "system_iceberg_compaction":
		if c.IcebergCompaction == nil {
			return nil, fmt.Errorf("content of policy type %q is missing", policyType)
		}
		return json.Marshal(c.IcebergCompaction)
	case "system_iceberg_orphan_file_removal":
		if c.IcebergOrphanFileRemoval == nil {
			return nil, fmt.Errorf("content of policy type %q is missing", policyType)
		}
		return json.Marshal(c.IcebergOrphanFileRemoval)
	case "system_iceberg_rewrite_manifests":
		if c.IcebergRewriteManifests == nil {
			return nil, fmt.Errorf("content of policy type %q is missing", policyType)
		}
		return json.Marshal(c.IcebergRewriteManifests)
	case "system_iceberg_snapshot_expiration":
		if c.IcebergSnapshotExpiration == nil {
			return nil, fmt.Errorf("content of policy type %q is missing", policyType)
		}
		return json.Marshal(c.IcebergSnapshotExpiration)
	case "system_row_filter":
		if c.RowFilter == nil {
			return nil, fmt.Errorf("content of policy type %q is missing", policyType)
		}
		return json.Marshal(c.RowFilter)
	case "system_column_mask":
		if c.ColumnMask == nil {
			return nil, fmt.Errorf("content of policy type %q is missing", policyType)
		}
		return json.Marshal(c.ColumnMask)
	case "system_access_control":
		if c.AccessControl == nil {
			return nil, fmt.Errorf("content of policy type %q is missing", policyType)
		}
		return json.Marshal(AccessControlContent{
			Privileges:      sortedStrings(c.AccessControl.Privileges),
			ApplicableRoles: sortedStrings(c.AccessControl.ApplicableRoles),
		})
	default:
		return nil, fmt.Errorf("unsupported policy type %q", policyType)
	}
}

// customRuleToString renders a custom rule value as the string used by the
// Terraform schema.
func customRuleToString(raw json.RawMessage) (string, error) {
	var value interface{}
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	if str, ok := value.(string); ok {
		return str, nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func sortedStrings(values []string) []string {
	if len(values) == 0 {
		return values
	}
	sorted := append([]string(nil), values...)
	sort.Strings(sorted)
	return sorted
}

type Policy struct {
	Name       string         `json:"name"`
	Comment    string         `json:"comment,omitempty"`
	PolicyType string         `json:"policyType"`
	Enabled    bool           `json:"enabled"`
	Content    *PolicyContent `json:"content,omitempty"`
	Inherited  *bool          `json:"inherited,omitempty"`
	Audit      *Audit         `json:"audit,omitempty"`
}

// UnmarshalJSON decodes a Policy and selects its content structure from
// policyType, matching the discriminator of policies.yaml's Policy schema. A
// plain struct decode would silently drop every built-in content field.
func (p *Policy) UnmarshalJSON(data []byte) error {
	var raw struct {
		Name       string          `json:"name"`
		Comment    string          `json:"comment,omitempty"`
		PolicyType string          `json:"policyType"`
		Enabled    bool            `json:"enabled"`
		Content    json.RawMessage `json:"content,omitempty"`
		Inherited  *bool           `json:"inherited,omitempty"`
		Audit      *Audit          `json:"audit,omitempty"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	p.Name = raw.Name
	p.Comment = raw.Comment
	p.PolicyType = raw.PolicyType
	p.Enabled = raw.Enabled
	p.Inherited = raw.Inherited
	p.Audit = raw.Audit
	p.Content = nil

	if len(raw.Content) == 0 || string(raw.Content) == "null" {
		return nil
	}

	content := &PolicyContent{}
	switch CanonicalPolicyType(raw.PolicyType) {
	case "custom":
		if err := json.Unmarshal(raw.Content, content); err != nil {
			return err
		}
	case "system_iceberg_compaction":
		content.IcebergCompaction = &IcebergCompactionContent{}
		if err := json.Unmarshal(raw.Content, content.IcebergCompaction); err != nil {
			return err
		}
	case "system_iceberg_orphan_file_removal":
		content.IcebergOrphanFileRemoval = &IcebergOrphanFileRemovalContent{}
		if err := json.Unmarshal(raw.Content, content.IcebergOrphanFileRemoval); err != nil {
			return err
		}
	case "system_iceberg_rewrite_manifests":
		content.IcebergRewriteManifests = &IcebergRewriteManifestsContent{}
		if err := json.Unmarshal(raw.Content, content.IcebergRewriteManifests); err != nil {
			return err
		}
	case "system_iceberg_snapshot_expiration":
		content.IcebergSnapshotExpiration = &IcebergSnapshotExpirationContent{}
		if err := json.Unmarshal(raw.Content, content.IcebergSnapshotExpiration); err != nil {
			return err
		}
	case "system_row_filter":
		content.RowFilter = &RowFilterContent{}
		if err := json.Unmarshal(raw.Content, content.RowFilter); err != nil {
			return err
		}
	case "system_column_mask":
		content.ColumnMask = &ColumnMaskContent{}
		if err := json.Unmarshal(raw.Content, content.ColumnMask); err != nil {
			return err
		}
	case "system_access_control":
		content.AccessControl = &AccessControlContent{}
		if err := json.Unmarshal(raw.Content, content.AccessControl); err != nil {
			return err
		}
	default:
		// An unknown policy type has no content schema the provider can model;
		// keep the raw type but leave the content empty.
		return nil
	}

	p.Content = content
	return nil
}

type PolicyListResponse struct {
	Code     int32    `json:"code"`
	Policies []Policy `json:"policies"`
}

type PolicyResponse struct {
	Code   int32  `json:"code"`
	Policy Policy `json:"policy"`
}

type PolicyCreateRequest struct {
	Name       string
	Comment    string
	PolicyType string
	Enabled    bool
	Content    *PolicyContent
}

// MarshalJSON serialises only the content member that belongs to PolicyType,
// as the oneOf PolicyCreateRequest of policies.yaml requires.
func (r PolicyCreateRequest) MarshalJSON() ([]byte, error) {
	content, err := r.Content.MarshalForType(r.PolicyType)
	if err != nil {
		return nil, err
	}

	return json.Marshal(struct {
		Name       string          `json:"name"`
		Comment    string          `json:"comment,omitempty"`
		PolicyType string          `json:"policyType"`
		Enabled    bool            `json:"enabled"`
		Content    json.RawMessage `json:"content"`
	}{
		Name:       r.Name,
		Comment:    r.Comment,
		PolicyType: CanonicalPolicyType(r.PolicyType),
		Enabled:    r.Enabled,
		Content:    content,
	})
}

// PolicyUpdatesRequest mirrors `PolicyUpdatesRequest`, the body of
// PUT /metalakes/{metalake}/policies/{policy}.
type PolicyUpdatesRequest struct {
	Updates []interface{} `json:"updates"`
}

// RenamePolicyRequest mirrors `RenamePolicyRequest`.
type RenamePolicyRequest struct {
	Type    string `json:"@type"`
	NewName string `json:"newName"`
}

// UpdatePolicyCommentRequest mirrors `UpdatePolicyCommentRequest`.
type UpdatePolicyCommentRequest struct {
	Type       string `json:"@type"`
	NewComment string `json:"newComment"`
}

// UpdatePolicyContentRequest mirrors `UpdatePolicyContentRequest`. The
// newContent fully replaces the previous content, as policies.yaml requires.
type UpdatePolicyContentRequest struct {
	Type       string
	PolicyType string
	NewContent *PolicyContent
}

// MarshalJSON selects the content structure with the sibling policyType field,
// matching the discriminated UpdatePolicyContentRequest of policies.yaml.
func (r UpdatePolicyContentRequest) MarshalJSON() ([]byte, error) {
	content, err := r.NewContent.MarshalForType(r.PolicyType)
	if err != nil {
		return nil, err
	}

	return json.Marshal(struct {
		Type       string          `json:"@type"`
		PolicyType string          `json:"policyType"`
		NewContent json.RawMessage `json:"newContent"`
	}{
		Type:       r.Type,
		PolicyType: CanonicalPolicyType(r.PolicyType),
		NewContent: content,
	})
}

// PolicySetRequest mirrors `PolicySetRequest`, the body of
// PATCH /metalakes/{metalake}/policies/{policy}. The field is `enable`, not
// `enabled`.
type PolicySetRequest struct {
	Enable bool `json:"enable"`
}

func NewRenamePolicyRequest(newName string) RenamePolicyRequest {
	return RenamePolicyRequest{Type: "rename", NewName: newName}
}

func NewUpdatePolicyCommentRequest(newComment string) UpdatePolicyCommentRequest {
	return UpdatePolicyCommentRequest{Type: "updateComment", NewComment: newComment}
}

func NewUpdatePolicyContentRequest(policyType string, newContent *PolicyContent) UpdatePolicyContentRequest {
	return UpdatePolicyContentRequest{Type: "updateContent", PolicyType: policyType, NewContent: newContent}
}

type PolicyAssociationRequest struct {
	PoliciesToAdd    []string `json:"policiesToAdd,omitempty"`
	PoliciesToRemove []string `json:"policiesToRemove,omitempty"`
}
