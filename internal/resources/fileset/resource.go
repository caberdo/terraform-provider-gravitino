package fileset

import (
	"context"
	"fmt"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &FilesetResource{}
var _ resource.ResourceWithImportState = &FilesetResource{}
var _ resource.ResourceWithConfigure = &FilesetResource{}
var _ resource.ResourceWithModifyPlan = &FilesetResource{}

type FilesetResource struct {
	providerbase.Resource
}

func New() resource.Resource {
	return &FilesetResource{}
}

type FilesetResourceModel struct {
	ID               types.String `tfsdk:"id"`
	Metalake         types.String `tfsdk:"metalake"`
	Catalog          types.String `tfsdk:"catalog"`
	Schema           types.String `tfsdk:"schema"`
	Name             types.String `tfsdk:"name"`
	Comment          types.String `tfsdk:"comment"`
	Type             types.String `tfsdk:"type"`
	StorageLocation  types.String `tfsdk:"storage_location"`
	Properties       types.Map    `tfsdk:"properties"`
	SecretBindings   types.Map    `tfsdk:"secret_bindings"`
	SecretReferences types.Map    `tfsdk:"secret_references"`
	Audit            types.Object `tfsdk:"audit"`
}

var AuditAttrTypes = models.AuditAttrTypes

func (r *FilesetResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_fileset"
}

func (r *FilesetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Gravitino fileset within a metalake, catalog and schema.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				// The id embeds the fileset name, which the rename update request
				// changes in place, so CompoundID keeps it while unchanged and
				// marks it unknown when a component changes.
				Description: "Composite identifier in the format 'metalake.catalog.schema.fileset'. It changes when the fileset is renamed.",
				PlanModifiers: []planmodifier.String{
					models.CompoundID("metalake", "catalog", "schema", "name"),
				},
			},
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name. Changing it forces the fileset to be recreated, because a fileset is addressed by its metalake, catalog, schema and name.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"catalog": schema.StringAttribute{
				Required:    true,
				Description: "The catalog name. Changing it forces the fileset to be recreated, because a fileset is addressed by its metalake, catalog, schema and name.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"schema": schema.StringAttribute{
				Required:    true,
				Description: "The schema name. Changing it forces the fileset to be recreated, because a fileset is addressed by its metalake, catalog, schema and name.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The fileset name. Renaming a fileset is applied in place through the Gravitino rename update request.",
			},
			"comment": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "A comment or description for the fileset. Changing it is applied in place; setting it to an empty string removes the comment.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"type": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The fileset type, either 'managed' or 'external'. Changing it is applied in place on Gravitino 2.0.0 or newer through the updateType request, which leaves the identity, the storage location and the files untouched; on an older server the same change forces the fileset to be recreated, because its update API cannot change the type. Converting to 'external' keeps the data and stops managing it, so dropping the fileset later retains the data; converting to 'managed' hands the data over to Gravitino, which then deletes it when the fileset is dropped. A replacement on an older server drops the existing fileset first, so a managed fileset loses its data and an external fileset loses only its metadata.",
				Validators: []validator.String{
					stringvalidator.OneOf("managed", "external"),
				},
				PlanModifiers: []planmodifier.String{
					// UseStateForUnknown: an omitted Optional+Computed attribute is
					// unknown in the plan, and the type change would then look like
					// a change on every update. Whether a type change is applied in
					// place or replaces the fileset depends on the server version,
					// which a plan modifier cannot read: ModifyPlan decides it.
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"storage_location": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The storage location for the fileset. Mandatory for external filesets; managed filesets default to the location of their namespace. Changing it forces the fileset to be recreated: the Gravitino fileset update API cannot change the storage location.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"properties": schema.MapAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "A map of key-value properties for the fileset. Adding, changing and removing entries is applied in place. Gravitino 2.0.0 omits reserved and hidden properties from API responses and masks other hidden property values as '******'; the provider keeps the configured value in state and emits a warning naming the keys the server did not return.",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"secret_bindings": schema.MapNestedAttribute{
				Optional: true,
				Description: "Secret bindings written through a registered secrets provider, keyed by property " +
					"name. Each entry names the provider and carries the plaintext secret; Gravitino writes the " +
					"secret through the provider and persists a URN as the property value. `plaintext` is " +
					"write-only: it is sent on create and update, never returned by the API and never refreshed " +
					"into state. Removing an entry removes the property with a removeProperty request. Must not " +
					"overlap with `secret_references`. Requires Gravitino >= 2.0.0, which shipped the secrets API.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"provider": schema.StringAttribute{
							Required:    true,
							Description: "Registered secrets-provider instance name.",
						},
						"plaintext": schema.StringAttribute{
							Required:  true,
							Sensitive: true,
							Description: "The plaintext secret to write through the provider. Write-only: the server " +
								"stores a URN and never returns the plaintext.",
						},
					},
				},
			},
			"secret_references": schema.MapNestedAttribute{
				Optional: true,
				Description: "Secret references that point at an external locator, keyed by property name. Each " +
					"entry names the provider and the provider-specific locator attributes; the server builds and " +
					"persists a URN as the property value. Removing an entry removes the property with a " +
					"removeProperty request. Must not overlap with `secret_bindings`. Requires Gravitino >= 2.0.0, " +
					"which shipped the secrets API.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"provider": schema.StringAttribute{
							Required:    true,
							Description: "Registered secrets-provider instance name.",
						},
						"attributes": schema.MapAttribute{
							Required:    true,
							ElementType: types.StringType,
							Description: "Provider-specific locator keys; must contain at least one entry.",
							Validators: []validator.Map{
								mapvalidator.SizeAtLeast(1),
							},
						},
					},
				},
			},
			"audit": schema.ObjectAttribute{
				Computed:       true,
				AttributeTypes: AuditAttrTypes,
				Description:    "Audit information for the fileset. The server updates last_modifier and last_modified_time on every in-place update, so this attribute deliberately has no UseStateForUnknown plan modifier: the refreshed values are written to state after apply.",
			},
		},
	}
}

