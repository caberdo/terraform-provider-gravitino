package schema

import (
	"context"
	"fmt"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &SchemaResource{}
var _ resource.ResourceWithImportState = &SchemaResource{}
var _ resource.ResourceWithConfigure = &SchemaResource{}

var auditAttrTypes = models.AuditAttrTypes

type SchemaResource struct {
	providerbase.Resource
}

type SchemaResourceModel struct {
	ID         types.String `tfsdk:"id"`
	Metalake   types.String `tfsdk:"metalake"`
	Catalog    types.String `tfsdk:"catalog"`
	Name       types.String `tfsdk:"name"`
	Comment    types.String `tfsdk:"comment"`
	Properties types.Map    `tfsdk:"properties"`
	Audit      types.Object `tfsdk:"audit"`
}

func NewSchemaResource() resource.Resource {
	return &SchemaResource{}
}

func (r *SchemaResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_schema"
}

func (r *SchemaResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Gravitino schema within a metalake and catalog.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The compound identifier in the format metalake.catalog.schema.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"metalake": schema.StringAttribute{
				Description: "The metalake name. Changing it forces the schema to be recreated, because a schema is addressed by its metalake, catalog and name.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"catalog": schema.StringAttribute{
				Description: "The catalog name. Changing it forces the schema to be recreated, because a schema is addressed by its metalake, catalog and name.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The schema name. Changing it forces the schema to be recreated: the Gravitino schema update API only supports property updates, not renaming.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"comment": schema.StringAttribute{
				Description: "A comment describing the schema. Changing it forces the schema to be recreated: the Gravitino schema update API only supports property updates, not comment updates.",
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"properties": schema.MapAttribute{
				Description: "Key-value properties for the schema. Adding, changing and removing entries is applied in place; no other schema attribute can be updated in place. Gravitino 2.0.0 omits reserved and hidden properties from API responses and masks other hidden property values as '******'; the provider keeps the configured value in state and emits a warning naming the keys the server did not return.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"audit": schema.ObjectAttribute{
				Description:    "Audit information for the schema. The server sets last_modifier and last_modified_time on every in-place update, so this attribute deliberately has no UseStateForUnknown plan modifier: an update writes the refreshed values to state.",
				Computed:       true,
				AttributeTypes: auditAttrTypes,
			},
		},
	}
}

func (r *SchemaResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan SchemaResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating schema", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "catalog": plan.Catalog.ValueString(), "name": plan.Name.ValueString()})

	properties := tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := &models.SchemaCreateRequest{
		Name:       plan.Name.ValueString(),
		Comment:    plan.Comment.ValueString(),
		Properties: properties,
	}

	schemaResp, err := r.Client.CreateSchema(ctx, plan.Metalake.ValueString(), plan.Catalog.ValueString(), createReq)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("creating schema", plan.Name.ValueString(), err)...)
		return
	}

	r.mergeSchemaResponse(ctx, schemaResp, &plan, &resp.Diagnostics, false)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "Created schema", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "catalog": plan.Catalog.ValueString(), "name": plan.Name.ValueString()})
}

func (r *SchemaResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state SchemaResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading schema", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "name": state.Name.ValueString()})

	schemaResp, err := r.Client.GetSchema(ctx, state.Metalake.ValueString(), state.Catalog.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading schema", state.Name.ValueString(), err)...)
		return
	}

	r.mergeSchemaResponse(ctx, schemaResp, &state, &resp.Diagnostics, true)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *SchemaResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state SchemaResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Updating schema", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "name": state.Name.ValueString()})

	// Only `properties` can be updated in place: metalake, catalog, name and
	// comment are RequiresReplace. The Gravitino schema update API accepts
	// nothing else (SchemaUpdateRequest oneOf setProperty/removeProperty).
	var updates []interface{}

	if !plan.Properties.IsUnknown() && !plan.Properties.Equal(state.Properties) {
		oldProps := tfutil.StringMap(ctx, state.Properties, &resp.Diagnostics)
		newProps := tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}

		for k := range oldProps {
			if _, exists := newProps[k]; !exists {
				updates = append(updates, models.NewRemoveSchemaPropertyRequest(k))
			}
		}
		for k, v := range newProps {
			if oldVal, exists := oldProps[k]; !exists || oldVal != v {
				updates = append(updates, models.NewSetSchemaPropertyRequest(k, v))
			}
		}
	}

	if len(updates) == 0 {
		// Nothing to send. audit has no UseStateForUnknown plan modifier (the server
		// refreshes it on every update), so its unknown plan value is filled from the
		// prior state here. Name, comment and properties are always known.
		if plan.Audit.IsUnknown() {
			plan.Audit = state.Audit
		}
		if plan.ID.IsUnknown() {
			plan.ID = state.ID
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		tflog.Debug(ctx, "Updated schema", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "catalog": plan.Catalog.ValueString(), "name": plan.Name.ValueString()})
		return
	}

	schemaResp, err := r.Client.UpdateSchema(ctx, state.Metalake.ValueString(), state.Catalog.ValueString(), state.Name.ValueString(), updates)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("updating schema", state.Name.ValueString(), err)...)
		return
	}

	r.mergeSchemaResponse(ctx, schemaResp, &plan, &resp.Diagnostics, false)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "Updated schema", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "catalog": plan.Catalog.ValueString(), "name": plan.Name.ValueString()})
}

