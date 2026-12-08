package client

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gravitino/terraform-provider-gravitino/internal/models"
)

func (c *Client) GetVersion(ctx context.Context) (*models.VersionResponse, error) {
	var result models.VersionResponse
	err := c.Get(ctx, "/version", &result)
	return &result, err
}

// CheckMinimumVersion returns an error when the detected server predates
// major.minor.patch. It is the permissive counterpart to the value gates:
// AtLeast treats an unknown version as current, so a failed version probe does
// not reject a resource the server may still serve.
func (c *Client) CheckMinimumVersion(major, minor, patch int, feature string) error {
	if c.AtLeast(major, minor, patch) {
		return nil
	}
	return fmt.Errorf("%s requires Gravitino >= %d.%d.%d, but the server reports version %q",
		feature, major, minor, patch, c.ServerVersion())
}

// CheckRemovedIn returns an error when the server reports major.minor.patch or
// newer, the release that removed feature. It mirrors CheckMinimumVersion for
// an upper bound: a resource or data source whose endpoint newer servers
// dropped fails with an explicit diagnostic instead of the server's opaque
// 405/404.
//
// The version detected at provider.Configure is reused, so the check normally
// costs no request of its own. An unknown or unparsable version stays
// permissive, matching CheckMinimumVersion: a blocked version endpoint never
// denies a surface the server may still serve.
//
// replacement is appended to the diagnostic when it is not empty; use it to
// name the supported alternative.
func (c *Client) CheckRemovedIn(ctx context.Context, major, minor, patch int, feature, replacement string) error {
	version, err := c.ResolveServerVersion(ctx)
	if err != nil || !models.ValidServerVersion(version) {
		return nil
	}
	if !models.ServerVersionAtLeast(version, major, minor, patch) {
		return nil
	}
	if replacement != "" {
		replacement = " " + replacement
	}
	return fmt.Errorf("%s is not available on Gravitino >= %d.%d.%d, which removed it; the server reports version %q.%s",
		feature, major, minor, patch, version, replacement)
}

// CheckMetadataObjectTypeSupported returns an error when objectType is one of
// the metadata object types that a newer Gravitino release added to the
// `metadataObjectType` path parameter and the server reports an older version.
// VIEW and FUNCTION were added by 1.3.1 and SEMANTIC_MODEL and ONTOLOGY by
// 2.0.0 to the shared openapi.yaml parameter used by the statistics,
// credentials, tag-association and policy-association endpoints; DOMAIN,
// GLOSSARY_TERM and KNOWLEDGE_BASE_ARTICLE were added by 2.0.0 to the
// owners.yaml parameter.
//
// The version detected at provider.Configure is used when it is known, so the
// check normally costs no request of its own.
func (c *Client) CheckMetadataObjectTypeSupported(ctx context.Context, objectType string) error {
	switch {
	case models.ObjectTypeRequiresGravitino200(objectType):
		return c.checkMetadataObjectTypeVersion(ctx, objectType, 2, 0, 0)
	case models.ObjectTypeRequiresGravitino131(objectType):
		return c.checkMetadataObjectTypeVersion(ctx, objectType, 1, 3, 1)
	default:
		return nil
	}
}

// checkMetadataObjectTypeVersion reports a version diagnostic for an object
// type that requires major.minor.patch or newer.
func (c *Client) checkMetadataObjectTypeVersion(ctx context.Context, objectType string, major, minor, patch int) error {
	version, err := c.ResolveServerVersion(ctx)
	if err != nil {
		return fmt.Errorf("cannot verify that metadata object type %q is supported by the server: %w", objectType, err)
	}

	if !models.ServerVersionAtLeast(version, major, minor, patch) {
		return fmt.Errorf("metadata object type %q requires Gravitino %d.%d.%d or newer, but the server reports version %q",
			objectType, major, minor, patch, version)
	}
	return nil
}