// ModifyPlan decides whether a change of `type` can be applied in place or
// needs a new fileset. The decision cannot live in a plan modifier: only
// Gravitino 2.0.0 and newer serve the `updateType` request, so it depends on the
// server version the plan modifiers cannot read.
func (r *FilesetResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// A create has no state to compare with and a destroy has no plan: neither
	// can carry a type change.
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}

	var plan, state FilesetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// An omitted Optional+Computed type is resolved from state by
	// UseStateForUnknown before ModifyPlan runs, but an unknown value carries no
	// information either way.
	if plan.Type.IsUnknown() || plan.Type.IsNull() ||
		state.Type.IsUnknown() || state.Type.IsNull() ||
		plan.Type.Equal(state.Type) {
		return
	}

	version, err := r.resolveServerVersion(ctx)
	if err != nil || !models.ValidServerVersion(version) {
		// Fail open, matching client.CheckMinimumVersion: a blocked version
		// endpoint must not turn a conversion the server may well serve into a
		// destroy-and-recreate that drops the fileset (and, for a managed
		// fileset, its data). Update names the required version whenever the
		// version is known to be too old.
		tflog.Warn(ctx, "Cannot detect the Gravitino version; planning the fileset type change in place", map[string]interface{}{
			"metalake": state.Metalake.ValueString(),
			"catalog":  state.Catalog.ValueString(),
			"schema":   state.Schema.ValueString(),
			"name":     state.Name.ValueString(),
			"error":    versionError(err),
		})
		resp.Diagnostics.AddAttributeWarning(
			path.Root("type"),
			"Cannot verify that the fileset type can be changed in place",
			fmt.Sprintf("Changing a fileset type in place requires Gravitino >= 2.0.0 and the server version could not be detected, so Terraform plans the change in place (%s -> %s) rather than replacing the fileset, which would drop it. If the server predates 2.0.0, the apply fails instead.",
				state.Type.ValueString(), plan.Type.ValueString()),
		)
		return
	}

	if models.ServerVersionAtLeast(version, 2, 0, 0) {
		return
	}

	// Older servers have no updateType request, so the only way to change the
	// type is to drop and recreate the fileset. Say so: a replacement drops the
	// current fileset, and the plan must not hide that behind a version number.
	resp.RequiresReplace = append(resp.RequiresReplace, path.Root("type"))
	resp.Diagnostics.AddAttributeWarning(
		path.Root("type"),
		"Changing a fileset type requires Gravitino >= 2.0.0",
		fmt.Sprintf("The server reports Gravitino version %q, which cannot change the type of an existing fileset: Terraform therefore plans a replacement (%s -> %s) that drops the current fileset and creates a new one, keeping neither its identity nor, for a managed fileset, its data. Gravitino >= 2.0.0 applies the same change in place with updateType.",
			version, state.Type.ValueString(), plan.Type.ValueString()),
	)
}

