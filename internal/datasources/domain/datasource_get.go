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

var _ datasource.DataSource = &DomainDataSource{}
var _ datasource.DataSourceWithConfigure = &DomainDataSource{}

// DomainDataSource reads a single domain by name.
type DomainDataSource struct {
	providerbase.DataSource
}

func NewDataSource() datasource.DataSource {
	return &DomainDataSource{}
}

type DomainDataSourceModel struct {
	Metalake   types.String `tfsdk:"metalake"`
	Name       types.String `tfsdk:"name"`
	Comment    types.String `tfsdk:"comment"`
	Properties types.Map    `tfsdk:"properties"`
	Status     types.String `tfsdk:"status"`
	Parent     types.String `tfsdk:"parent"`
	BackingTag types.Object `tfsdk:"backing_tag"`
	Audit      types.Object `tfsdk:"audit"`
}

var (
	AuditAttrTypes = models.AuditAttrTypes
	// BackingTagAttrTypes is the computed backing_tag object of the data
	// sources: it carries the tag name only, never the create-time flag.
	BackingTagAttrTypes = map[string]attr.Type{
		"name": types.StringType,
	}
)

func (d *DomainDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_domain"
}

func (d *DomainDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := domainComputedAttributes()
	attributes["metalake"] = schema.StringAttribute{
		Required:    true,
		Description: "The metalake name.",
	}
	attributes["name"] = schema.StringAttribute{
		Required:    true,
		Description: "The domain name.",
	}

	resp.Schema = schema.Schema{
		Description: "Reads a single Gravitino domain by name, including its parent, backing tag and audit information. " +
			"Requires Gravitino >= 2.0.0, which introduced domains.",
		Attributes: attributes,
	}
}

func (d *DomainDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config DomainDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := d.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_domain data source"); err != nil {
		resp.Diagnostics.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return
	}

	metalake := config.Metalake.ValueString()
	name := config.Name.ValueString()

	result, err := d.Client.GetDomain(ctx, metalake, name)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError(
				"Domain not found",
				fmt.Sprintf("No domain %q exists in metalake %q.", name, metalake),
			)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading domain", name, err)...)
		return
	}

	setStateFromDomain(ctx, &resp.Diagnostics, &result.Domain, &config)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

// domainComputedAttributes returns the computed domain attributes shared by the
// list and get data sources. metalake and name are added by each schema with the
// appropriate Required or Computed setting.
func domainComputedAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"comment": schema.StringAttribute{
			Computed:    true,
			Description: "The domain comment.",
		},
		"properties": schema.MapAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "The domain properties.",
		},
		"status": schema.StringAttribute{
			Computed:    true,
			Description: "The domain status: 'draft' or 'published'.",
		},
		"parent": schema.StringAttribute{
			Computed:    true,
			Description: "The name of the top-level parent domain, or null for a top-level domain.",
		},
		"backing_tag": schema.SingleNestedAttribute{
			Computed:    true,
			Description: "The tag that backs the domain, or null when the tag has been deleted.",
			Attributes: map[string]schema.Attribute{
				"name": schema.StringAttribute{
					Computed:    true,
					Description: "The backing tag name.",
				},
			},
		},
		"audit": schema.ObjectAttribute{
			Computed:       true,
			AttributeTypes: AuditAttrTypes,
			Description:    "Audit information for the domain.",
		},
	}
}

// setStateFromDomain copies a server snapshot into the data source model.
func setStateFromDomain(ctx context.Context, diags *diag.Diagnostics, domain *models.Domain, model *DomainDataSourceModel) {
	model.Name = types.StringValue(domain.Name)
	model.Comment = types.StringValue(domain.Comment)
	model.Status = domainStatus(domain.Status)
	model.Parent = domainParent(domain.Parent)
	model.BackingTag = backingTagValue(domain.BackingTag, diags)

	props, d := types.MapValueFrom(ctx, types.StringType, domain.Properties)
	diags.Append(d...)
	if diags.HasError() {
		return
	}
	model.Properties = props

	auditObj, d := models.AuditToObjectValue(ctx, domain.Audit)
	diags.Append(d...)
	if diags.HasError() {
		return
	}
	model.Audit = auditObj
}

// domainStatus normalises the server status to the lowercase enum value.
func domainStatus(status string) types.String {
	if status == "" {
		return types.StringNull()
	}
	return types.StringValue(status)
}

// domainParent renders the nullable parent as a Terraform string.
func domainParent(parent *string) types.String {
	if parent == nil || *parent == "" {
		return types.StringNull()
	}
	return types.StringValue(*parent)
}

// backingTagValue renders the nullable backingTag object as a Terraform object.
func backingTagValue(tag *models.DomainBackingTag, diags *diag.Diagnostics) types.Object {
	if tag == nil || tag.Name == "" {
		return types.ObjectNull(BackingTagAttrTypes)
	}
	obj, d := types.ObjectValue(BackingTagAttrTypes, map[string]attr.Value{
		"name": types.StringValue(tag.Name),
	})
	diags.Append(d...)
	return obj
}
