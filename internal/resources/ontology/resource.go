package ontology

import (
	"context"
	"fmt"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &OntologyResource{}
var _ resource.ResourceWithImportState = &OntologyResource{}
var _ resource.ResourceWithConfigure = &OntologyResource{}

// OntologyResource manages a Gravitino ontology and its definition.
type OntologyResource struct {
	providerbase.Resource
}

// New returns the gravitino_ontology resource.
func New() resource.Resource {
	return &OntologyResource{}
}

// OntologyResourceModel is the Terraform model of gravitino_ontology. Definition
// stays a types.Object so the nested concepts travel with the plan, and
// OssieDocument carries the standalone Ossie document an import was built from.
type OntologyResourceModel struct {
	ID            types.String `tfsdk:"id"`
	Metalake      types.String `tfsdk:"metalake"`
	Name          types.String `tfsdk:"name"`
	Comment       types.String `tfsdk:"comment"`
	Properties    types.Map    `tfsdk:"properties"`
	Definition    types.Object `tfsdk:"definition"`
	OssieDocument types.String `tfsdk:"ossie_document"`
	OssieFormat   types.String `tfsdk:"ossie_format"`
	Audit         types.Object `tfsdk:"audit"`
}

func (r *OntologyResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_ontology"
}

func (r *OntologyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Gravitino ontology. Requires Gravitino >= 2.0.0, which introduced " +
			"the ontologies API. An ontology can be created from a native definition or imported from a " +
			"standalone Apache Ossie document; every operation is rejected on an older server with an " +
			"explicit diagnostic.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Compound identifier in the format `metalake.ontology`.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					models.CompoundID("metalake", "name"),
				},
			},
			"metalake": schema.StringAttribute{
				Description: "The metalake name. Changing this forces a new ontology to be created, because " +
					"ontologies cannot be moved between metalakes.",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The ontology name, at most 128 characters. Gravitino renames ontologies in place " +
					"through the `rename` update.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 128),
				},
			},
			"comment": schema.StringAttribute{
				Description: "A comment or description for the ontology. Set it to an empty string to clear an " +
					"existing comment; omitting the attribute leaves the server value untouched. Updated in place " +
					"through the API's `updateComment` request.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"properties": schema.MapAttribute{
				Description: "A map of key-value properties for the ontology. Removing a key removes it on the " +
					"server; only the keys managed by this resource are written to state.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"definition": schema.SingleNestedAttribute{
				Description: "The native ontology definition: `ai_context`, `prefixes`, `requires`, `annotations` " +
					"and the `ontology` concepts. Required unless `ossie_document` imports the ontology instead. " +
					"Every nested collection must be omitted rather than set to an empty value.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: ontologyDefinitionAttributes(),
			},
			"ossie_document": schema.StringAttribute{
				Description: "A standalone Apache Ossie ontology document, in `ossie_format`, used to create the " +
					"ontology through `POST /metalakes/{metalake}/ontologies/ossie`. The document is sent verbatim " +
					"and never re-encoded. Mutually exclusive with `definition`; changing it replaces the ontology. " +
					"The document must describe the ontology named by `name`.",
				Optional: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"ossie_format": schema.StringAttribute{
				Description: "The format of `ossie_document`: `yaml` or `json`. Defaults to `yaml`. Changing it " +
					"replaces the ontology.",
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(models.OssieFormatYAML),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(models.OssieFormats...),
				},
			},
			"audit": schema.ObjectAttribute{
				Description:    "Audit information for the ontology.",
				Computed:       true,
				AttributeTypes: models.AuditAttrTypes,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

// ontologyDefinitionAttributes builds the nested `definition` block.
func ontologyDefinitionAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"ai_context": schema.StringAttribute{
			Description: "Context for AI consumers of the ontology, as a JSON value: a JSON string " +
				"(`jsonencode(\"text\")`) or a JSON object (`jsonencode({ ... })`). Inconsequential differences in " +
				"whitespace and member order are ignored.",
			Optional:   true,
			CustomType: jsontypes.NormalizedType{},
		},
		"prefixes": schema.MapAttribute{
			Description: "Maps namespace prefixes to the IRIs they abbreviate.",
			Optional:    true,
			ElementType: types.StringType,
			Validators: []validator.Map{
				mapvalidator.SizeAtLeast(1),
			},
		},
		"requires": schema.ListAttribute{
			Description: "Expressions that constrain the population of the ontology.",
			Optional:    true,
			ElementType: types.StringType,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
		},
		"annotations": schema.MapAttribute{
			Description: "Free-form annotations keyed by name. Each value is a JSON value as JSON text, for " +
				"example `jsonencode(\"owner\")` or `jsonencode({ key = \"value\" })`.",
			Optional:    true,
			ElementType: jsontypes.NormalizedType{},
			Validators: []validator.Map{
				mapvalidator.SizeAtLeast(1),
			},
		},
		"ontology": schema.ListNestedAttribute{
			Description: "The concepts of the ontology. The API requires at least one concept.",
			Required:    true,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
			NestedObject: schema.NestedAttributeObject{
				Attributes: ontologyConceptAttributes(),
			},
		},
	}
}

