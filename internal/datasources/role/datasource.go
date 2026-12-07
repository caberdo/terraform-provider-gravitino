package role

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &RolesDataSource{}
var _ datasource.DataSourceWithConfigure = &RolesDataSource{}

type RolesDataSource struct {
	providerbase.DataSource
}

func New() datasource.DataSource {
	return &RolesDataSource{}
}

type RolesDataSourceModel struct {
	Metalake     types.String `tfsdk:"metalake"`
	ResourceType types.String `tfsdk:"resource_type"`
	Resource     types.String `tfsdk:"resource"`
	Names        types.List   `tfsdk:"names"`
}

func (d *RolesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_roles"
}

func (d *RolesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"resource_type": schema.StringAttribute{
				Required:    true,
				Description: "The type of the metadata object that owns the roles: METALAKE, DOMAIN, CATALOG, SCHEMA, TABLE, FILESET, TOPIC, ROLE, MODEL, SEMANTIC_MODEL, ONTOLOGY, FUNCTION, TAG, POLICY or JOB_TEMPLATE. DOMAIN, SEMANTIC_MODEL and ONTOLOGY require Gravitino >= 2.0.0.",
				Validators: []validator.String{
					stringvalidator.OneOf(models.AllObjectTypes...),
				},
			},
			"resource": schema.StringAttribute{
				Required: true,
				Description: "The full name of the metadata object, relative to the metalake (without the metalake prefix): " +
					"the metalake name itself for a METALAKE, 'my_catalog' for a CATALOG, 'my_catalog.my_schema' for a " +
					"SCHEMA and 'my_catalog.my_schema.my_table' for a TABLE. Gravitino rejects a metalake prefix on " +
					"anything but a METALAKE with HTTP 400 IllegalNamespaceException.",
			},
			"names": schema.ListAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "The names of the roles attached to the metadata object (GET /metalakes/{metalake}/objects/{metadataObjectType}/{metadataObjectFullName}/roles returns a plain name list).",
			},
		},
	}
}

func (d *RolesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config RolesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := config.Metalake.ValueString()
	resource := config.Resource.ValueString()

	if err := d.Client.CheckMetadataObjectTypeSupported(ctx, config.ResourceType.ValueString()); err != nil {
		resp.Diagnostics.AddError("Gravitino 2.0.0 or newer required for this resource_type", err.Error())
		return
	}

	result, err := d.Client.ListRoles(ctx, metalake, config.ResourceType.ValueString(), resource)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing roles for", resource, err)...)
		return
	}

	items := make([]attr.Value, 0, len(result.Names))
	for _, name := range result.Names {
		items = append(items, types.StringValue(name))
	}

	names, listDiags := types.ListValue(types.StringType, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	config.Names = names
	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}
