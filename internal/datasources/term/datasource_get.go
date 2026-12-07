package term

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &TermDataSource{}
var _ datasource.DataSourceWithConfigure = &TermDataSource{}

// TermDataSource reads one glossary term.
type TermDataSource struct {
	providerbase.DataSource
}

// TermDataSourceModel is the Terraform model of gravitino_term.
type TermDataSourceModel struct {
	Metalake      types.String `tfsdk:"metalake"`
	Name          types.String `tfsdk:"name"`
	Definition    types.String `tfsdk:"definition"`
	Synonyms      types.Set    `tfsdk:"synonyms"`
	Status        types.String `tfsdk:"status"`
	Domains       types.Set    `tfsdk:"domains"`
	Broader       types.Set    `tfsdk:"broader"`
	Related       types.Set    `tfsdk:"related"`
	Links         types.List   `tfsdk:"links"`
	SourceRef     types.String `tfsdk:"source_ref"`
	Properties    types.Map    `tfsdk:"properties"`
	Contains      types.Set    `tfsdk:"contains"`
	ReplacedBy    types.String `tfsdk:"replaced_by"`
	Narrower      types.Set    `tfsdk:"narrower"`
	Owner         types.Object `tfsdk:"owner"`
	Version       types.Int64  `tfsdk:"version"`
	RevisionToken types.String `tfsdk:"revision_token"`
	Audit         types.Object `tfsdk:"audit"`
}

// New returns the gravitino_term data source.
func New() datasource.DataSource {
	return &TermDataSource{}
}

func (d *TermDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_term"
}

func (d *TermDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Retrieves one glossary term by name. Requires Gravitino >= 2.0.0, which introduced the terms API.",
		Attributes: map[string]dsschema.Attribute{
			"metalake": dsschema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"name": dsschema.StringAttribute{
				Required:    true,
				Description: "The term name. A term name is one path segment and may contain dots.",
			},
			"definition":     computedString("The term definition, or null."),
			"synonyms":       computedStringSet("Alternative names of the term."),
			"status":         computedString("The term status: DRAFT, APPROVED or DEPRECATED."),
			"domains":        computedStringSet("The governing domains of the term."),
			"broader":        computedStringSet("Names of the broader (parent) terms."),
			"related":        computedStringSet("Names of related terms."),
			"links":          computedLinks("External links of the term."),
			"source_ref":     computedString("The source reference of the term, or null."),
			"properties":     computedStringMap("Key-value properties of the term."),
			"contains":       computedStringSet("The visible direct parts of the term; null when the server does not report it."),
			"replaced_by":    computedString("The designated successor of a deprecated term, or null."),
			"narrower":       computedStringSet("Names of the narrower (child) terms."),
			"owner":          computedOwner("The owner the server assigned on publication, or null."),
			"version":        computedInt64("The server-assigned term version."),
			"revision_token": computedString("The opaque revision token of the term, suitable for a conditional edit."),
			"audit":          computedAudit("Audit information for the term."),
		},
	}
}

func (d *TermDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config TermDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	result, err := d.Client.GetTerm(ctx, config.Metalake.ValueString(), config.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Glossary term not found",
				"No term with this name is visible in the metalake.")
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading term", config.Name.ValueString(), err)...)
		return
	}

	setTermDataSourceState(ctx, &config, &result.Term, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func setTermDataSourceState(ctx context.Context, model *TermDataSourceModel, t *models.Term, diags *diag.Diagnostics) {
	model.Name = types.StringValue(t.Name)
	model.Definition = stringOrNull(t.Definition)
	model.Synonyms = stringSetOrNull(t.Synonyms)
	model.Status = types.StringValue(t.Status)
	model.Domains = stringSetOrNull(t.Domains)
	model.Broader = stringSetOrNull(t.Broader)
	model.Related = stringSetOrNull(t.Related)
	model.Links = linksListOrNull(ctx, t.Links, diags)
	model.SourceRef = stringOrNull(t.SourceRef)
	model.Properties = propertiesMapOrNull(ctx, t.Properties, diags)
	model.Contains = stringSetOrNull(t.Contains)
	model.ReplacedBy = stringOrNull(t.ReplacedBy)
	model.Narrower = stringSetOrNull(t.Narrower)
	model.Owner = ownerObjectOrNull(ctx, t.Owner, diags)
	model.Version = types.Int64Value(t.Version)
	model.RevisionToken = types.StringValue(t.RevisionToken)

	audit, auditDiags := models.AuditToObjectValue(ctx, t.Audit)
	diags.Append(auditDiags...)
	if !auditDiags.HasError() {
		model.Audit = audit
	}
}