// CheckPolicyObjectTypesSupported returns an error when one of the given
// `supportedObjectTypes` values is one that a newer Gravitino release added to
// PolicyContentBase (VIEW and FUNCTION in 1.3.1, SEMANTIC_MODEL and ONTOLOGY in
// 2.0.0) and the server reports an older version.
//
// The version detected at provider.Configure is used when it is known, so the
// check normally costs no request of its own.
func (c *Client) CheckPolicyObjectTypesSupported(ctx context.Context, objectTypes []string) error {
	requires131 := make([]string, 0, len(objectTypes))
	requires200 := make([]string, 0, len(objectTypes))
	for _, objectType := range objectTypes {
		canonical := models.CanonicalObjectType(objectType)
		switch {
		case models.ObjectTypeRequiresGravitino200(canonical):
			requires200 = append(requires200, canonical)
		case models.ObjectTypeRequiresGravitino131(canonical):
			requires131 = append(requires131, canonical)
		}
	}
	if len(requires200) == 0 && len(requires131) == 0 {
		return nil
	}

	// The values come from a Terraform set, which has no order; sort them so the
	// diagnostic is stable.
	sort.Strings(requires200)
	sort.Strings(requires131)

	version, err := c.ResolveServerVersion(ctx)
	if err != nil {
		values := strings.Join(append(append([]string{}, requires200...), requires131...), ", ")
		return fmt.Errorf("cannot verify that supported_object_types value(s) %s are supported by the server: %w", values, err)
	}

	// Report the highest requirement first: on a 1.3.x server the 2.0.0 values
	// are the ones that cannot be stored, even when a 1.3.1 value is present.
	if len(requires200) > 0 && !models.ServerVersionAtLeast(version, 2, 0, 0) {
		return fmt.Errorf("supported_object_types value(s) %s require Gravitino >= 2.0.0, but the server reports version %q",
			strings.Join(requires200, ", "), version)
	}
	if len(requires131) > 0 && !models.ServerVersionAtLeast(version, 1, 3, 1) {
		return fmt.Errorf("supported_object_types value(s) %s require Gravitino >= 1.3.1, but the server reports version %q",
			strings.Join(requires131, ", "), version)
	}
	return nil
}

// CheckPolicyTypeSupported returns an error when policyType is one of the
// built-in policy types that Gravitino 2.0.0 added to policies.yaml and the
// server reports an older version. `custom` exists in every supported release
// and is always accepted.
//
// The gate fails closed: an unknown version returns the version-lookup error,
// because an older server rejects a built-in type with an opaque HTTP 400 and
// the provider cannot tell whether it is safe to send.
func (c *Client) CheckPolicyTypeSupported(ctx context.Context, policyType string) error {
	if !models.PolicyTypeRequiresGravitino200(policyType) {
		return nil
	}
	canonical := models.CanonicalPolicyType(policyType)

	version, err := c.ResolveServerVersion(ctx)
	if err != nil {
		return fmt.Errorf("cannot verify that policy type %q is supported by the server: %w", canonical, err)
	}
	if !models.ServerVersionAtLeast(version, 2, 0, 0) {
		return fmt.Errorf("policy type %q requires Gravitino >= 2.0.0, but the server reports version %q",
			canonical, version)
	}
	return nil
}

// CheckRoleValuesSupported returns an error when a role's securable objects use
// a privilege name or an object type that Gravitino 2.0.0 added to roles.yaml
// and the server reports an older version. The diagnostic names the offending
// privileges and object types, so the user sees which value needs the newer
// server instead of the opaque 400 the API returns for an unknown enum value.
//
// The version detected at provider.Configure is used when it is known, so the
// check normally costs no request of its own. A server whose version cannot be
// read fails closed, so a 2.0.0-only value is never sent to it.
func (c *Client) CheckRoleValuesSupported(ctx context.Context, objects []models.SecurableObject) error {
	privileges := make([]string, 0, len(objects))
	objectTypes := make([]string, 0, len(objects))
	for _, object := range objects {
		if models.ObjectTypeRequiresGravitino200(object.Type) {
			objectTypes = append(objectTypes, models.CanonicalObjectType(object.Type))
		}
		for _, privilege := range object.Privileges {
			if models.PrivilegeRequiresGravitino200(privilege.Name) {
				privileges = append(privileges, models.CanonicalPrivilege(privilege.Name))
			}
		}
	}
	if len(privileges) == 0 && len(objectTypes) == 0 {
		return nil
	}

	// The values come from Terraform sets, which have no order; sort and
	// deduplicate them so the diagnostic is stable.
	sort.Strings(privileges)
	sort.Strings(objectTypes)
	privileges = slices.Compact(privileges)
	objectTypes = slices.Compact(objectTypes)

	version, err := c.ResolveServerVersion(ctx)
	if err != nil {
		return fmt.Errorf("cannot verify that %s are supported by the server: %w",
			roleRestrictionFeature(privileges, objectTypes), err)
	}
	if !models.ServerVersionAtLeast(version, 2, 0, 0) {
		return fmt.Errorf("%s require Gravitino >= 2.0.0, but the server reports version %q",
			roleRestrictionFeature(privileges, objectTypes), version)
	}
	return nil
}