// resolveServerVersion returns the version the plan decision needs. The version
// detected at provider.Configure is reused, and GET /api/version is only probed
// when none was detected. Schema-only unit tests have no client, which counts as
// an unknown version.
func (r *FilesetResource) resolveServerVersion(ctx context.Context) (string, error) {
	if r.Client == nil {
		return "", nil
	}
	return r.Client.ResolveServerVersion(ctx)
}

// versionError renders the reason a version probe failed for a log field.
func versionError(err error) string {
	if err == nil {
		return "the server reported no parsable version"
	}
	return err.Error()
}

func (r *FilesetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan FilesetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating fileset", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "catalog": plan.Catalog.ValueString(), "schema": plan.Schema.ValueString(), "name": plan.Name.ValueString()})

	if err := models.CheckSecretOverlap(plan.SecretBindings, plan.SecretReferences); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("secret_references"), "Overlapping secret property", err.Error())
		return
	}
	if !r.checkSecretFieldsSupported(&resp.Diagnostics, plan.SecretBindings, plan.SecretReferences) {
		return
	}

	// comment, type, storage_location and properties are Optional+Computed, so an
	// attribute omitted from the configuration is UNKNOWN at this point. Sending
	// the zero value is correct for them: the fields are nullable/optional in
	// FilesetCreateRequest and the server fills in the defaults.
	createReq := &models.FilesetCreateRequest{
		Name:             plan.Name.ValueString(),
		Comment:          plan.Comment.ValueString(),
		Type:             plan.Type.ValueString(),
		StorageLocation:  plan.StorageLocation.ValueString(),
		Properties:       tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics),
		SecretBindings:   models.SecretBindingsFromTF(ctx, plan.SecretBindings, &resp.Diagnostics),
		SecretReferences: models.SecretReferencesFromTF(ctx, plan.SecretReferences, &resp.Diagnostics),
	}
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.Client.CreateFileset(ctx, plan.Metalake.ValueString(), plan.Catalog.ValueString(), plan.Schema.ValueString(), createReq)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("creating fileset", plan.Name.ValueString(), err)...)
		return
	}

	mergeFilesetResponse(ctx, &resp.Diagnostics, plan.Metalake.ValueString(), plan.Catalog.ValueString(), plan.Schema.ValueString(), &result.Fileset, &plan, false)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Created fileset", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "catalog": plan.Catalog.ValueString(), "schema": plan.Schema.ValueString(), "name": plan.Name.ValueString()})
}

func (r *FilesetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state FilesetResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading fileset", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "schema": state.Schema.ValueString(), "name": state.Name.ValueString()})

	result, err := r.Client.GetFileset(ctx, state.Metalake.ValueString(), state.Catalog.ValueString(), state.Schema.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading fileset", state.Name.ValueString(), err)...)
		return
	}

	mergeFilesetResponse(ctx, &resp.Diagnostics, state.Metalake.ValueString(), state.Catalog.ValueString(), state.Schema.ValueString(), &result.Fileset, &state, true)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)

	tflog.Debug(ctx, "Read fileset", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "schema": state.Schema.ValueString(), "name": state.Name.ValueString()})
}

