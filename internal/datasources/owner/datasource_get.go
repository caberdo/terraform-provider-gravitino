package owner

import (
	"context"
	"fmt"
	"strings"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &OwnerDataSource{}
var _ datasource.DataSourceWithConfigure = &OwnerDataSource{}

type OwnerDataSource struct {
	providerbase.DataSource
}

func NewOwnerDataSource() datasource.DataSource {
	return &OwnerDataSource{}
}

type OwnerDataSourceModel struct {
	Metalake       types.String `tfsdk:"metalake"`
	ObjectType     types.String `tfsdk:"object_type"`
	ObjectFullName types.String `tfsdk:"object_full_name"`
	OwnerName      types.String `tfsdk:"owner_name"`
	OwnerType      types.String `tfsdk:"owner_type"`
}

func (d *OwnerDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_owner"
}

func (d *OwnerDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"object_type": schema.StringAttribute{
				Required:    true,
				Description: fmt.Sprintf("The metadata object type. One of: %s (upper case singular, as required by the API path). DOMAIN, GLOSSARY_TERM and KNOWLEDGE_BASE_ARTICLE require Gravitino >= 2.0.0 and are rejected on an older server with an explicit diagnostic.", strings.Join(models.OwnerObjectTypes, ", ")),
				Validators: []validator.String{
					stringvalidator.OneOf(models.OwnerObjectTypes...),
				},
			},
			"object_full_name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the metadata object, relative to the metalake (the API rejects a metalake prefix with HTTP 400 IllegalNamespaceException): METALAKE = the metalake name, CATALOG = the catalog name, SCHEMA = 'catalog.schema', TABLE = 'catalog.schema.table', and likewise for FILESET and TOPIC. DOMAIN, GLOSSARY_TERM and KNOWLEDGE_BASE_ARTICLE use their literal name as one path segment; a glossary term name may itself contain dots.",
			},
			"owner_name": schema.StringAttribute{
				Computed:    true,
				Description: "The owner name.",
			},
			"owner_type": schema.StringAttribute{
				Computed:    true,
				Description: "The owner type (USER or GROUP). Gravitino matches this case-insensitively and always answers in lowercase; the provider normalises responses back to upper case.",
			},
		},
	}
}

func (d *OwnerDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config OwnerDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := d.Client.CheckMetadataObjectTypeSupported(ctx, config.ObjectType.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("object_type"), "Unsupported object_type value", err.Error())
		return
	}

	result, err := d.Client.GetOwner(ctx,
		config.Metalake.ValueString(),
		config.ObjectType.ValueString(),
		config.ObjectFullName.ValueString(),
	)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError(
				"Owner not found",
				fmt.Sprintf("No owner is set for %s %q in metalake %q.", config.ObjectType.ValueString(), config.ObjectFullName.ValueString(), config.Metalake.ValueString()),
			)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading owner", config.ObjectFullName.ValueString(), err)...)
		return
	}

	config.OwnerName = types.StringValue(result.Owner.Name)
	config.OwnerType = types.StringValue(models.NormalizeOwnerType(result.Owner.Type))

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}