// roleRestrictionFeature names the restricted role values in a diagnostic, e.g.
// "role privilege(s) MANAGE_DOMAIN and securable object type(s) DOMAIN".
func roleRestrictionFeature(privileges, objectTypes []string) string {
	switch {
	case len(privileges) > 0 && len(objectTypes) > 0:
		return fmt.Sprintf("role privilege(s) %s and securable object type(s) %s",
			strings.Join(privileges, ", "), strings.Join(objectTypes, ", "))
	case len(privileges) > 0:
		return fmt.Sprintf("role privilege(s) %s", strings.Join(privileges, ", "))
	default:
		return fmt.Sprintf("role securable object type(s) %s", strings.Join(objectTypes, ", "))
	}
}

// CheckIndexesSupported returns an error when an index uses an
// indexes.yaml#/IndexSpec addition of a later Gravitino release and the server
// reports an older version. Gravitino 1.3.1 added the first data_skipping_* index
// types and the optional index `properties`; 2.0.0 added six more data-skipping
// types. An older server rejects them with an opaque error, so the provider
// verifies the server version first.
//
// The 2.0.0-only types are checked first: a diagnostic naming 2.0.0 covers a
// 1.3.0 server as well, and the 1.3.1 message stays exactly as it was for a
// configuration that uses only 1.3.1 values.
//
// The version detected at provider.Configure is used when it is known, so the
// check normally costs no request of its own.
func (c *Client) CheckIndexesSupported(ctx context.Context, indexes []models.Index) error {
	requires200 := make([]string, 0, len(indexes))
	requires131 := make([]string, 0, len(indexes))
	hasProperties := false
	for _, index := range indexes {
		switch {
		case models.IndexTypeRequiresGravitino200(index.IndexType):
			requires200 = append(requires200, strings.ToLower(strings.TrimSpace(index.IndexType)))
		case models.IndexTypeRequiresGravitino131(index.IndexType):
			requires131 = append(requires131, strings.ToLower(strings.TrimSpace(index.IndexType)))
		}
		if len(index.Properties) > 0 {
			hasProperties = true
		}
	}
	if len(requires200) == 0 && len(requires131) == 0 && !hasProperties {
		return nil
	}

	// The indexes come from a Terraform block list, which has an order, but the
	// types are sorted anyway so the diagnostic is stable when the same type
	// appears more than once.
	sort.Strings(requires200)
	sort.Strings(requires131)

	version, err := c.ResolveServerVersion(ctx)
	if err != nil {
		all := append(append([]string{}, requires131...), requires200...)
		sort.Strings(all)
		return fmt.Errorf("cannot verify that %s are supported by the server: %w",
			indexRestrictionFeature(all, hasProperties), err)
	}

	if len(requires200) > 0 && !models.ServerVersionAtLeast(version, 2, 0, 0) {
		return fmt.Errorf("index type(s) %s require Gravitino >= 2.0.0, but the server reports version %q",
			strings.Join(requires200, ", "), version)
	}

	if len(requires131) > 0 || hasProperties {
		if !models.ServerVersionAtLeast(version, 1, 3, 1) {
			return fmt.Errorf("%s require Gravitino >= 1.3.1, but the server reports version %q",
				indexRestrictionFeature(requires131, hasProperties), version)
		}
	}
	return nil
}

// indexRestrictionFeature names the restricted index types and properties in a
// diagnostic, e.g. "index type(s) data_skipping_set and the index properties".
func indexRestrictionFeature(indexTypes []string, hasProperties bool) string {
	switch {
	case len(indexTypes) > 0 && hasProperties:
		return fmt.Sprintf("index type(s) %s and the index properties", strings.Join(indexTypes, ", "))
	case len(indexTypes) > 0:
		return fmt.Sprintf("index type(s) %s", strings.Join(indexTypes, ", "))
	default:
		return "the index properties"
	}
}