// ontologyConceptAttributes builds one concept of the `ontology` list.
func ontologyConceptAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"concept": schema.StringAttribute{
			Description: "The unique concept name.",
			Required:    true,
			Validators: []validator.String{
				stringvalidator.LengthAtLeast(1),
			},
		},
		"type": schema.StringAttribute{
			Description: "The concept type: `EntityType` or `ValueType`.",
			Required:    true,
			Validators: []validator.String{
				stringvalidator.OneOf(models.OntologyConceptTypes...),
			},
		},
		"description": schema.StringAttribute{
			Description: "A human-readable description of the concept.",
			Optional:    true,
		},
		"extends": schema.ListAttribute{
			Description: "Concepts this concept extends.",
			Optional:    true,
			ElementType: types.StringType,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
		},
		"identify_by": schema.ListAttribute{
			Description: "Relationships that identify an instance of the concept.",
			Optional:    true,
			ElementType: types.StringType,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
		},
		"derived_by": schema.ListAttribute{
			Description: "Expressions that derive the concept.",
			Optional:    true,
			ElementType: types.StringType,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
		},
		"requires": schema.ListAttribute{
			Description: "Expressions that constrain the population of the concept.",
			Optional:    true,
			ElementType: types.StringType,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
		},
		"relationships": schema.ListNestedAttribute{
			Description: "The relationships the concept has.",
			Optional:    true,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
			NestedObject: schema.NestedAttributeObject{
				Attributes: ontologyRelationshipAttributes(),
			},
		},
		"iri": schema.StringAttribute{
			Description: "The IRI of the concept.",
			Optional:    true,
		},
		"annotations": schema.MapAttribute{
			Description: "Free-form annotations of the concept, each value JSON text.",
			Optional:    true,
			ElementType: jsontypes.NormalizedType{},
			Validators: []validator.Map{
				mapvalidator.SizeAtLeast(1),
			},
		},
	}
}