func (r *FilesetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state FilesetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The fileset is still addressed by its state (old) name: a rename must be
	// sent TO the old name, never to the new one.
	oldName := state.Name.ValueString()

	tflog.Debug(ctx, "Updating fileset", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "schema": state.Schema.ValueString(), "name": oldName})

	if err := models.CheckSecretOverlap(plan.SecretBindings, plan.SecretReferences); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("secret_references"), "Overlapping secret property", err.Error())
		return
	}
	if !r.checkSecretFieldsSupported(&resp.Diagnostics, plan.SecretBindings, plan.SecretReferences) {
		return
	}

	// storage_location and the parents are RequiresReplace, so only name, type,
	// comment, properties and the secret maps can reach this point.
	var updates []interface{}

	if !plan.Name.IsUnknown() && !plan.Name.Equal(state.Name) {
		updates = append(updates, models.NewRenameFilesetRequest(plan.Name.ValueString()))
	}

	// The type is mutable in place from Gravitino 2.0.0, whose updateType request
	// keeps the identity, the storage locations and the files. ModifyPlan plans a
	// replacement when the server is known to predate it, so a type change reaches
	// this point only on 2.0.0 or newer, or when the version could not be read.
	// Resolve it once more so a version that became readable fails with an explicit
	// diagnostic instead of the server's opaque 400; a version that stays unreadable
	// is permissive, because the request may well be served.
	if !plan.Type.IsUnknown() && !plan.Type.Equal(state.Type) {
		version, err := r.resolveServerVersion(ctx)
		if err == nil && models.ValidServerVersion(version) && !models.ServerVersionAtLeast(version, 2, 0, 0) {
			resp.Diagnostics.AddAttributeError(
				path.Root("type"),
				"Changing a fileset type in place requires Gravitino >= 2.0.0",
				fmt.Sprintf("The server reports Gravitino version %q, which cannot change the type of an existing fileset. Gravitino >= 2.0.0 applies the same change in place with updateType.", version),
			)
			return
		}
		updates = append(updates, models.NewUpdateFilesetTypeRequest(plan.Type.ValueString()))
	}

	// comment and properties are Optional+Computed: when the configuration omits
	// them their planned value can still be unknown. An unknown value carries no
	// information, so nothing may be sent for it.
	if !plan.Comment.IsUnknown() && !plan.Comment.Equal(state.Comment) {
		if plan.Comment.IsNull() || plan.Comment.ValueString() == "" {
			updates = append(updates, models.NewRemoveFilesetCommentRequest())
		} else {
			updates = append(updates, models.NewUpdateFilesetCommentRequest(plan.Comment.ValueString()))
		}
	}

	if !plan.Properties.IsUnknown() && !plan.Properties.Equal(state.Properties) {
		oldProps := tfutil.StringMap(ctx, state.Properties, &resp.Diagnostics)
		newProps := tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}

		for k, v := range newProps {
			if oldV, exists := oldProps[k]; !exists || oldV != v {
				updates = append(updates, models.NewSetFilesetPropertyRequest(k, v))
			}
		}
		for k := range oldProps {
			if _, exists := newProps[k]; !exists {
				updates = append(updates, models.NewRemoveFilesetPropertyRequest(k))
			}
		}
	}

	// One changed property yields exactly one setSecretBinding or
	// setSecretReference; a property that no longer holds either is removed with
	// removeProperty. An unknown value is resolved during apply, so it is not
	// diffed.
	if models.SecretMapsKnown(plan.SecretBindings, plan.SecretReferences) &&
		(!plan.SecretBindings.Equal(state.SecretBindings) || !plan.SecretReferences.Equal(state.SecretReferences)) {
		changes := models.DiffSecretProperties(
			models.SecretBindingsFromTF(ctx, state.SecretBindings, &resp.Diagnostics),
			models.SecretReferencesFromTF(ctx, state.SecretReferences, &resp.Diagnostics),
			models.SecretBindingsFromTF(ctx, plan.SecretBindings, &resp.Diagnostics),
			models.SecretReferencesFromTF(ctx, plan.SecretReferences, &resp.Diagnostics),
		)
		if resp.Diagnostics.HasError() {
			return
		}
		for _, change := range changes {
			switch {
			case change.Binding != nil:
				updates = append(updates, models.NewSetFilesetSecretBindingRequest(change.Property, *change.Binding))
			case change.Reference != nil:
				updates = append(updates, models.NewSetFilesetSecretReferenceRequest(change.Property, *change.Reference))
			default:
				updates = append(updates, models.NewRemoveFilesetPropertyRequest(change.Property))
			}
		}
	}

	if len(updates) == 0 {
		// Nothing to send. A provider-produced state must not contain unknown
		// values, so every unresolved field of the plan is written from the prior
		// state (or null when the prior value is not usable).
		plan.ID = tfutil.StringOrPrevious(plan.ID, state.ID)
		plan.Name = tfutil.StringOrPrevious(plan.Name, state.Name)
		plan.Comment = tfutil.StringOrPrevious(plan.Comment, state.Comment)
		plan.Type = tfutil.StringOrPrevious(plan.Type, state.Type)
		plan.StorageLocation = tfutil.StringOrPrevious(plan.StorageLocation, state.StorageLocation)
		plan.Properties = tfutil.MapOrPrevious(ctx, plan.Properties, state.Properties)
		plan.SecretBindings = tfutil.MapOrPrevious(ctx, plan.SecretBindings, state.SecretBindings)
		plan.SecretReferences = tfutil.MapOrPrevious(ctx, plan.SecretReferences, state.SecretReferences)
		plan.Audit = tfutil.ObjectOrPrevious(ctx, plan.Audit, state.Audit)
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		tflog.Debug(ctx, "Updated fileset", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "catalog": plan.Catalog.ValueString(), "schema": plan.Schema.ValueString(), "name": plan.Name.ValueString()})
		return
	}

	result, err := r.Client.UpdateFileset(ctx, state.Metalake.ValueString(), state.Catalog.ValueString(), state.Schema.ValueString(), oldName, updates)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("updating fileset", oldName, err)...)
		return
	}

	// The response carries the updated fileset, including the new name and id after
	// a rename.
	mergeFilesetResponse(ctx, &resp.Diagnostics, plan.Metalake.ValueString(), plan.Catalog.ValueString(), plan.Schema.ValueString(), &result.Fileset, &plan, false)
	if resp.Diagnostics.HasError() {
		return
	}

	// A provider-produced state must never contain unknown values, also not for
	// the write-only secret maps.
	plan.SecretBindings = tfutil.MapOrPrevious(ctx, plan.SecretBindings, state.SecretBindings)
	plan.SecretReferences = tfutil.MapOrPrevious(ctx, plan.SecretReferences, state.SecretReferences)

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Updated fileset", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "catalog": plan.Catalog.ValueString(), "schema": plan.Schema.ValueString(), "name": plan.Name.ValueString()})
}

