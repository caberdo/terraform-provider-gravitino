package term

import (
	"context"
	"fmt"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &TermResource{}
var _ resource.ResourceWithImportState = &TermResource{}
var _ resource.ResourceWithConfigure = &TermResource{}

// AuditAttrTypes is the shared audit object type.
var AuditAttrTypes = models.AuditAttrTypes

// TermResource manages one glossary term of a Gravitino 2.0.0 metalake.
type TermResource struct {
	providerbase.Resource
}

// New returns the gravitino_term resource.
func New() resource.Resource {
	return &TermResource{}
}

// TermResourceModel is the Terraform model of gravitino_term.
type TermResourceModel struct {
	ID                types.String `tfsdk:"id"`
	Metalake          types.String `tfsdk:"metalake"`
	Name              types.String `tfsdk:"name"`
	Definition        types.String `tfsdk:"definition"`
	Synonyms          types.Set    `tfsdk:"synonyms"`
	Status            types.String `tfsdk:"status"`
	Domains           types.Set    `tfsdk:"domains"`
	Broader           types.Set    `tfsdk:"broader"`
	Related           types.Set    `tfsdk:"related"`
	Links             types.List   `tfsdk:"links"`
	SourceRef         types.String `tfsdk:"source_ref"`
	Properties        types.Map    `tfsdk:"properties"`
	Publication       types.Object `tfsdk:"publication"`
	MatchedBy         types.List   `tfsdk:"matched_by"`
	Bindings          types.List   `tfsdk:"bindings"`
	BindingsTruncated types.Bool   `tfsdk:"bindings_truncated"`
	Contains          types.Set    `tfsdk:"contains"`
	ReplacedBy        types.String `tfsdk:"replaced_by"`
	Narrower          types.Set    `tfsdk:"narrower"`
	Owner             types.Object `tfsdk:"owner"`
	Version           types.Int64  `tfsdk:"version"`
	RevisionToken     types.String `tfsdk:"revision_token"`
	Audit             types.Object `tfsdk:"audit"`
}

func (r *TermResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_term"
}

func (r *TermResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a glossary term in a Gravitino metalake. Requires Gravitino >= 2.0.0, which " +
			"introduced the terms API; on an older server every operation fails with an explicit version diagnostic. " +
			"Updates are conditional: the provider sends the revision token from state as expectedRevision, so a " +
			"concurrent edit fails with a clear revision-conflict diagnostic instead of an opaque 409.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				Description: "Composite identifier in the format metalake.term_name. The term name is a single path " +
					"segment and may itself contain dots, so only the first dot separates the metalake from the name.",
				PlanModifiers: []planmodifier.String{
					models.CompoundID("metalake", "name"),
				},
			},
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name. Changing it forces a new term to be created, because Gravitino cannot move a term between metalakes.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required: true,
				Description: "The term name. A term name is one path segment and may contain dots. Renaming it " +
					"is applied in place through the API's rename update.",
			},
			"definition": schema.StringAttribute{
				Optional: true,
				Description: "The term definition. Omit or set it to null to clear an existing definition: the " +
					"provider then sends the explicit null the API requires. (The Terraform model always writes the " +
					"server value, so an existing definition shows up as drift when it is removed from the configuration.)",
			},
			"synonyms": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Alternative names for the term. The provider diffs the set into addSynonym/removeSynonym " +
					"updates; set it to [] to remove every synonym.",
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"status": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "The publication status: DRAFT, APPROVED or DEPRECATED. Omit it to let the server's " +
					"approval policy choose; a refresh then reports the assigned value. Changing it sends setStatus.",
				Validators: []validator.String{
					stringvalidator.OneOf(models.TermStatuses...),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"domains": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "The governing domain (at most one). An empty or omitted set selects the built-in General " +
					"domain; the provider diffs the set into addDomain/removeDomain updates. Set it to [] to move the " +
					"term back to General.",
				Validators: []validator.Set{
					setvalidator.SizeAtMost(1),
				},
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"broader": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Names of the broader (parent) terms. Diffed into addBroader/removeBroader updates; set it to [] to remove every parent.",
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"related": schema.SetAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Names of related terms. Diffed into addRelated/removeRelated updates; set it to [] to remove every relation.",
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"links": schema.ListNestedAttribute{
				Optional:    true,
				Computed:    true,
				Description: "External links of the term. The whole list is replaced through the API's updateLinks request; set it to [] to remove every link.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"label": schema.StringAttribute{
							Optional:    true,
							Description: "An optional human-readable label for the link.",
						},
						"url": schema.StringAttribute{
							Required:    true,
							Description: "An absolute HTTP or HTTPS URL.",
						},
					},
				},
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"source_ref": schema.StringAttribute{
				Optional: true,
				Description: "A reference to the source of the term. Omit or set it to null to clear an existing " +
					"source reference; the provider sends the explicit null the API requires.",
			},
			"properties": schema.MapAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Key-value properties of the term. Removing a key sends removeProperty; set the map to {} to remove every property.",
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"publication": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "Publication metadata returned by the write that created or changed the term. Requires Gravitino >= 2.0.0.",
				Attributes: map[string]schema.Attribute{
					"term_id": schema.StringAttribute{
						Computed:    true,
						Description: "The stable term identity, encoded as a decimal string.",
					},
					"revision_id": schema.Int64Attribute{
						Computed:    true,
						Description: "The business revision of the returned snapshot.",
					},
					"state": schema.StringAttribute{
						Computed:    true,
						Description: "The publication state: PUBLISHED, DRAFT, SUBMITTED, REJECTED or SUPERSEDED.",
					},
					"published_revision_id": schema.Int64Attribute{
						Computed:    true,
						Description: "The current published revision, or null before the first publication.",
					},
					"candidate_revision_id": schema.Int64Attribute{
						Computed:    true,
						Description: "The current candidate revision, or null when none is visible.",
					},
				},
			},
			"matched_by": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The words that matched a detailed lookup. The term GET endpoint does not return it, so it stays null for this resource; use the gravitino_terms data source with match filters. Requires Gravitino >= 2.0.0.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"word": schema.StringAttribute{
							Computed:    true,
							Description: "The matched word, with its request spelling.",
						},
						"field": schema.StringAttribute{
							Computed:    true,
							Description: "The field that matched: NAME or SYNONYM.",
						},
					},
				},
			},
			"bindings": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The metadata-object and metric bindings visible for the term, read from GET /metalakes/{metalake}/terms/{term}/objects. Requires Gravitino >= 2.0.0.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"kind": schema.StringAttribute{
							Computed:    true,
							Description: "The binding kind: implemented_by or used_by.",
						},
						"object_type": schema.StringAttribute{
							Computed:    true,
							Description: "The bound metadata object type (catalog, schema, table, view, column, fileset, topic, model or semantic_model).",
						},
						"object_full_name": schema.StringAttribute{
							Computed:    true,
							Description: "The fully qualified name of the bound object, or of the semantic model that contains the metric.",
						},
						"metric": schema.StringAttribute{
							Computed:    true,
							Description: "The metric name when the binding is a semantic-model metric; null otherwise.",
						},
					},
				},
			},
			"bindings_truncated": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether another visible binding exists beyond the returned ones. Null when the server does not report it.",
			},
			"contains": schema.SetAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "The visible direct parts of the term. Returned by Gravitino branch builds; null when the server does not report it. Requires Gravitino >= 2.0.0.",
			},
			"replaced_by": schema.StringAttribute{
				Computed:    true,
				Description: "The designated successor of a deprecated term, or null when none is assigned. Returned by Gravitino branch builds. Requires Gravitino >= 2.0.0.",
			},
			"narrower": schema.SetAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Names of the narrower (child) terms derived from visible children. Requires Gravitino >= 2.0.0.",
			},
			"owner": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "The owner the server assigned on publication (user or group), or null when ownership is unset. Requires Gravitino >= 2.0.0.",
				Attributes: map[string]schema.Attribute{
					"name": schema.StringAttribute{
						Computed:    true,
						Description: "The owner name.",
					},
					"type": schema.StringAttribute{
						Computed:    true,
						Description: "The owner type: user or group.",
					},
				},
			},
			"version": schema.Int64Attribute{
				Computed:    true,
				Description: "The server-assigned term version.",
			},
			"revision_token": schema.StringAttribute{
				Computed: true,
				Description: "The opaque revision token of the last read. The provider copies it into expectedRevision " +
					"on the next update, which is how concurrent edits are detected. Requires Gravitino >= 2.0.0.",
			},
			"audit": schema.ObjectAttribute{
				Computed:       true,
				AttributeTypes: AuditAttrTypes,
				Description:    "Audit information for the term.",
			},
		},
	}
}