// ontologyRelationshipAttributes builds one relationship of a concept.
func ontologyRelationshipAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"name": schema.StringAttribute{
			Description: "The relationship name, unique within its concept.",
			Required:    true,
			Validators: []validator.String{
				stringvalidator.LengthAtLeast(1),
			},
		},
		"roles": schema.ListNestedAttribute{
			Description: "The roles the relationship connects.",
			Optional:    true,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"concept": schema.StringAttribute{
						Description: "The concept the role refers to.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
						},
					},
					"name": schema.StringAttribute{
						Description: "An optional role name.",
						Optional:    true,
					},
					"annotations": schema.MapAttribute{
						Description: "Free-form annotations of the role, each value JSON text.",
						Optional:    true,
						ElementType: jsontypes.NormalizedType{},
						Validators: []validator.Map{
							mapvalidator.SizeAtLeast(1),
						},
					},
				},
			},
		},
		"multiplicity": schema.StringAttribute{
			Description: "The relationship multiplicity: `ManyToOne` or `OneToOne`.",
			Optional:    true,
			Validators: []validator.String{
				stringvalidator.OneOf(models.OntologyMultiplicities...),
			},
		},
		"description": schema.StringAttribute{
			Description: "A human-readable description of the relationship.",
			Optional:    true,
		},
		"verbalizes": schema.ListAttribute{
			Description: "The natural-language statements the relationship verbalizes. The API requires at least one.",
			Required:    true,
			ElementType: types.StringType,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
		},
		"derived_by": schema.ListAttribute{
			Description: "Expressions that derive the relationship.",
			Optional:    true,
			ElementType: types.StringType,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
		},
		"requires": schema.ListAttribute{
			Description: "Expressions that constrain the relationship.",
			Optional:    true,
			ElementType: types.StringType,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
		},
		"iri": schema.StringAttribute{
			Description: "The IRI of the relationship.",
			Optional:    true,
		},
		"annotations": schema.MapAttribute{
			Description: "Free-form annotations of the relationship, each value JSON text.",
			Optional:    true,
			ElementType: jsontypes.NormalizedType{},
			Validators: []validator.Map{
				mapvalidator.SizeAtLeast(1),
			},
		},
	}
}

// checkServerVersion rejects a server that predates Gravitino 2.0.0, which
// introduced the ontologies API. An unknown version stays permissive, matching
// client.AtLeast.
func (r *OntologyResource) checkServerVersion(diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_ontology resource"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

func (r *OntologyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan OntologyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := plan.Metalake.ValueString()
	tflog.Debug(ctx, "Creating ontology", map[string]interface{}{"metalake": metalake, "name": plan.Name.ValueString()})

	imported := !plan.OssieDocument.IsNull() && !plan.OssieDocument.IsUnknown()
	if !imported {
		if plan.Definition.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("definition"),
				"Ontology definition required",
				"Set `definition` to create the ontology from native fields, or set `ossie_document` to import a standalone Ossie document.")
			return
		}
		if !tfutil.FullyKnown(plan.Definition) {
			resp.Diagnostics.AddAttributeError(path.Root("definition"),
				"Ontology definition not known",
				"The definition must be known before the ontology can be created.")
			return
		}
	}
	if imported && !plan.Definition.IsNull() && !plan.Definition.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("ossie_document"),
			"Conflicting ontology sources",
			"`ossie_document` and `definition` cannot both be set; use one of them.")
		return
	}

	if imported {
		format := plan.OssieFormat.ValueString()
		result, err := r.Client.ImportOntology(ctx, metalake, format, []byte(plan.OssieDocument.ValueString()))
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("importing ontology", plan.Name.ValueString(), err)...)
			return
		}
		if !plan.Name.IsUnknown() && plan.Name.ValueString() != result.Ontology.Name {
			resp.Diagnostics.AddAttributeError(path.Root("name"),
				"Ontology name does not match the Ossie document",
				fmt.Sprintf("The imported document describes the ontology %q, but `name` is %q.",
					result.Ontology.Name, plan.Name.ValueString()))
			return
		}
		applyOntology(ctx, &resp.Diagnostics, metalake, &result.Ontology, &plan, false)
	} else {
		definition := models.OntologyDefinitionFromObject(ctx, plan.Definition, &resp.Diagnostics)
		if definition == nil || resp.Diagnostics.HasError() {
			return
		}
		createReq := &models.OntologyCreateRequest{
			Name:       plan.Name.ValueString(),
			Comment:    optionalString(plan.Comment),
			Definition: *definition,
			Properties: tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics),
		}
		result, err := r.Client.CreateOntology(ctx, metalake, createReq)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("creating ontology", plan.Name.ValueString(), err)...)
			return
		}
		applyOntology(ctx, &resp.Diagnostics, metalake, &result.Ontology, &plan, true)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "Created ontology", map[string]interface{}{"metalake": metalake, "name": plan.Name.ValueString()})
}

