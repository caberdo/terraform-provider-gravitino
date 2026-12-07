package domain

import (
	"context"
	"fmt"
	"strings"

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

var _ datasource.DataSource = &ObjectDomainsDataSource{}
var _ datasource.DataSourceWithConfigure = &ObjectDomainsDataSource{}

// ObjectDomainsDataSource lists the domains whose scopes contain one leaf
// metadata object.
type ObjectDomainsDataSource struct {
	providerbase.DataSource
}

func NewObjectDomainsDataSource() datasource.DataSource {
	return &ObjectDomainsDataSource{}
}

type ObjectDomainsDataSourceModel struct {
	Metalake       types.String `tfsdk:"metalake"`
	ObjectType     types.String `tfsdk:"object_type"`
	ObjectFullName types.String `tfsdk:"object_full_name"`
	Domains        types.List   `tfsdk:"domains"`
}

type ObjectDomainItemModel struct {
	Name       types.String `tfsdk:"name"`
	Comment    types.String `tfsdk:"comment"`
	Properties types.Map    `tfsdk:"properties"`
	Status     types.String `tfsdk:"status"`
	Parent     types.String `tfsdk:"parent"`
	BackingTag types.Object `tfsdk:"backing_tag"`
	Audit      types.Object `tfsdk:"audit"`
	Relations  types.List   `tfsdk:"relations"`
}

var ObjectDomainItemAttrTypes = map[string]attr.Type{
	"name":        types.StringType,
	"comment":     types.StringType,
	"properties":  types.MapType{ElemType: types.StringType},
	"status":      types.StringType,
	"parent":      types.StringType,
	"backing_tag": types.ObjectType{AttrTypes: BackingTagAttrTypes},
	"audit":       types.ObjectType{AttrTypes: AuditAttrTypes},
	"relations":   types.ListType{ElemType: types.ObjectType{AttrTypes: RelationAttrTypes}},
}

func (d *ObjectDomainsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_object_domains"
}

func (d *ObjectDomainsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	nested := domainComputedAttributes()
	nested["name"] = schema.StringAttribute{
		Computed:    true,
		Description: "The domain name.",
	}
	nested["relations"] = schema.ListNestedAttribute{
		Computed:    true,
		Description: "Every applicable relation of the object to this domain.",
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"relation": schema.StringAttribute{
					Computed:    true,
					Description: "One of 'direct', 'inherited' or 'via_subdomain'.",
				},
				"source": schema.SingleNestedAttribute{
					Computed:    true,
					Description: "The catalog or schema a membership was inherited from, or the subdomain that matched; null for a direct relation.",
					Attributes: map[string]schema.Attribute{
						"full_name": schema.StringAttribute{
							Computed:    true,
							Description: "The source's full name.",
						},
						"type": schema.StringAttribute{
							Computed:    true,
							Description: "The source type: 'catalog', 'schema' or 'domain'.",
						},
					},
				},
			},
		},
	}

	resp.Schema = schema.Schema{
		Description: "Lists the Gravitino domains whose scopes contain one leaf metadata object, with every applicable relation. " +
			"Requires Gravitino >= 2.0.0, which introduced domains.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"object_type": schema.StringAttribute{
				Required: true,
				Description: fmt.Sprintf("The leaf metadata object type. One of: %s. Catalogs and schemas are not supported for "+
					"object-to-domain lookup.", strings.Join(models.DomainMemberTypes, ", ")),
				Validators: []validator.String{
					stringvalidator.OneOf(models.DomainMemberTypes...),
				},
			},
			"object_full_name": schema.StringAttribute{
				Required: true,
				Description: "The full name of the leaf metadata object relative to the metalake, for example " +
					"'my_catalog.my_schema.my_table' for a TABLE. Do not prefix it with the metalake name.",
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

func (d *ObjectDomainsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config ObjectDomainsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := d.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_object_domains data source"); err != nil {
		resp.Diagnostics.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return
	}

	metalake := config.Metalake.ValueString()
	objectType := config.ObjectType.ValueString()
	objectFullName := config.ObjectFullName.ValueString()

	result, err := d.Client.ListDomainsForObject(ctx, metalake, objectType, objectFullName)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError(
				"Metadata object not found",
				fmt.Sprintf("Cannot list the domains of %s %q in metalake %q: the object does not exist.",
					objectType, objectFullName, metalake),
			)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("listing domains of", objectFullName, err)...)
		return
	}

	items := make([]attr.Value, 0, len(result.Domains))
	for _, domain := range result.Domains {
		relations := relationsToList(ctx, domain.Relations, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		props, d := types.MapValueFrom(ctx, types.StringType, domain.Properties)
		resp.Diagnostics.Append(d...)
		if resp.Diagnostics.HasError() {
			return
		}
		auditObj, d := models.AuditToObjectValue(ctx, domain.Audit)
		resp.Diagnostics.Append(d...)
		if resp.Diagnostics.HasError() {
			return
		}
		obj, objDiags := types.ObjectValueFrom(ctx, ObjectDomainItemAttrTypes, ObjectDomainItemModel{
			Name:       types.StringValue(domain.Name),
			Comment:    types.StringValue(domain.Comment),
			Properties: props,
			Status:     domainStatus(domain.Status),
			Parent:     domainParent(domain.Parent),
			BackingTag: backingTagValue(domain.BackingTag, &resp.Diagnostics),
			Audit:      auditObj,
			Relations:  relations,
		})
		resp.Diagnostics.Append(objDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		items = append(items, obj)
	}

	domains, listDiags := types.ListValue(types.ObjectType{AttrTypes: ObjectDomainItemAttrTypes}, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.Domains = domains

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}