func (r *FilesetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state FilesetResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting fileset", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "schema": state.Schema.ValueString(), "name": state.Name.ValueString()})

	_, err := r.Client.DropFileset(ctx, state.Metalake.ValueString(), state.Catalog.ValueString(), state.Schema.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			// Already gone: the delete is idempotent.
			tflog.Debug(ctx, "Fileset already deleted", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "schema": state.Schema.ValueString(), "name": state.Name.ValueString()})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting fileset", state.Name.ValueString(), err)...)
		return
	}

	tflog.Debug(ctx, "Deleted fileset", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "schema": state.Schema.ValueString(), "name": state.Name.ValueString()})
}

// checkSecretFieldsSupported rejects a server that predates Gravitino 2.0.0,
// which shipped the secrets API, when the plan configures a secret binding or
// reference. An unknown version stays permissive, matching client.AtLeast.
func (r *FilesetResource) checkSecretFieldsSupported(diags *diag.Diagnostics, bindings, references types.Map) bool {
	if len(models.SecretPropertyNames(bindings, references)) == 0 {
		return true
	}
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_fileset secret_bindings and secret_references attributes"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

func (r *FilesetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportID(req, resp, 4, "metalake.catalog.schema.fileset")
	if !ok {
		return
	}

	metalake := parts[0]
	catalog := parts[1]
	schemaName := parts[2]
	name := parts[3]

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), metalake)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("catalog"), catalog)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("schema"), schemaName)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// mergeFilesetResponse copies an API fileset response into the Terraform model.
//
// Values that are already known in `model` win over the response in apply mode
// (refresh == false): Terraform rejects an applied state that differs from the
// plan for an attribute that was known in the plan, and the server rewrites what
// it is given (it appends the "default-location-name" property and normalizes
// "file:///path" storage locations to "file:/path"). Unknown values are filled
// from the response, which is what makes id and audit known after apply.
//
// In refresh mode (Read) the server's values are adopted for everything except
// storage_location. Gravitino cannot change the storage location of an existing
// fileset (the fileset update API has no such request), so the only way the
// echoed value can differ from the configured one is server-side normalisation;
// adopting it would make Terraform plan a replacement on every run. An empty
// state value is still filled from the response, so imports keep working.
func mergeFilesetResponse(ctx context.Context, diags *diag.Diagnostics, metalake, catalog, schemaName string, fileset *models.Fileset, model *FilesetResourceModel, refresh bool) {
	if fileset != nil {
		name := fileset.Name
		if !refresh && !model.Name.IsUnknown() && !model.Name.IsNull() && model.Name.ValueString() != "" {
			// The configured (planned) name is the promise Terraform holds us to.
			name = model.Name.ValueString()
		}
		model.Name = types.StringValue(name)

		if refresh || model.Comment.IsUnknown() || model.Comment.IsNull() {
			model.Comment = types.StringValue(fileset.Comment)
		}
		if refresh || model.Type.IsUnknown() || model.Type.IsNull() {
			model.Type = types.StringValue(fileset.Type)
		}
		if model.StorageLocation.IsUnknown() || model.StorageLocation.IsNull() {
			model.StorageLocation = types.StringValue(fileset.StorageLocation)
		}
		if model.Properties.IsUnknown() || model.Properties.IsNull() {
			// No configured property set (create with the attribute omitted, or an
			// import): adopt the server's map, minus the properties Gravitino manages
			// itself and the ones a secret binding or reference owns (their server
			// value is a provider URN, not a configured property value), so the value
			// is known after apply and no server-only key leaks into state.
			props, d := types.MapValueFrom(ctx, types.StringType, serverProperties(fileset.Properties, models.SecretPropertyNames(model.SecretBindings, model.SecretReferences)))
			diags.Append(d...)
			if !diags.HasError() {
				model.Properties = props
			}
		} else if refresh {
			// Refresh mode: keep the configured key set, take the server's value for
			// every key it reports. Server-only keys (the "default-location-name"
			// property Gravitino appends) are never added, configured keys are never
			// dropped.
			model.Properties = projectProperties(ctx, model.Properties, fileset.Properties, diags)
		}

		model.ID = types.StringValue(metalake + "." + catalog + "." + schemaName + "." + fileset.Name)

		auditObj, d := auditToObjectValue(ctx, fileset.Audit)
		diags.Append(d...)
		if !diags.HasError() {
			model.Audit = auditObj
		}
	}

	model.Metalake = types.StringValue(metalake)
	model.Catalog = types.StringValue(catalog)
	model.Schema = types.StringValue(schemaName)
}