func (r *OntologyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state OntologyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := state.Metalake.ValueString()
	name := state.Name.ValueString()

	tflog.Debug(ctx, "Reading ontology", map[string]interface{}{"metalake": metalake, "name": name})

	result, err := r.Client.GetOntology(ctx, metalake, name)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading ontology", name, err)...)
		return
	}

	applyOntology(ctx, &resp.Diagnostics, metalake, &result.Ontology, &state, false)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)

	tflog.Debug(ctx, "Read ontology", map[string]interface{}{"metalake": metalake, "name": state.Name.ValueString()})
}

func (r *OntologyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state OntologyResourceModel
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

	tflog.Debug(ctx, "Updating ontology", map[string]interface{}{"metalake": metalake, "name": currentName})

	// Unknown plan values are resolved during apply; they are never turned into
	// an update request or compared with state.
	nameChanged := !plan.Name.IsUnknown() && !plan.Name.Equal(state.Name)
	commentChanged := !plan.Comment.IsUnknown() && !plan.Comment.Equal(state.Comment)
	propertiesChanged := !plan.Properties.IsUnknown() && !mapsEqual(tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics), tfutil.StringMap(ctx, state.Properties, &resp.Diagnostics))
	definitionChanged := !plan.Definition.IsUnknown() && !plan.Definition.Equal(state.Definition)
	if resp.Diagnostics.HasError() {
		return
	}

	oldProps := tfutil.StringMap(ctx, state.Properties, &resp.Diagnostics)
	newProps := tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics)

	var updates []interface{}
	if nameChanged {
		updates = append(updates, models.NewRenameOntologyRequest(plan.Name.ValueString()))
	}
	if commentChanged {
		updates = append(updates, models.NewUpdateOntologyCommentRequest(optionalString(plan.Comment)))
	}
	if propertiesChanged {
		for key, value := range newProps {
			if oldValue, ok := oldProps[key]; !ok || oldValue != value {
				updates = append(updates, models.NewSetOntologyPropertyRequest(key, value))
			}
		}
		for key := range oldProps {
			if _, ok := newProps[key]; !ok {
				updates = append(updates, models.NewRemoveOntologyPropertyRequest(key))
			}
		}
	}
	if definitionChanged {
		definition := models.OntologyDefinitionFromObject(ctx, plan.Definition, &resp.Diagnostics)
		if definition == nil || resp.Diagnostics.HasError() {
			return
		}
		updates = append(updates, models.NewReplaceOntologyDefinitionRequest(*definition))
	}

	if len(updates) == 0 {
		// Nothing was sent: every computed value must still be known, so read
		// the current snapshot back rather than trusting stale state.
		result, err := r.Client.GetOntology(ctx, metalake, currentName)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("reading ontology after update", currentName, err)...)
			return
		}
		applyOntology(ctx, &resp.Diagnostics, metalake, &result.Ontology, &plan, true)
	} else {
		result, err := r.Client.UpdateOntology(ctx, metalake, currentName, updates)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating ontology", currentName, err)...)
			return
		}
		// The rename targets the old name; every later request uses the new one.
		applyOntology(ctx, &resp.Diagnostics, metalake, &result.Ontology, &plan, true)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "Updated ontology", map[string]interface{}{"metalake": metalake, "name": plan.Name.ValueString()})
}

