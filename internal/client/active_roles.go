package client

import (
	"slices"
	"strings"
)

// ActiveRolesHeader is the request header Gravitino 2.0.0 reads to narrow a
// request to a subset of the roles the caller holds. It only ever subtracts:
// the server validates the names against the caller's grants, so it cannot
// widen access.
const ActiveRolesHeader = "X-Gravitino-Active-Roles"

// WithActiveRoles sends X-Gravitino-Active-Roles on every request. An empty
// slice is a no-op, so an absent provider attribute never produces an empty
// header.
//
// The value is built once, when the client is created, because the roles come
// from the provider configuration and cannot change for the lifetime of a
// provider instance. Configure a separate provider alias to vary the active
// roles per resource.
func WithActiveRoles(roles []string) Option {
	return func(c *Client) {
		if value := ActiveRolesHeaderValue(roles); value != "" {
			c.headers.Set(ActiveRolesHeader, value)
		}
	}
}

// ActiveRolesHeaderValue renders roles as the comma-separated value of
// ActiveRolesHeader, in a deterministic order so the same configuration always
// sends the same bytes. Repeated names collapse, matching the server, which
// ignores duplicates.
//
// Each name is percent-encoded as the Gravitino documentation requires: an
// HTTP header value is otherwise limited to visible ASCII, and the Java client
// Spark and Trino use replaces non-ASCII characters with "?". Only the RFC 3986
// unreserved characters (A-Z, a-z, 0-9, "-", ".", "_", "~") are sent verbatim,
// so "vrf_角色" becomes "vrf_%E8%A7%92%E8%89%B2", a comma inside a name becomes
// "%2C", and a literal "%" becomes "%25". "ALL" and "NONE" are unreserved and
// therefore stay as they are, which keeps the two keywords the server matches
// before decoding intact.
func ActiveRolesHeaderValue(roles []string) string {
	if len(roles) == 0 {
		return ""
	}

	encoded := make([]string, 0, len(roles))
	for _, role := range roles {
		name := encodeActiveRole(role)
		if name == "" || slices.Contains(encoded, name) {
			continue
		}
		encoded = append(encoded, name)
	}
	if len(encoded) == 0 {
		return ""
	}

	// Terraform sets have no order; sort so the header is stable across runs
	// and plans.
	slices.Sort(encoded)
	return strings.Join(encoded, ",")
}

// encodeActiveRole percent-encodes every byte of name that is not an RFC 3986
// unreserved character. Encoding more than the documentation's minimum is
// safe: the server percent-decodes each comma-separated entry on its own.
func encodeActiveRole(name string) string {
	const hex = "0123456789ABCDEF"

	var b strings.Builder
	b.Grow(len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if isUnreserved(c) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0f])
	}
	return b.String()
}

func isUnreserved(c byte) bool {
	switch {
	case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9':
		return true
	case c == '-', c == '.', c == '_', c == '~':
		return true
	default:
		return false
	}
}
