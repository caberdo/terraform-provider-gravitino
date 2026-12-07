package idp_user

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &IdpUserDataSource{}
var _ datasource.DataSourceWithConfigure = &IdpUserDataSource{}

// IdpUserDataSourceDescription is the schema description shown in the generated docs.
// The built-in IDP REST API is not part of a default Gravitino 1.3.0 server:
// it needs `gravitino.authenticators = basic` (without `simple`),
// `gravitino.server.rest.extensionPackages = org.apache.gravitino.idp.web.rest.feature`
// and a service admin from `gravitino.authorization.serviceAdmins`. Without
// that configuration every IDP endpoint answers HTTP 404.
const IdpUserDataSourceDescription = "Gets a built-in IDP user. " +
	"Requires Gravitino >= 1.3.0, which introduced the built-in identity provider. " +
	"The `enabled` flag is reported by Gravitino >= 2.0.0 and is always true on older " +
	"servers, which have no enable/disable switch. " +
	"The built-in IDP REST API also needs " +
	"`gravitino.authenticators = basic` (without `simple`) and " +
	"`gravitino.server.rest.extensionPackages = org.apache.gravitino.idp.web.rest.feature`, " +
	"and calls must come from a `gravitino.authorization.serviceAdmins` service admin, " +
	"otherwise the endpoint answers HTTP 404."

type IdpUserDataSource struct {
	providerbase.DataSource
}

func NewDataSource() datasource.DataSource {
	return &IdpUserDataSource{}
}

type IdpUserDataSourceModel struct {
	Name    types.String `tfsdk:"name"`
	Enabled types.Bool   `tfsdk:"enabled"`
	Groups  types.Set    `tfsdk:"groups"`
}

func (d *IdpUserDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_idp_user"
}

func (d *IdpUserDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: IdpUserDataSourceDescription,
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The username.",
			},
			"enabled": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the user is enabled. Reported by Gravitino >= 2.0.0; always true on older servers, which have no enable/disable switch.",
			},
			"groups": schema.SetAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "The groups the user belongs to.",
			},
		},
	}
}

func (d *IdpUserDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config IdpUserDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	result, err := d.Client.GetIdpUser(ctx, config.Name.ValueString())
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("reading IDP user", config.Name.ValueString(), err)...)
		return
	}

	config.Name = types.StringValue(result.User.Name)
	config.Enabled = types.BoolValue(result.User.IsEnabled())
	groups, diags := stringSliceToList(ctx, result.User.Groups)
	resp.Diagnostics.Append(diags...)
	config.Groups = groups

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

func stringSliceToList(ctx context.Context, items []string) (types.Set, diag.Diagnostics) {
	return tfutil.StringsToSet(items)
}
