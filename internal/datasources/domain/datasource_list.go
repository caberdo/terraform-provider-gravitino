package domain

import (
	"context"
	"fmt"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &DomainsDataSource{}
var _ datasource.DataSourceWithConfigure = &DomainsDataSource{}

// DomainsDataSource lists every visible top-level domain and subdomain of a
// metalake.
type DomainsDataSource struct {
	providerbase.DataSource
}

func NewListDataSource() datasource.DataSource {
	return &DomainsDataSource{}
}

type DomainsDataSourceModel struct {
	Metalake types.String `tfsdk:"metalake"`
	Domains  types.List   `tfsdk:"domains"`
}

type DomainItemModel struct {
	Name       types.String `tfsdk:"name"`
	Comment    types.String `tfsdk:"comment"`
	Properties types.Map    `tfsdk:"properties"`
	Status     types.String `tfsdk:"status"`
	Parent     types.String `tfsdk:"parent"`
	BackingTag types.Object `tfsdk:"backing_tag"`
	Audit      types.Object `tfsdk:"audit"`
}

var DomainItemAttrTypes = map[string]attr.Type{
	"name":        types.StringType,
	"comment":     types.StringType,
	"properties":  types.MapType{ElemType: types.StringType},
	"status":      types.StringType,
	"parent":      types.StringType,
	"backing_tag": types.ObjectType{AttrTypes: BackingTagAttrTypes},
	"audit":       types.ObjectType{AttrTypes: AuditAttrTypes},
}

func (d *DomainsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_domains"
}

func (d *DomainsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	nested := domainComputedAttributes()
	nested["name"] = schema.StringAttribute{
		Computed:    true,
		Description: "The domain name.",
	}

	resp.Schema = schema.Schema{
		Description: "Lists every visible top-level domain and subdomain of a metalake, including their parent and backing tag. " +
			"Requires Gravitino >= 2.0.0, which introduced domains.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"domains": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: nested,
				},
			},
		},
	}
}

func (d *DomainsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config DomainsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := d.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_domains data source"); err != nil {
		resp.Diagnostics.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return
	}

	metalake := config.Metalake.ValueString()

	result, err := d.Client.ListDomains(ctx, metalake)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError(
				"Metalake not found",
				fmt.Sprintf("No metalake %q exists; cannot list its domains.", metalake),
			)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("listing domains", metalake, err)...)
		return
	}

	items := make([]attr.Value, 0, len(result.Domains))
	for i := range result.Domains {
		domain := result.Domains[i]
		item := domainToItemModel(ctx, &domain, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		obj, objDiags := types.ObjectValueFrom(ctx, DomainItemAttrTypes, item)
		resp.Diagnostics.Append(objDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		items = append(items, obj)
	}

	domainsList, listDiags := types.ListValue(types.ObjectType{AttrTypes: DomainItemAttrTypes}, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	config.Domains = domainsList
	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

func domainToItemModel(ctx context.Context, domain *models.Domain, diags *diag.Diagnostics) *DomainItemModel {
	item := &DomainItemModel{
		Name:       types.StringValue(domain.Name),
		Comment:    types.StringValue(domain.Comment),
		Status:     domainStatus(domain.Status),
		Parent:     domainParent(domain.Parent),
		BackingTag: backingTagValue(domain.BackingTag, diags),
	}

	props, d := types.MapValueFrom(ctx, types.StringType, domain.Properties)
	diags.Append(d...)
	if diags.HasError() {
		return item
	}
	item.Properties = props

	auditObj, d := models.AuditToObjectValue(ctx, domain.Audit)
	diags.Append(d...)
	if diags.HasError() {
		return item
	}
	item.Audit = auditObj

	return item
}
