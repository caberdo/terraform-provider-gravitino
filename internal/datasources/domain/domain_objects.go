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

var _ datasource.DataSource = &DomainObjectsDataSource{}
var _ datasource.DataSourceWithConfigure = &DomainObjectsDataSource{}

// DomainObjectsDataSource lists the metadata objects in one domain's scope,
// subdomains included.
type DomainObjectsDataSource struct {
	providerbase.DataSource
}

func NewDomainObjectsDataSource() datasource.DataSource {
	return &DomainObjectsDataSource{}
}

type DomainObjectsDataSourceModel struct {
	Metalake types.String `tfsdk:"metalake"`
	Domain   types.String `tfsdk:"domain"`
	Objects  types.List   `tfsdk:"objects"`
}

type DomainObjectItemModel struct {
	FullName  types.String `tfsdk:"full_name"`
	Type      types.String `tfsdk:"type"`
	Relations types.List   `tfsdk:"relations"`
}

var (
	RelationSourceAttrTypes = map[string]attr.Type{
		"full_name": types.StringType,
		"type":      types.StringType,
	}
	RelationAttrTypes = map[string]attr.Type{
		"relation": types.StringType,
		"source":   types.ObjectType{AttrTypes: RelationSourceAttrTypes},
	}
	DomainObjectItemAttrTypes = map[string]attr.Type{
		"full_name": types.StringType,
		"type":      types.StringType,
		"relations": types.ListType{ElemType: types.ObjectType{AttrTypes: RelationAttrTypes}},
	}
)

func (d *DomainObjectsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_domain_objects"
}

func (d *DomainObjectsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the metadata objects in a Gravitino domain's scope, including objects of its subdomains, " +
			"each with every applicable membership relation. Requires Gravitino >= 2.0.0, which introduced domains.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"domain": schema.StringAttribute{
				Required:    true,
				Description: "The domain whose members are listed. Selecting a domain also selects its subdomains.",
			},
			"objects": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The matching member objects.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"full_name": schema.StringAttribute{
							Computed:    true,
							Description: "The full name of the member object relative to the metalake.",
						},
						"type": schema.StringAttribute{
							Computed:    true,
							Description: "The member type: catalog, schema, table, view, fileset, topic, model or semantic_model.",
						},
						"relations": schema.ListNestedAttribute{
							Computed:    true,
							Description: "Every applicable membership relation relative to the queried domain.",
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
						},
					},
				},
			},
		},
	}
}

func (d *DomainObjectsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config DomainObjectsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := d.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_domain_objects data source"); err != nil {
		resp.Diagnostics.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return
	}

	metalake := config.Metalake.ValueString()
	domain := config.Domain.ValueString()

	result, err := d.Client.ListDomainMembers(ctx, metalake, domain)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError(
				"Domain not found",
				fmt.Sprintf("No domain %q exists in metalake %q; cannot list its members.", domain, metalake),
			)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("listing members of domain", domain, err)...)
		return
	}

	items := make([]attr.Value, 0, len(result.Members))
	for _, member := range result.Members {
		relations := relationsToList(ctx, member.Relations, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		obj, objDiags := types.ObjectValueFrom(ctx, DomainObjectItemAttrTypes, DomainObjectItemModel{
			FullName:  types.StringValue(member.Object.FullName),
			Type:      types.StringValue(member.Object.Type),
			Relations: relations,
		})
		resp.Diagnostics.Append(objDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		items = append(items, obj)
	}

	objects, listDiags := types.ListValue(types.ObjectType{AttrTypes: DomainObjectItemAttrTypes}, items)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.Objects = objects

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

// relationsToList converts the server's relations into the Terraform list the
// membership data sources expose.
func relationsToList(ctx context.Context, relations []models.DomainRelation, diags *diag.Diagnostics) types.List {
	elemType := types.ObjectType{AttrTypes: RelationAttrTypes}

	items := make([]attr.Value, 0, len(relations))
	for _, relation := range relations {
		var source attr.Value = types.ObjectNull(RelationSourceAttrTypes)
		if relation.Source != nil {
			obj, d := types.ObjectValue(RelationSourceAttrTypes, map[string]attr.Value{
				"full_name": types.StringValue(relation.Source.FullName),
				"type":      types.StringValue(relation.Source.Type),
			})
			diags.Append(d...)
			if diags.HasError() {
				return types.ListNull(elemType)
			}
			source = obj
		}

		obj, d := types.ObjectValue(RelationAttrTypes, map[string]attr.Value{
			"relation": types.StringValue(relation.Relation),
			"source":   source,
		})
		diags.Append(d...)
		if diags.HasError() {
			return types.ListNull(elemType)
		}
		items = append(items, obj)
	}

	list, d := types.ListValue(elemType, items)
	diags.Append(d...)
	return list
}
