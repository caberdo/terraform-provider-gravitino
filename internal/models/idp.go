package models

// The built-in IDP DTOs mirror docs/open-api/idp/idp.yaml. The v1.3.0 document
// is the reference for the endpoints and fields IDP has always had; the
// 2.0.0-only additions (the `enabled` flag and the split password endpoint) are
// marked below and are gated on the detected server version.

// IdpUser mirrors components/schemas/IdpUser.
//
// Gravitino 2.0.0 added `enabled`, so it is a pointer: older servers omit the
// field entirely and nil keeps that "not reported" case distinct from an
// explicit false.
type IdpUser struct {
	Name    string   `json:"name"`
	Enabled *bool    `json:"enabled,omitempty"`
	Groups  []string `json:"groups,omitempty"`
}

// IsEnabled reports the user's enabled flag, defaulting to true when the server
// does not report it (Gravitino before 2.0.0 always has every user enabled).
func (u IdpUser) IsEnabled() bool {
	if u.Enabled == nil {
		return true
	}
	return *u.Enabled
}

type IdpUserResponse struct {
	Code int32   `json:"code"`
	User IdpUser `json:"user"`
}

// IdpAddUserRequest mirrors components/schemas/AddUserRequest (POST /idp/users).
// Enabled is omitted unless the caller sets it, so a request against a server
// that predates Gravitino 2.0.0 never carries a field its spec does not define.
type IdpAddUserRequest struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Enabled  *bool  `json:"enabled,omitempty"`
}

// IdpChangePasswordRequest mirrors the Gravitino v1.3.x
// components/schemas/ChangePasswordRequest, the body of
// PUT /idp/users/{user}. That operation can only change the password; group
// membership is managed through the group endpoints.
type IdpChangePasswordRequest struct {
	Password string `json:"password"`
}

// IdpChangePasswordV2Request mirrors the Gravitino 2.0.0
// components/schemas/ChangePasswordRequest, the body of
// PUT /idp/users/{user}/password. OldPassword is required only when a user
// changes their own password and must be omitted when a service admin resets
// another user's password.
type IdpChangePasswordV2Request struct {
	NewPassword string `json:"newPassword"`
	OldPassword string `json:"oldPassword,omitempty"`
}

// IdpUpdateUserEnabledRequest mirrors the Gravitino 2.0.0
// components/schemas/UpdateUserEnabledRequest, the body of
// PUT /idp/users/{user}/enabled.
type IdpUpdateUserEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

// IdpGroup mirrors components/schemas/IdpGroup.
type IdpGroup struct {
	Name  string   `json:"name"`
	Users []string `json:"users,omitempty"`
}

type IdpGroupResponse struct {
	Code  int32    `json:"code"`
	Group IdpGroup `json:"group"`
}

// IdpAddGroupRequest mirrors components/schemas/AddGroupRequest
// (POST /idp/groups).
type IdpAddGroupRequest struct {
	Group string `json:"group"`
}

// IdpGroupMembershipChangeRequest mirrors
// components/schemas/GroupMembershipChangeRequest, the body of
// PUT /idp/groups/{group}/users.
type IdpGroupMembershipChangeRequest struct {
	UsersToAdd    []string `json:"usersToAdd,omitempty"`
	UsersToRemove []string `json:"usersToRemove,omitempty"`
}
