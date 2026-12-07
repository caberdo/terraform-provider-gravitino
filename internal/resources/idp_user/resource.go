package idp_user

import (
	"context"
	"fmt"
	"strings"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &IdpUserResource{}
var _ resource.ResourceWithImportState = &IdpUserResource{}
var _ resource.ResourceWithConfigure = &IdpUserResource{}

// IdpUserResourceDescription is the schema description shown in the generated docs.
// The built-in IDP REST API is not part of a default Gravitino 1.3.0 server:
// it needs `gravitino.authenticators = basic` (without `simple`),
// `gravitino.server.rest.extensionPackages = org.apache.gravitino.idp.web.rest.feature`
// and a service admin from `gravitino.authorization.serviceAdmins`. Without
// that configuration every IDP endpoint answers HTTP 404.
const IdpUserResourceDescription = "Manages a built-in IDP user for local authentication. " +
	"Requires Gravitino >= 1.3.0, which introduced the built-in identity provider. " +
	"The `enabled` flag and the `old_password` self-service password change require " +
	"Gravitino >= 2.0.0. " +
	"The built-in IDP REST API also needs " +
	"`gravitino.authenticators = basic` (without `simple`) and " +
	"`gravitino.server.rest.extensionPackages = org.apache.gravitino.idp.web.rest.feature`, " +
	"and calls must come from a `gravitino.authorization.serviceAdmins` service admin, " +
	"otherwise the endpoint answers HTTP 404."

type IdpUserResource struct {
	providerbase.Resource
}

func New() resource.Resource {
	return &IdpUserResource{}
}

type IdpUserResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Password    types.String `tfsdk:"password"`
	OldPassword types.String `tfsdk:"old_password"`
	Enabled     types.Bool   `tfsdk:"enabled"`
	Groups      types.Set    `tfsdk:"groups"`
}

func (r *IdpUserResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_idp_user"
}

func (r *IdpUserResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: IdpUserResourceDescription,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Description: "The username of the built-in IDP user.",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The username. Must not contain ':'.",
				PlanModifiers: []planmodifier.String{
					// PUT /idp/users/{user} only changes the password, so a
					// renamed user has to be recreated.
					stringplanmodifier.RequiresReplace(),
				},
			},
			"password": schema.StringAttribute{
				Required:    true,
				Sensitive:   true,
				Description: "The password (12-64 characters). Required by the API and never returned by it.",
			},
			"old_password": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "The caller's current password, required when a non-admin user changes their own " +
					"password. Requires Gravitino >= 2.0.0; omit it when a service admin resets another " +
					"user's password. Write-only: it is never returned by the API.",
			},
			"enabled": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Description: "Whether the user is enabled. Requires Gravitino >= 2.0.0: on older servers " +
					"every user is enabled and only the default `true` is accepted. When omitted, the " +
					"server's value is kept. Updated through PUT /idp/users/{user}/enabled.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"groups": schema.SetAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "The groups the user belongs to.",
			},
		},
	}
}

// checkServerVersion rejects a server that predates Gravitino 1.3.0, which
// introduced the built-in identity provider. An unknown version stays
// permissive, matching client.AtLeast.
func (r *IdpUserResource) checkServerVersion(diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMinimumVersion(1, 3, 0, "the gravitino_idp_user resource"); err != nil {
		diags.AddError("Gravitino 1.3.0 or newer required", err.Error())
		return false
	}
	return true
}

// checkV2Options rejects the values Gravitino 2.0.0 introduced when the server
// reports an older version. `enabled` defaults to true on every supported
// server, so only an explicit false needs 2.0.0; `old_password` exists only in
// the 2.0.0 password request.
func (r *IdpUserResource) checkV2Options(diags *diag.Diagnostics, enabled types.Bool, oldPassword types.String) bool {
	if !enabled.IsNull() && !enabled.IsUnknown() && !enabled.ValueBool() {
		if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_idp_user enabled attribute"); err != nil {
			diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
			return false
		}
	}
	if !oldPassword.IsNull() && !oldPassword.IsUnknown() && oldPassword.ValueString() != "" {
		if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_idp_user old_password attribute"); err != nil {
			diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
			return false
		}
	}
	return true
}

// applyIdpUser copies the server's user object into model. The password and
// old_password are write-only: they are never returned by the API, so the
// caller keeps whatever it already holds.
func applyIdpUser(ctx context.Context, model *IdpUserResourceModel, user models.IdpUser) diag.Diagnostics {
	model.ID = types.StringValue(user.Name)
	model.Name = types.StringValue(user.Name)
	groups, diags := stringSliceToList(ctx, user.Groups)
	model.Groups = groups
	model.Enabled = types.BoolValue(user.IsEnabled())
	return diags
}

