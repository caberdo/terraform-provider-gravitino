package secret_providers

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &SecretProvidersDataSource{}
var _ datasource.DataSourceWithConfigure = &SecretProvidersDataSource{}

type SecretProvidersDataSource struct {
	providerbase.DataSource
}

func New() datasource.DataSource {
	return &SecretProvidersDataSource{}
}

// SecretProviderTFSDK is the Terraform model of one provider entry.
type SecretProviderTFSDK struct {
	Name types.String `tfsdk:"name"`
	Type types.String `tfsdk:"type"`
}

// SecretProviderAttrTypes describes one provider entry.
var SecretProviderAttrTypes = map[string]attr.Type{
	"name": types.StringType,
	"type": types.StringType,
}

type SecretProvidersDataSourceModel struct {
	Metalake  types.String `tfsdk:"metalake"`
	Providers types.List   `tfsdk:"providers"`
}

func (d *SecretProvidersDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_secret_providers"
}

func (d *SecretProvidersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the secrets providers registered on the Gravitino server, with the configured " +
			"instance name and provider type of each. The registry is server-wide; the metalake scopes " +
			"authorization, so the caller must be the metalake owner or hold VIEW_SECRET_PROVIDERS on " +
			"it. Requires Gravitino >= 2.0.0, which shipped the secrets API (the 1.4 line never " +
			"released); on an older server this data source fails with an explicit version diagnostic.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name, used to scope authorization.",
			},
			"providers": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The registered secrets providers.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Computed:    true,
							Description: "The configured secrets-provider instance name.",
						},
						"type": schema.StringAttribute{
							Computed:    true,
							Description: "The secrets-provider type identifier.",
						},
					},
				},
			},
		},
	}
}

func (d *SecretProvidersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config SecretProvidersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	metalake := config.Metalake.ValueString()
	result, err := d.Client.ListSecretProviders(ctx, metalake)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("listing secret providers of metalake", metalake, err)...)
		return
	}

	items := make([]attr.Value, 0, len(result.Providers))
	for _, provider := range result.Providers {
		object, diags := types.ObjectValue(SecretProviderAttrTypes, map[string]attr.Value{
			"name": types.StringValue(provider.Name),
			"type": types.StringValue(provider.Type),
		})
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		items = append(items, object)
	}

	providers, diags := types.ListValue(types.ObjectType{AttrTypes: SecretProviderAttrTypes}, items)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.Providers = providers

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

// checkServerVersion rejects a server that predates Gravitino 2.0.0, which
// shipped the secrets API. An unknown version stays permissive, matching
// client.AtLeast.
func checkServerVersion(c *client.Client, diags *diag.Diagnostics) bool {
	if err := c.CheckMinimumVersion(2, 0, 0, "the gravitino_secret_providers data source"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}
