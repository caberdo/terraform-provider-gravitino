package term

import (
	"context"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &TermRevisionDataSource{}
var _ datasource.DataSourceWithConfigure = &TermRevisionDataSource{}

// TermRevisionDataSource reads one saved revision of a glossary term, or the
// newest visible revision when none is requested.
type TermRevisionDataSource struct {
	providerbase.DataSource
}

// TermRevisionDataSourceModel is the Terraform model of
// gravitino_term_revision.
type TermRevisionDataSourceModel struct {
	Metalake      types.String `tfsdk:"metalake"`
	Term          types.String `tfsdk:"term"`
	Revision      types.Int64  `tfsdk:"revision"`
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
	Publication   types.Object `tfsdk:"publication"`
}

// NewRevisionDataSource returns the gravitino_term_revision data source.
func NewRevisionDataSource() datasource.DataSource {
	return &TermRevisionDataSource{}
}

func (d *TermRevisionDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_term_revision"
}

func (d *TermRevisionDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Description: "Reads one saved business revision of a glossary term, including its publication state. " +
			"Omit revision to read the newest visible revision. Requires Gravitino >= 2.0.0, which introduced " +
			"the terms API.",
		Attributes: map[string]dsschema.Attribute{
			"metalake": dsschema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"term": dsschema.StringAttribute{
				Required:    true,
				Description: "The term name. A term name is one path segment and may contain dots.",
			},
			"revision": dsschema.Int64Attribute{
				Optional:    true,
				Description: "The positive business revision ID to read. Omit it to read the newest visible revision.",
				Validators: []validator.Int64{
					int64validator.AtLeast(1),
				},
			},
			"definition":     computedString("The saved term definition, or null."),
			"synonyms":       computedStringSet("The saved alternative names of the term."),
			"status":         computedString("The saved term status: DRAFT, APPROVED or DEPRECATED."),
			"domains":        computedStringSet("The saved governing domains of the term."),
			"broader":        computedStringSet("The saved names of the broader (parent) terms."),
			"related":        computedStringSet("The saved names of related terms."),
			"links":          computedLinks("The saved external links of the term."),
			"source_ref":     computedString("The saved source reference of the term, or null."),
			"properties":     computedStringMap("The saved key-value properties of the term."),
			"contains":       computedStringSet("The saved visible direct parts of the term; null when the server does not report it."),
			"replaced_by":    computedString("The saved designated successor of a deprecated term, or null."),
			"narrower":       computedStringSet("The saved names of the narrower (child) terms."),
			"owner":          computedOwner("The current owner of the term. Ownership is outside the revision snapshot, so this is the live value."),
			"version":        computedInt64("The server-assigned term version of the snapshot."),
			"revision_token": computedString("The opaque revision token of the snapshot."),
			"audit":          computedAudit("Audit information for the term."),
			"publication":    computedPublication("The publication metadata of the revision."),
		},
	}
}

func (d *TermRevisionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config TermRevisionDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !checkServerVersion(d.Client, &resp.Diagnostics) {
		return
	}

	metalake := config.Metalake.ValueString()
	name := config.Term.ValueString()

	revision := config.Revision.ValueInt64()
	if config.Revision.IsNull() || config.Revision.IsUnknown() {
		revisions, err := d.Client.ListTermRevisions(ctx, metalake, name)
		if err != nil {
			if client.IsNotFoundError(err) {
				resp.Diagnostics.AddError("Glossary term not found",
					"No term with this name is visible in the metalake.")
				return
			}
			resp.Diagnostics.Append(client.NewResourceError("listing term revisions", name, err)...)
			return
		}
		if len(revisions.Revisions) == 0 {
			resp.Diagnostics.AddError("No visible glossary term revisions",
				"The term has no visible business revision for the current caller.")
			return
		}
		revision = revisions.Revisions[0]
	}

	result, err := d.Client.GetTermRevision(ctx, metalake, name, revision)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError("Glossary term revision not found",
				"The revision is missing or hidden from the current caller.")
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading term revision", name, err)...)
		return
	}

	config.Revision = types.Int64Value(revision)
	setTermRevisionState(ctx, &config, &result.Term, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

func setTermRevisionState(ctx context.Context, model *TermRevisionDataSourceModel, t *models.Term, diags *diag.Diagnostics) {
	model.Term = types.StringValue(t.Name)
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

	model.Publication = publicationObjectOrNull(ctx, t.Publication, diags)
}

func publicationObjectOrNull(ctx context.Context, publication *models.TermPublication, diags *diag.Diagnostics) types.Object {
	if publication == nil {
		return types.ObjectNull(models.TermPublicationAttrTypes)
	}

	model := models.TermPublicationTFSDK{
		TermID:     types.StringValue(publication.TermID),
		RevisionID: types.Int64Value(publication.RevisionID),
		State:      types.StringValue(publication.State),
	}
	if publication.PublishedRevisionID != nil {
		model.PublishedRevisionID = types.Int64Value(*publication.PublishedRevisionID)
	} else {
		model.PublishedRevisionID = types.Int64Null()
	}
	if publication.CandidateRevisionID != nil {
		model.CandidateRevisionID = types.Int64Value(*publication.CandidateRevisionID)
	} else {
		model.CandidateRevisionID = types.Int64Null()
	}

	result, d := types.ObjectValueFrom(ctx, models.TermPublicationAttrTypes, model)
	diags.Append(d...)
	return result
}