func (r *OntologyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state OntologyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := state.Metalake.ValueString()
	name := state.Name.ValueString()

	tflog.Debug(ctx, "Deleting ontology", map[string]interface{}{"metalake": metalake, "name": name})

	result, err := r.Client.DeleteOntology(ctx, metalake, name)
	if err != nil {
		if client.IsNotFoundError(err) {
			// Already gone: deletion is idempotent.
			tflog.Debug(ctx, "Ontology already deleted", map[string]interface{}{"metalake": metalake, "name": name})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting ontology", name, err)...)
		return
	}

	if !result.Dropped {
		// The API answers dropped=false for an ontology that is already absent
		// or hidden from the caller; both mean there is nothing left to delete.
		tflog.Debug(ctx, "Ontology already absent", map[string]interface{}{"metalake": metalake, "name": name})
		return
	}

	tflog.Debug(ctx, "Deleted ontology", map[string]interface{}{"metalake": metalake, "name": name})
}

func (r *OntologyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportID(req, resp, 2, "metalake.ontology")
	if !ok {
		return
	}

	metalake, name := parts[0], parts[1]

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), metalake)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	// An imported ontology has no Ossie document in state; the format keeps its
	// default so the next plan does not force a replacement.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("ossie_format"), models.OssieFormatYAML)...)
}

// applyOntology copies a server snapshot into model. keepDefinition preserves
// the model's definition when the create or update request already carried it;
// a read passes false so state always reflects the server.
func applyOntology(ctx context.Context, diags *diag.Diagnostics, metalake string, ontology *models.Ontology, model *OntologyResourceModel, keepDefinition bool) {
	model.Metalake = types.StringValue(metalake)

	if ontology != nil {
		model.Name = types.StringValue(ontology.Name)
		model.ID = types.StringValue(metalake + "." + ontology.Name)
		model.Comment = commentFromServer(ontology.Comment, model.Comment)
		model.Properties = propertiesToState(ctx, ontology.Properties, model.Properties, diags)

		if !keepDefinition || model.Definition.IsNull() || model.Definition.IsUnknown() {
			model.Definition = models.OntologyDefinitionToObject(ctx, &ontology.Definition, diags)
		}

		audit, d := models.AuditToObjectValue(ctx, ontology.Audit)
		diags.Append(d...)
		if !diags.HasError() {
			model.Audit = audit
		}
	} else {
		model.ID = types.StringValue(metalake + "." + model.Name.ValueString())
	}

	// A response that omitted a section must not leave a computed attribute
	// unknown in state.
	if model.Comment.IsUnknown() {
		model.Comment = types.StringNull()
	}
	if model.Properties.IsUnknown() {
		model.Properties = types.MapNull(types.StringType)
	}
	if model.Definition.IsUnknown() {
		model.Definition = types.ObjectNull(models.OntologyDefinitionAttrTypes())
	}
	if model.Audit.IsUnknown() {
		model.Audit = types.ObjectNull(models.AuditAttrTypes)
	}
}

// commentFromServer resolves a server comment to a known value: the server value
// when it has one, otherwise the planned value when the plan is known, otherwise
// null.
func commentFromServer(server *string, planned types.String) types.String {
	if server != nil && *server != "" {
		return types.StringValue(*server)
	}
	if !planned.IsNull() && !planned.IsUnknown() {
		return types.StringValue(planned.ValueString())
	}
	return types.StringNull()
}

// propertiesToState maps the properties the server reports onto the keys that
// are in the plan/state, so a server-assigned key never makes the apply result
// differ from the plan.
func propertiesToState(ctx context.Context, server map[string]string, planned types.Map, diags *diag.Diagnostics) types.Map {
	if planned.IsNull() || planned.IsUnknown() {
		if len(server) == 0 {
			return types.MapNull(types.StringType)
		}
		props, d := types.MapValueFrom(ctx, types.StringType, server)
		diags.Append(d...)
		return props
	}

	result := make(map[string]string, len(planned.Elements()))
	for key := range planned.Elements() {
		if value, ok := server[key]; ok {
			result[key] = value
			continue
		}
		if plannedValue, ok := planned.Elements()[key].(types.String); ok {
			result[key] = plannedValue.ValueString()
		}
	}

	props, d := types.MapValueFrom(ctx, types.StringType, result)
	diags.Append(d...)
	return props
}

// optionalString converts an optional Terraform string into the nullable pointer
// the API requests use: null stays nil, a known value becomes a pointer to its
// string.
func optionalString(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	v := value.ValueString()
	return &v
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}