func (r *SchemaResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state SchemaResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting schema", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "name": state.Name.ValueString()})

	_, err := r.Client.DropSchema(ctx, state.Metalake.ValueString(), state.Catalog.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			// Already gone: the delete is idempotent.
			tflog.Debug(ctx, "Schema already deleted", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "name": state.Name.ValueString()})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting schema", state.Name.ValueString(), err)...)
		return
	}

	tflog.Debug(ctx, "Deleted schema", map[string]interface{}{"metalake": state.Metalake.ValueString(), "catalog": state.Catalog.ValueString(), "name": state.Name.ValueString()})
}

func (r *SchemaResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportID(req, resp, 3, "metalake.catalog.schema")
	if !ok {
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("catalog"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[2])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// mergeSchemaResponse copies an API schema response into the Terraform model.
//
// In apply mode (refresh == false) the values that were already known in the plan
// win: Terraform rejects an applied state that differs from the plan, while the
// server is free to normalise or extend what it stores. Only the computed
// attributes (id and audit), which are unknown in the plan, are taken from the
// response. Read (refresh == true) adopts the server's values so that drift is
// visible.
func (r *SchemaResource) mergeSchemaResponse(ctx context.Context, schemaResp *models.SchemaResponse, m *SchemaResourceModel, diags *diag.Diagnostics, refresh bool) {
	schema := schemaResp.Schema

	if refresh {
		m.Name = types.StringValue(schema.Name)
		// An empty string/empty map is not the same as null in Terraform: a
		// configuration that sets comment = "" or properties = {} plans a known empty
		// value, so the refreshed state must stay empty rather than become null.
		if schema.Comment != "" {
			m.Comment = types.StringValue(schema.Comment)
		} else if m.Comment.IsNull() {
			m.Comment = types.StringNull()
		} else {
			m.Comment = types.StringValue("")
		}
		m.Properties = mergeSchemaProperties(ctx, schema.Properties, m.Properties, diags)
	} else if m.Name.IsUnknown() || m.Name.IsNull() || m.Name.ValueString() == "" {
		m.Name = types.StringValue(schema.Name)
	}

	m.ID = types.StringValue(fmt.Sprintf("%s.%s.%s", m.Metalake.ValueString(), m.Catalog.ValueString(), m.Name.ValueString()))

	auditObj, d := auditToObject(schema.Audit)
	diags.Append(d...)
	m.Audit = auditObj
}

// mergeSchemaProperties keeps the configured property set on refresh: the
// server's value wins for every key it echoes, while a key it omits (Gravitino
// 2.0.0 omits reserved and hidden properties) or masks keeps the state value.
// One warning names the keys the server did not return; storing the mask or
// dropping the key would make the next plan diff against the configuration.
//
// A null or unknown current map (an import) adopts the server's properties,
// minus the mask placeholders Gravitino returns instead of hidden values.
func mergeSchemaProperties(ctx context.Context, server map[string]string, current types.Map, diags *diag.Diagnostics) types.Map {
	if current.IsNull() || current.IsUnknown() {
		serverOnly := make(map[string]string, len(server))
		for k, v := range server {
			if !tfutil.IsMaskedPropertyValue(v) {
				serverOnly[k] = v
			}
		}
		if len(serverOnly) == 0 {
			return types.MapNull(types.StringType)
		}
		props, d := types.MapValueFrom(ctx, types.StringType, serverOnly)
		diags.Append(d...)
		return props
	}

	configured := make(map[string]string)
	diags.Append(current.ElementsAs(ctx, &configured, false)...)
	if diags.HasError() {
		return current
	}

	merged := make(map[string]string, len(configured))
	for k, v := range configured {
		if serverValue, ok := server[k]; ok && !tfutil.IsMaskedPropertyValue(serverValue) {
			merged[k] = serverValue
			continue
		}
		merged[k] = v
	}
	tfutil.AppendUnexposedPropertyWarning(diags, path.Root("properties"), "schema", configured, server)

	props, d := types.MapValueFrom(ctx, types.StringType, merged)
	diags.Append(d...)
	if diags.HasError() {
		return current
	}
	return props
}

func auditToObject(audit *models.Audit) (types.Object, diag.Diagnostics) {
	return models.AuditToObjectValue(context.Background(), audit)
}
