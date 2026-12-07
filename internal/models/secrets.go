package models

import "sort"

// SecretBinding mirrors secrets.yaml#/components/schemas/SecretBinding: a
// write-through secret binding. Provider is a registered secrets-provider
// instance name and plaintext is the secret to store; the server persists a URN
// as the property value and never returns the plaintext.
type SecretBinding struct {
	Provider  string `json:"provider"`
	Plaintext string `json:"plaintext"`
}

// SecretReference mirrors secrets.yaml#/components/schemas/SecretReference: an
// external secret locator. The server builds and persists the URN.
type SecretReference struct {
	Provider   string            `json:"provider"`
	Attributes map[string]string `json:"attributes"`
}

// SecretProvider mirrors secrets.yaml#/components/schemas/SecretProvider.
type SecretProvider struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// SecretProviderListResponse mirrors secrets.yaml#/components/schemas/
// SecretProviderListResponse, the response of
// GET /metalakes/{metalake}/secrets/providers.
type SecretProviderListResponse struct {
	Code      int32            `json:"code"`
	Providers []SecretProvider `json:"providers"`
}

// SecretsResponse mirrors the secrets.yaml `SecretsResponse` component: the
// resolved plaintext secrets of one metadata object.
type SecretsResponse struct {
	Code    int32             `json:"code"`
	Secrets map[string]string `json:"secrets"`
}

// SecretUpdate is one property-level change the plan requires. Exactly one of
// Binding and Reference is set, except for a removal, where both are nil: secret
// bindings and references are persisted as properties and the spec has no
// dedicated removal request.
type SecretUpdate struct {
	Property  string
	Binding   *SecretBinding
	Reference *SecretReference
}

// DiffSecretProperties returns the secret updates that move the stored state to
// the plan. Each changed property yields exactly one update: a binding change is
// a single setSecretBinding, a reference change a single setSecretReference, and
// a property that no longer holds either is removed with removeProperty. A
// property that switches kind is overwritten by the new set request, never
// removed first. The result is ordered by property name so the request payload is
// stable.
func DiffSecretProperties(
	oldBindings map[string]SecretBinding, oldReferences map[string]SecretReference,
	newBindings map[string]SecretBinding, newReferences map[string]SecretReference,
) []SecretUpdate {
	propertyNames := make(map[string]struct{}, len(oldBindings)+len(oldReferences)+len(newBindings)+len(newReferences))
	for name := range oldBindings {
		propertyNames[name] = struct{}{}
	}
	for name := range oldReferences {
		propertyNames[name] = struct{}{}
	}
	for name := range newBindings {
		propertyNames[name] = struct{}{}
	}
	for name := range newReferences {
		propertyNames[name] = struct{}{}
	}

	names := make([]string, 0, len(propertyNames))
	for name := range propertyNames {
		names = append(names, name)
	}
	sort.Strings(names)

	updates := make([]SecretUpdate, 0, len(names))
	for _, name := range names {
		if binding, ok := newBindings[name]; ok {
			if oldBinding, existed := oldBindings[name]; existed && oldBinding == binding {
				continue
			}
			updates = append(updates, SecretUpdate{Property: name, Binding: &binding})
			continue
		}
		if reference, ok := newReferences[name]; ok {
			if oldReference, existed := oldReferences[name]; existed && secretReferencesEqual(oldReference, reference) {
				continue
			}
			updates = append(updates, SecretUpdate{Property: name, Reference: &reference})
			continue
		}
		updates = append(updates, SecretUpdate{Property: name})
	}
	return updates
}

// secretReferencesEqual compares provider and locator attributes; the
// attributes map makes SecretReference non-comparable with ==.
func secretReferencesEqual(a, b SecretReference) bool {
	if a.Provider != b.Provider || len(a.Attributes) != len(b.Attributes) {
		return false
	}
	for key, value := range a.Attributes {
		if b.Attributes[key] != value {
			return false
		}
	}
	return true
}