// serverManagedProperties are the property keys Gravitino adds to a fileset
// itself (measured against 1.3.0: a created fileset always carries
// "default-location-name"). They are never written into state when the
// configuration does not ask for them, otherwise they would look like permanent
// drift and would be sent back as removeProperty requests.
var serverManagedProperties = map[string]struct{}{
	"default-location-name": {},
}

// serverProperties returns the server's property map without the keys Gravitino
// manages itself and without the keys a secret binding or reference owns.
func serverProperties(props map[string]string, secretProperties map[string]struct{}) map[string]string {
	out := make(map[string]string, len(props))
	for k, v := range props {
		if _, managed := serverManagedProperties[k]; managed {
			continue
		}
		if _, secret := secretProperties[k]; secret {
			continue
		}
		if tfutil.IsMaskedPropertyValue(v) {
			continue
		}
		out[k] = v
	}
	return out
}

// projectProperties returns the values of `current` (the configured key set) with
// the value the server reports for each key that it also reports. A key whose
// reported value is Gravitino's mask placeholder is not echoed back, so the
// configured value is kept and a warning names it: storing the mask would make
// the next plan diff against the configuration.
func projectProperties(ctx context.Context, current types.Map, server map[string]string, diags *diag.Diagnostics) types.Map {
	out := make(map[string]string)
	for k, v := range current.Elements() {
		if serverValue, ok := server[k]; ok && !tfutil.IsMaskedPropertyValue(serverValue) {
			out[k] = serverValue
			continue
		}
		if s, ok := v.(types.String); ok && !s.IsUnknown() {
			out[k] = s.ValueString()
		}
	}
	configured := make(map[string]string, len(current.Elements()))
	for k, v := range current.Elements() {
		if s, ok := v.(types.String); ok && !s.IsUnknown() {
			configured[k] = s.ValueString()
		}
	}
	tfutil.AppendUnexposedPropertyWarning(diags, path.Root("properties"), "fileset", configured, server)
	value, d := types.MapValueFrom(ctx, types.StringType, out)
	diags.Append(d...)
	return value
}

func auditToObjectValue(ctx context.Context, audit *models.Audit) (types.Object, diag.Diagnostics) {
	return models.AuditToObjectValue(ctx, audit)
}