func (r *IdpUserResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan IdpUserResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}
	if !r.checkV2Options(&resp.Diagnostics, plan.Enabled, plan.OldPassword) {
		return
	}

	tflog.Debug(ctx, "Creating IDP user", map[string]interface{}{"name": plan.Name.ValueString()})

	createReq := &models.IdpAddUserRequest{
		User:     plan.Name.ValueString(),
		Password: plan.Password.ValueString(),
	}
	// The request carries `enabled` only when the caller set it and the server
	// is Gravitino 2.0.0 or newer; the 1.3.x spec does not define the field.
	if r.Client.AtLeast(2, 0, 0) && !plan.Enabled.IsNull() && !plan.Enabled.IsUnknown() {
		enabled := plan.Enabled.ValueBool()
		createReq.Enabled = &enabled
	}

	result, err := r.Client.AddIdpUser(ctx, createReq)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("creating IDP user", plan.Name.ValueString(), err)...)
		return
	}

	resp.Diagnostics.Append(applyIdpUser(ctx, &plan, result.User)...)
	plan.OldPassword = tfutil.StringOrPrevious(plan.OldPassword, types.StringNull())

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Created IDP user", map[string]interface{}{"name": plan.Name.ValueString()})
}

func (r *IdpUserResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state IdpUserResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	tflog.Debug(ctx, "Reading IDP user", map[string]interface{}{"name": state.Name.ValueString()})

	result, err := r.Client.GetIdpUser(ctx, state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading IDP user", state.Name.ValueString(), err)...)
		return
	}

	state.ID = types.StringValue(result.User.Name)
	state.Name = types.StringValue(result.User.Name)
	resp.Diagnostics.Append(applyIdpUser(ctx, &state, result.User)...)
	// The password and old_password are write-only: they are kept from state and
	// never refreshed.

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *IdpUserResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state IdpUserResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}
	if !r.checkV2Options(&resp.Diagnostics, plan.Enabled, plan.OldPassword) {
		return
	}

	tflog.Debug(ctx, "Updating IDP user", map[string]interface{}{"name": state.Name.ValueString()})

	// `name` forces replacement, so the in-place changes are the password (the
	// 2.0.0 split endpoint, or PUT /idp/users/{user} before 2.0.0) and the
	// `enabled` flag (PUT /idp/users/{user}/enabled, 2.0.0 and newer).
	passwordChanged := !plan.Password.Equal(state.Password)
	enabledChanged := !plan.Enabled.Equal(state.Enabled) && !plan.Enabled.IsUnknown() && !plan.Enabled.IsNull()

	if passwordChanged {
		result, err := r.Client.ChangeIdpUserPassword(ctx, state.Name.ValueString(), plan.Password.ValueString(), plan.OldPassword.ValueString())
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating IDP user", state.Name.ValueString(), err)...)
			return
		}
		resp.Diagnostics.Append(applyIdpUser(ctx, &state, result.User)...)
	}

	if enabledChanged {
		result, err := r.Client.SetIdpUserEnabled(ctx, state.Name.ValueString(), plan.Enabled.ValueBool())
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating IDP user enabled flag", state.Name.ValueString(), err)...)
			return
		}
		resp.Diagnostics.Append(applyIdpUser(ctx, &state, result.User)...)
	}

	state.Password = plan.Password
	state.OldPassword = tfutil.StringOrPrevious(plan.OldPassword, state.OldPassword)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)

	tflog.Debug(ctx, "Updated IDP user", map[string]interface{}{"name": state.Name.ValueString()})
}

func (r *IdpUserResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state IdpUserResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting IDP user", map[string]interface{}{"name": state.Name.ValueString()})

	_, err := r.Client.RemoveIdpUser(ctx, state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			// Already gone: deleting twice is not an error.
			tflog.Debug(ctx, "IDP user already deleted", map[string]interface{}{"name": state.Name.ValueString()})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting IDP user", state.Name.ValueString(), err)...)
		return
	}

	tflog.Debug(ctx, "Deleted IDP user", map[string]interface{}{"name": state.Name.ValueString()})
}

func (r *IdpUserResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// ImportStatePassthroughID ignores an empty identifier silently, which
	// would leave an import without a name: reject it explicitly instead.
	if req.ID == "" || strings.Contains(req.ID, ":") {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("Expected the username of an existing built-in IDP user (not containing ':'), got: %q", req.ID),
		)
		return
	}

	resource.ImportStatePassthroughID(ctx, path.Root("name"), req, resp)
}

func stringSliceToList(ctx context.Context, items []string) (types.Set, diag.Diagnostics) {
	return tfutil.StringsToSet(items)
}