// checkServerVersion rejects a server that predates Gravitino 2.0.0, which
// introduced the terms API. An unknown version stays permissive, matching
// client.AtLeast.
func (r *TermResource) checkServerVersion(diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_term resource"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

func (r *TermResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan TermResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := plan.Metalake.ValueString()
	name := plan.Name.ValueString()
	tflog.Debug(ctx, "Creating glossary term", map[string]interface{}{"metalake": metalake, "name": name})

	createReq := &models.TermCreateRequest{
		Name:       name,
		Definition: termStringPointer(plan.Definition),
		Synonyms:   knownSetStrings(plan.Synonyms),
		Status:     knownString(plan.Status),
		Domains:    knownSetStrings(plan.Domains),
		Broader:    knownSetStrings(plan.Broader),
		Related:    knownSetStrings(plan.Related),
		Links:      termLinksFromTF(ctx, plan.Links, &resp.Diagnostics),
		SourceRef:  termStringPointer(plan.SourceRef),
		Properties: tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics),
	}
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.Client.CreateTerm(ctx, metalake, createReq)
	if err != nil {
		r.appendCreateError(&resp.Diagnostics, name, err)
		return
	}

	r.readTermToState(ctx, &result.Term, &plan, false, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	r.fillBindings(ctx, metalake, result.Term.Name, &plan, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Created glossary term", map[string]interface{}{"metalake": metalake, "name": result.Term.Name})
}

func (r *TermResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state TermResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := state.Metalake.ValueString()
	name := state.Name.ValueString()
	tflog.Debug(ctx, "Reading glossary term", map[string]interface{}{"metalake": metalake, "name": name})

	result, err := r.Client.GetTerm(ctx, metalake, name)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading term", name, err)...)
		return
	}

	r.readTermToState(ctx, &result.Term, &state, true, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	r.fillBindings(ctx, metalake, result.Term.Name, &state, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)

	tflog.Debug(ctx, "Read glossary term", map[string]interface{}{"metalake": metalake, "name": result.Term.Name})
}

func (r *TermResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state TermResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := state.Metalake.ValueString()
	currentName := state.Name.ValueString()
	tflog.Debug(ctx, "Updating glossary term", map[string]interface{}{"metalake": metalake, "name": currentName})

	updates := termUpdates(ctx, plan, state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if len(updates) == 0 {
		// Nothing to write: refresh the term so every computed attribute is
		// known, then keep the planned input values.
		result, err := r.Client.GetTerm(ctx, metalake, currentName)
		if err != nil {
			if client.IsNotFoundError(err) {
				resp.State.RemoveResource(ctx)
				return
			}
			resp.Diagnostics.Append(client.NewResourceError("reading term after a no-op update", currentName, err)...)
			return
		}
		r.readTermToState(ctx, &result.Term, &plan, false, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		r.fillBindings(ctx, metalake, result.Term.Name, &plan, &resp.Diagnostics)
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
		return
	}

	updateReq := &models.TermUpdatesRequest{Updates: updates}
	if !state.RevisionToken.IsNull() && !state.RevisionToken.IsUnknown() && state.RevisionToken.ValueString() != "" {
		updateReq.ExpectedRevision = state.RevisionToken.ValueString()
	} else {
		tflog.Warn(ctx, "Sending an unconditional glossary term update because no revision token is in state", map[string]interface{}{
			"metalake": metalake,
			"name":     currentName,
		})
	}

	result, err := r.Client.UpdateTerm(ctx, metalake, currentName, updateReq)
	if err != nil {
		r.appendUpdateError(&resp.Diagnostics, currentName, err)
		return
	}

	r.readTermToState(ctx, &result.Term, &plan, false, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	r.fillBindings(ctx, metalake, result.Term.Name, &plan, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Updated glossary term", map[string]interface{}{"metalake": metalake, "name": result.Term.Name})
}

func (r *TermResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state TermResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := state.Metalake.ValueString()
	name := state.Name.ValueString()
	tflog.Debug(ctx, "Deleting glossary term", map[string]interface{}{"metalake": metalake, "name": name})

	result, err := r.Client.DeleteTerm(ctx, metalake, name)
	if err != nil {
		if client.IsNotFoundError(err) {
			tflog.Debug(ctx, "Glossary term already deleted", map[string]interface{}{"metalake": metalake, "name": name})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting term", name, err)...)
		return
	}

	if !result.Dropped {
		// The API reports dropped=false for an absent or hidden term; the
		// desired state (no managed term) is already reached.
		tflog.Warn(ctx, "Gravitino reported the glossary term as not dropped", map[string]interface{}{"metalake": metalake, "name": name})
	}

	tflog.Debug(ctx, "Deleted glossary term", map[string]interface{}{"metalake": metalake, "name": name})
}

// ImportState accepts metalake.term_name. The term name is a single path
// segment and may contain dots, so the identifier splits on the first dot only;
// metalake.session.events imports the term "session.events".
func (r *TermResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportID(req, resp, 2, "metalake.term_name (the term name may contain dots)")
	if !ok {
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// appendCreateError turns a create conflict into an actionable diagnostic.
func (r *TermResource) appendCreateError(diags *diag.Diagnostics, name string, err error) {
	if client.IsConflictError(err) {
		diags.AddError(
			"Glossary term already exists",
			fmt.Sprintf("Gravitino refused to create term %q with HTTP 409: a term with that name or source reference already exists, "+
				"or the metalake is not in use. Import the existing term or choose another name. Server message: %s", name, err.Error()),
		)
		return
	}
	diags.Append(client.NewResourceError("creating term", name, err)...)
}

// appendUpdateError turns a stale expectedRevision into an actionable
// diagnostic. Without this mapping the user would see only the server's opaque
// 409, which does not say that a refresh resolves it.
func (r *TermResource) appendUpdateError(diags *diag.Diagnostics, name string, err error) {
	if client.IsConflictError(err) {
		diags.AddError(
			"Glossary term revision conflict",
			fmt.Sprintf("Gravitino rejected the update of term %q with HTTP 409 because the term changed after it was last read "+
				"(the provider sends the revision token from state as expectedRevision). Another client edited the term, or the "+
				"state is stale. Run `terraform apply -refresh=true` and apply the change again. Server message: %s", name, err.Error()),
		)
		return
	}
	diags.Append(client.NewResourceError("updating term", name, err)...)
}

// termUpdates diffs the plan against the state and builds the ordered list of
// API updates. Unknown values are handled by the caller before this runs.
func termUpdates(ctx context.Context, plan, state TermResourceModel, diags *diag.Diagnostics) []interface{} {
	updates := make([]interface{}, 0, 8)

	if !plan.Name.Equal(state.Name) {
		updates = append(updates, models.NewRenameTermRequest(plan.Name.ValueString()))
	}
	if !plan.Definition.Equal(state.Definition) {
		updates = append(updates, models.NewUpdateTermDefinitionRequest(termStringPointer(plan.Definition)))
	}
	if !plan.Status.Equal(state.Status) && !plan.Status.IsUnknown() {
		updates = append(updates, models.NewSetTermStatusRequest(plan.Status.ValueString()))
	}
	for _, synonym := range setAdditions(plan.Synonyms, state.Synonyms) {
		updates = append(updates, models.NewAddTermSynonymRequest(synonym))
	}
	for _, synonym := range setRemovals(plan.Synonyms, state.Synonyms) {
		updates = append(updates, models.NewRemoveTermSynonymRequest(synonym))
	}
	for _, domain := range setAdditions(plan.Domains, state.Domains) {
		updates = append(updates, models.NewAddTermDomainRequest(domain))
	}
	for _, domain := range setRemovals(plan.Domains, state.Domains) {
		updates = append(updates, models.NewRemoveTermDomainRequest(domain))
	}
	for _, broader := range setAdditions(plan.Broader, state.Broader) {
		updates = append(updates, models.NewAddTermBroaderRequest(broader))
	}
	for _, broader := range setRemovals(plan.Broader, state.Broader) {
		updates = append(updates, models.NewRemoveTermBroaderRequest(broader))
	}
	for _, related := range setAdditions(plan.Related, state.Related) {
		updates = append(updates, models.NewAddTermRelatedRequest(related))
	}
	for _, related := range setRemovals(plan.Related, state.Related) {
		updates = append(updates, models.NewRemoveTermRelatedRequest(related))
	}
	if !plan.Links.IsUnknown() && !plan.Links.Equal(state.Links) {
		updates = append(updates, models.NewUpdateTermLinksRequest(termLinksFromTF(ctx, plan.Links, diags)))
	}
	if !plan.SourceRef.Equal(state.SourceRef) {
		updates = append(updates, models.NewSetTermSourceRefRequest(termStringPointer(plan.SourceRef)))
	}
	if !plan.Properties.IsUnknown() {
		updates = append(updates, termPropertyUpdates(ctx, state.Properties, plan.Properties, diags)...)
	}

	return updates
}

// termPropertyUpdates diffs two property maps into setProperty/removeProperty
// updates.
func termPropertyUpdates(ctx context.Context, oldValue, newValue types.Map, diags *diag.Diagnostics) []interface{} {
	oldProps := tfutil.StringMap(ctx, oldValue, diags)
	newProps := tfutil.StringMap(ctx, newValue, diags)
	if diags.HasError() {
		return nil
	}

	updates := make([]interface{}, 0, len(oldProps)+len(newProps))
	for key := range oldProps {
		if _, exists := newProps[key]; !exists {
			updates = append(updates, models.NewRemoveTermPropertyRequest(key))
		}
	}
	for key, value := range newProps {
		if old, exists := oldProps[key]; !exists || old != value {
			updates = append(updates, models.NewSetTermPropertyRequest(key, value))
		}
	}
	return updates
}

// readTermToState writes every term attribute. refresh is true on a Read (the
// server is authoritative) and false on Create/Update, where a known planned
// value is kept so a server normalisation cannot produce an inconsistent apply.
// Computed attributes are always taken from the response.
func (r *TermResource) readTermToState(ctx context.Context, t *models.Term, model *TermResourceModel, refresh bool, diags *diag.Diagnostics) {
	model.Name = types.StringValue(t.Name)
	model.ID = types.StringValue(model.Metalake.ValueString() + "." + t.Name)
	model.Definition = readTermString(t.Definition, model.Definition, refresh)
	model.Synonyms = readTermSet(t.Synonyms, model.Synonyms, refresh)
	// The status is server-owned: an approval policy can publish, submit or
	// reject a status the plan asked for, so the response always wins.
	model.Status = types.StringValue(t.Status)
	model.Domains = readTermSet(t.Domains, model.Domains, refresh)
	model.Broader = readTermSet(t.Broader, model.Broader, refresh)
	model.Related = readTermSet(t.Related, model.Related, refresh)
	model.Links = readTermLinks(ctx, t.Links, model.Links, refresh, diags)
	model.SourceRef = readTermString(t.SourceRef, model.SourceRef, refresh)
	model.Properties = readTermProperties(ctx, t.Properties, model.Properties, refresh, diags)
	model.Contains = readTermSet(t.Contains, model.Contains, refresh)
	model.ReplacedBy = readTermString(t.ReplacedBy, model.ReplacedBy, refresh)
	model.Narrower = readTermSet(t.Narrower, model.Narrower, refresh)
	model.Version = types.Int64Value(t.Version)
	model.RevisionToken = types.StringValue(t.RevisionToken)

	model.Publication = termPublicationObject(ctx, t.Publication, diags)
	model.MatchedBy = termMatchesList(ctx, t.MatchedBy, diags)
	model.Owner = termOwnerObject(ctx, t.Owner, diags)
	if t.BindingsTruncated != nil {
		model.BindingsTruncated = types.BoolValue(*t.BindingsTruncated)
	} else {
		model.BindingsTruncated = types.BoolNull()
	}

	audit, auditDiags := models.AuditToObjectValue(ctx, t.Audit)
	diags.Append(auditDiags...)
	if !auditDiags.HasError() {
		model.Audit = audit
	}
}

// fillBindings reads the object and metric bindings of a term. Bindings are a
// readable diagnostic surface, not an input, so a failure is logged and the
// previous value is kept instead of failing the whole apply.
func (r *TermResource) fillBindings(ctx context.Context, metalake, name string, model *TermResourceModel, diags *diag.Diagnostics) {
	result, err := r.Client.ListTermBindings(ctx, metalake, name, "", nil, "")
	if err != nil {
		tflog.Warn(ctx, "Could not read glossary term bindings", map[string]interface{}{
			"metalake": metalake,
			"name":     name,
			"error":    err.Error(),
		})
		if model.Bindings.IsUnknown() || model.Bindings.IsNull() {
			model.Bindings = types.ListNull(types.ObjectType{AttrTypes: models.TermBindingAttrTypes})
		}
		return
	}

	model.Bindings = termBindingsList(ctx, result.Bindings, diags)
}

// readTermString keeps a known planned value on a write and uses the server
// value on a refresh. A nil API value is null.
func readTermString(value *string, planned types.String, refresh bool) types.String {
	if !refresh && !planned.IsUnknown() {
		return planned
	}
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(*value)
}

// readTermSet keeps a known planned set on a write and maps the server list on
// a refresh. An empty server list becomes null unless the planned value was an
// explicitly configured empty set.
func readTermSet(values []string, planned types.Set, refresh bool) types.Set {
	if !refresh && !planned.IsUnknown() {
		return planned
	}
	if len(values) == 0 {
		if !planned.IsNull() && !planned.IsUnknown() {
			return types.SetValueMust(types.StringType, nil)
		}
		return types.SetNull(types.StringType)
	}
	return types.SetValueMust(types.StringType, stringValues(values))
}

func readTermProperties(ctx context.Context, values map[string]string, planned types.Map, refresh bool, diags *diag.Diagnostics) types.Map {
	if !refresh && !planned.IsUnknown() {
		return planned
	}
	if len(values) == 0 {
		if !planned.IsNull() && !planned.IsUnknown() {
			return types.MapValueMust(types.StringType, map[string]attr.Value{})
		}
		return types.MapNull(types.StringType)
	}
	result, d := types.MapValueFrom(ctx, types.StringType, values)
	diags.Append(d...)
	return result
}

func readTermLinks(ctx context.Context, links []models.TermLink, planned types.List, refresh bool, diags *diag.Diagnostics) types.List {
	if !refresh && !planned.IsUnknown() {
		return planned
	}
	if len(links) == 0 {
		if !planned.IsNull() && !planned.IsUnknown() {
			return types.ListValueMust(types.ObjectType{AttrTypes: models.TermLinkAttrTypes}, nil)
		}
		return types.ListNull(types.ObjectType{AttrTypes: models.TermLinkAttrTypes})
	}

	result, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: models.TermLinkAttrTypes}, termLinksTFSDK(links))
	diags.Append(d...)
	return result
}

func termLinksTFSDK(links []models.TermLink) []models.TermLinkTFSDK {
	result := make([]models.TermLinkTFSDK, 0, len(links))
	for _, link := range links {
		label := types.StringNull()
		if link.Label != nil {
			label = types.StringValue(*link.Label)
		}
		result = append(result, models.TermLinkTFSDK{Label: label, URL: types.StringValue(link.URL)})
	}
	return result
}

func termLinksFromTF(ctx context.Context, links types.List, diags *diag.Diagnostics) []models.TermLink {
	if links.IsNull() || links.IsUnknown() {
		return nil
	}

	var entries []models.TermLinkTFSDK
	diags.Append(links.ElementsAs(ctx, &entries, false)...)
	if diags.HasError() {
		return nil
	}

	result := make([]models.TermLink, 0, len(entries))
	for _, entry := range entries {
		link := models.TermLink{URL: entry.URL.ValueString()}
		if !entry.Label.IsNull() && !entry.Label.IsUnknown() {
			label := entry.Label.ValueString()
			link.Label = &label
		}
		result = append(result, link)
	}
	return result
}

func termPublicationObject(ctx context.Context, publication *models.TermPublication, diags *diag.Diagnostics) types.Object {
	if publication == nil {
		return types.ObjectNull(models.TermPublicationAttrTypes)
	}

	model := models.TermPublicationTFSDK{
		TermID:              types.StringValue(publication.TermID),
		RevisionID:          types.Int64Value(publication.RevisionID),
		State:               types.StringValue(publication.State),
		PublishedRevisionID: optionalInt64(publication.PublishedRevisionID),
		CandidateRevisionID: optionalInt64(publication.CandidateRevisionID),
	}
	result, d := types.ObjectValueFrom(ctx, models.TermPublicationAttrTypes, model)
	diags.Append(d...)
	return result
}

func termOwnerObject(ctx context.Context, owner *models.TermOwner, diags *diag.Diagnostics) types.Object {
	if owner == nil {
		return types.ObjectNull(models.TermOwnerAttrTypes)
	}

	result, d := types.ObjectValueFrom(ctx, models.TermOwnerAttrTypes, models.TermOwnerTFSDK{
		Name: types.StringValue(owner.Name),
		Type: types.StringValue(owner.Type),
	})
	diags.Append(d...)
	return result
}

func termMatchesList(ctx context.Context, matches []models.TermMatch, diags *diag.Diagnostics) types.List {
	if len(matches) == 0 {
		return types.ListNull(types.ObjectType{AttrTypes: models.TermMatchAttrTypes})
	}

	entries := make([]models.TermMatchTFSDK, 0, len(matches))
	for _, match := range matches {
		entries = append(entries, models.TermMatchTFSDK{
			Word:  types.StringValue(match.Word),
			Field: types.StringValue(match.Field),
		})
	}
	result, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: models.TermMatchAttrTypes}, entries)
	diags.Append(d...)
	return result
}

func termBindingsList(ctx context.Context, bindings []models.TermBinding, diags *diag.Diagnostics) types.List {
	if len(bindings) == 0 {
		return types.ListValueMust(types.ObjectType{AttrTypes: models.TermBindingAttrTypes}, nil)
	}

	entries := make([]models.TermBindingTFSDK, 0, len(bindings))
	for _, binding := range bindings {
		metric := types.StringNull()
		if binding.Metric != "" {
			metric = types.StringValue(binding.Metric)
		}
		entries = append(entries, models.TermBindingTFSDK{
			Kind:           types.StringValue(binding.Kind),
			ObjectType:     types.StringValue(binding.Object.Type),
			ObjectFullName: types.StringValue(binding.Object.FullName),
			Metric:         metric,
		})
	}
	result, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: models.TermBindingAttrTypes}, entries)
	diags.Append(d...)
	return result
}

func optionalInt64(value *int64) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}
	return types.Int64Value(*value)
}

func termStringPointer(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := value.ValueString()
	return &result
}

func knownString(value types.String) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
}

func knownSetStrings(value types.Set) []string {
	return tfutil.SetToStrings(value)
}

func stringValues(values []string) []attr.Value {
	result := make([]attr.Value, 0, len(values))
	for _, value := range values {
		result = append(result, types.StringValue(value))
	}
	return result
}

// setAdditions returns the values of planned that are not in prior.
func setAdditions(planned, prior types.Set) []string {
	if planned.IsNull() || planned.IsUnknown() || prior.IsUnknown() {
		return nil
	}
	return difference(tfutil.SetToStrings(planned), tfutil.SetToStrings(prior))
}

// setRemovals returns the values of prior that are not in planned.
func setRemovals(planned, prior types.Set) []string {
	if planned.IsNull() || planned.IsUnknown() || prior.IsUnknown() {
		return nil
	}
	return difference(tfutil.SetToStrings(prior), tfutil.SetToStrings(planned))
}

func difference(values, other []string) []string {
	seen := make(map[string]struct{}, len(other))
	for _, value := range other {
		seen[value] = struct{}{}
	}

	var result []string
	for _, value := range values {
		if _, ok := seen[value]; !ok {
			result = append(result, value)
		}
	}
	return result
}
