package ontology_mapping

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

var _ resource.Resource = &OntologyMappingResource{}
var _ resource.ResourceWithImportState = &OntologyMappingResource{}
var _ resource.ResourceWithConfigure = &OntologyMappingResource{}

// OntologyMappingResource manages a mapping between an ontology and a semantic
// model. The API nests mappings under a semantic model, which gives them their
// namespace and their identity.
type OntologyMappingResource struct {
	providerbase.Resource
}

// New returns the gravitino_ontology_mapping resource.
func New() resource.Resource {
	return &OntologyMappingResource{}
}

// OntologyMappingResourceModel is the Terraform model of
// gravitino_ontology_mapping.
type OntologyMappingResourceModel struct {
	ID            types.String `tfsdk:"id"`
	Metalake      types.String `tfsdk:"metalake"`
	Catalog       types.String `tfsdk:"catalog"`
	Schema        types.String `tfsdk:"schema"`
	SemanticModel types.String `tfsdk:"semantic_model"`
	Name          types.String `tfsdk:"name"`
	Ontology      types.String `tfsdk:"ontology"`
	Comment       types.String `tfsdk:"comment"`
	Properties    types.Map    `tfsdk:"properties"`
	Definition    types.Object `tfsdk:"definition"`
	OssieDocument types.String `tfsdk:"ossie_document"`
	OssieFormat   types.String `tfsdk:"ossie_format"`
	Audit         types.Object `tfsdk:"audit"`
}

func (r *OntologyMappingResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_ontology_mapping"
}

func (r *OntologyMappingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Gravitino ontology mapping: the mapping between an ontology and a semantic " +
			"model's concepts and relationships. Requires Gravitino >= 2.0.0, which introduced the ontologies " +
			"API. A mapping is scoped to metalake/catalog/schema/semantic-model; every operation is rejected on " +
			"an older server with an explicit diagnostic.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Compound identifier in the format " +
					"`metalake.catalog.schema.semantic_model.mapping`.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					models.CompoundID("metalake", "catalog", "schema", "semantic_model", "name"),
				},
			},
			"metalake": schema.StringAttribute{
				Description: "The metalake name. Changing it forces a new mapping.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"catalog": schema.StringAttribute{
				Description: "The catalog that holds the semantic model. Changing it forces a new mapping.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"schema": schema.StringAttribute{
				Description: "The schema that holds the semantic model. Changing it forces a new mapping.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"semantic_model": schema.StringAttribute{
				Description: "The semantic model the mapping belongs to. The API path nests ontology mappings " +
					"under a semantic model, so a mapping cannot move. Changing it forces a new mapping.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The mapping name, at most 128 characters. Gravitino renames mappings in place " +
					"through the `rename` update.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 128),
				},
			},
			"ontology": schema.StringAttribute{
				Description: "The ontology the mapping references. The API has no update operation for the " +
					"ontology of a mapping, so changing it forces a new mapping.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 128),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"comment": schema.StringAttribute{
				Description: "A comment for the mapping. Set it to an empty string to clear an existing comment; " +
					"omitting the attribute leaves the server value untouched. Updated in place through the API's " +
					"`updateComment` request.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"properties": schema.MapAttribute{
				Description: "A map of key-value properties for the mapping. Removing a key removes it on the " +
					"server; only the keys managed by this resource are written to state.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"definition": schema.SingleNestedAttribute{
				Description: "The mapping definition: `concept_mappings` and `nonportable_extensions`. Required " +
					"unless `ossie_document` imports the mapping instead. Every nested collection must be omitted " +
					"rather than set to an empty value.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: ontologyMappingDefinitionAttributes(),
			},
			"ossie_document": schema.StringAttribute{
				Description: "A standalone Apache Ossie mapping document, in `ossie_format`, used to create the " +
					"mapping through `POST .../ontology-mappings/ossie`. The document is sent verbatim and never " +
					"re-encoded. Mutually exclusive with `definition`; changing it replaces the mapping. Its " +
					"`ontology_ref` and `semantic_model_ref` must name `ontology` and `semantic_model`.",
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
					"replaces the mapping.",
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
				Description:    "Audit information for the mapping.",
				Computed:       true,
				AttributeTypes: models.AuditAttrTypes,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

// ontologyMappingDefinitionAttributes builds the nested `definition` block.
func ontologyMappingDefinitionAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"concept_mappings": schema.ListNestedAttribute{
			Description: "The concept mappings of the definition.",
			Required:    true,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"concept": schema.StringAttribute{
						Description: "The ontology concept the entry maps.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
						},
					},
					"object_mappings": schema.ListNestedAttribute{
						Description: "The object mappings of the concept. At least one object or link mapping is " +
							"required per concept mapping.",
						Optional: true,
						Validators: []validator.List{
							listvalidator.SizeAtLeast(1),
						},
						NestedObject: schema.NestedAttributeObject{
							Attributes: objectMappingAttributes(),
						},
					},
					"link_mappings": schema.ListNestedAttribute{
						Description: "The link mappings of the concept.",
						Optional:    true,
						Validators: []validator.List{
							listvalidator.SizeAtLeast(1),
						},
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"object_mapping": schema.SingleNestedAttribute{
									Description: "The object mapping the link starts from.",
									Required:    true,
									Attributes:  objectMappingAttributes(),
								},
								"relationship": schema.StringAttribute{
									Description: "The relationship the link mapping represents.",
									Optional:    true,
								},
								"children": schema.StringAttribute{
									Description: "Nested link mappings as JSON text, because the API nests " +
										"`children` inside itself. Use `jsonencode([...])`, where each entry uses the " +
										"API's field names (`objectMapping`, `relationship`, `children`). Omit it for a leaf.",
									Optional:   true,
									CustomType: jsontypes.NormalizedType{},
								},
							},
						},
					},
				},
			},
		},
		"nonportable_extensions": schema.ListNestedAttribute{
			Description: "Vendor-specific extensions that have no portable equivalent.",
			Optional:    true,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"vendor_name": schema.StringAttribute{
						Description: "The vendor the extension belongs to.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
						},
					},
					"data": schema.MapAttribute{
						Description: "The vendor data, keyed by name. Each value is a JSON value as JSON text.",
						Required:    true,
						ElementType: jsontypes.NormalizedType{},
					},
				},
			},
		},
	}
}

// objectMappingAttributes builds an object mapping. Referent mappings are
// recursive in the API, so they are carried as JSON text.
func objectMappingAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"concept": schema.StringAttribute{
			Description: "The concept the object mapping targets.",
			Optional:    true,
		},
		"expression": schema.StringAttribute{
			Description: "The expression that produces the object. An object mapping needs an expression or " +
				"referent mappings.",
			Optional: true,
		},
		"referent_mappings": schema.StringAttribute{
			Description: "Referent mappings as JSON text, because the API nests `referentMappings` inside " +
				"itself. Use `jsonencode([{ relationship = \"name\", expression = \"AIRCRAFT.name\" }])`; an " +
				"entry may nest `referentMappings` of its own. Omit it when `expression` is set.",
			Optional:   true,
			CustomType: jsontypes.NormalizedType{},
		},
	}
}

// checkServerVersion rejects a server that predates Gravitino 2.0.0, which
// introduced the ontologies API. An unknown version stays permissive, matching
// client.AtLeast.
func (r *OntologyMappingResource) checkServerVersion(diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_ontology_mapping resource"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

func (r *OntologyMappingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan OntologyMappingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	ctxValues := mappingScope{
		Metalake:      plan.Metalake.ValueString(),
		Catalog:       plan.Catalog.ValueString(),
		Schema:        plan.Schema.ValueString(),
		SemanticModel: plan.SemanticModel.ValueString(),
	}
	tflog.Debug(ctx, "Creating ontology mapping", map[string]interface{}{
		"metalake": ctxValues.Metalake, "catalog": ctxValues.Catalog, "schema": ctxValues.Schema,
		"semanticModel": ctxValues.SemanticModel, "name": plan.Name.ValueString(),
	})

	imported := !plan.OssieDocument.IsNull() && !plan.OssieDocument.IsUnknown()
	if !imported {
		if plan.Definition.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("definition"),
				"Ontology mapping definition required",
				"Set `definition` to create the mapping from native fields, or set `ossie_document` to import a standalone Ossie document.")
			return
		}
		if !tfutil.FullyKnown(plan.Definition) {
			resp.Diagnostics.AddAttributeError(path.Root("definition"),
				"Ontology mapping definition not known",
				"The definition must be known before the mapping can be created.")
			return
		}
	}
	if imported && !plan.Definition.IsNull() && !plan.Definition.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("ossie_document"),
			"Conflicting ontology mapping sources",
			"`ossie_document` and `definition` cannot both be set; use one of them.")
		return
	}

	if imported {
		format := plan.OssieFormat.ValueString()
		result, err := r.Client.ImportOntologyMapping(ctx, ctxValues.Metalake, ctxValues.Catalog, ctxValues.Schema, ctxValues.SemanticModel, format, []byte(plan.OssieDocument.ValueString()))
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("importing ontology mapping", plan.Name.ValueString(), err)...)
			return
		}
		mapping := &result.OntologyMapping
		if !plan.Name.IsUnknown() && plan.Name.ValueString() != mapping.Name {
			resp.Diagnostics.AddAttributeError(path.Root("name"),
				"Mapping name does not match the Ossie document",
				fmt.Sprintf("The imported document describes the mapping %q, but `name` is %q.",
					mapping.Name, plan.Name.ValueString()))
			return
		}
		if !plan.Ontology.IsUnknown() && plan.Ontology.ValueString() != mapping.Ontology {
			resp.Diagnostics.AddAttributeError(path.Root("ontology"),
				"Mapping ontology does not match the Ossie document",
				fmt.Sprintf("The imported document maps the ontology %q, but `ontology` is %q.",
					mapping.Ontology, plan.Ontology.ValueString()))
			return
		}
		applyOntologyMapping(ctx, &resp.Diagnostics, ctxValues, mapping, &plan, false)
	} else {
		definition := models.OntologyMappingDefinitionFromObject(ctx, plan.Definition, &resp.Diagnostics)
		if definition == nil || resp.Diagnostics.HasError() {
			return
		}
		createReq := &models.OntologyMappingCreateRequest{
			Name:       plan.Name.ValueString(),
			Comment:    optionalString(plan.Comment),
			Definition: *definition,
			Properties: tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics),
			Ontology:   plan.Ontology.ValueString(),
		}
		result, err := r.Client.CreateOntologyMapping(ctx, ctxValues.Metalake, ctxValues.Catalog, ctxValues.Schema, ctxValues.SemanticModel, createReq)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("creating ontology mapping", plan.Name.ValueString(), err)...)
			return
		}
		applyOntologyMapping(ctx, &resp.Diagnostics, ctxValues, &result.OntologyMapping, &plan, true)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "Created ontology mapping", map[string]interface{}{
		"metalake": ctxValues.Metalake, "catalog": ctxValues.Catalog, "schema": ctxValues.Schema,
		"semanticModel": ctxValues.SemanticModel, "name": plan.Name.ValueString(),
	})
}

func (r *OntologyMappingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state OntologyMappingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	ctxValues := mappingScope{
		Metalake:      state.Metalake.ValueString(),
		Catalog:       state.Catalog.ValueString(),
		Schema:        state.Schema.ValueString(),
		SemanticModel: state.SemanticModel.ValueString(),
	}
	tflog.Debug(ctx, "Reading ontology mapping", map[string]interface{}{
		"metalake": ctxValues.Metalake, "catalog": ctxValues.Catalog, "schema": ctxValues.Schema,
		"semanticModel": ctxValues.SemanticModel, "name": state.Name.ValueString(),
	})

	result, err := r.Client.GetOntologyMapping(ctx, ctxValues.Metalake, ctxValues.Catalog, ctxValues.Schema, ctxValues.SemanticModel, state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading ontology mapping", state.Name.ValueString(), err)...)
		return
	}

	applyOntologyMapping(ctx, &resp.Diagnostics, ctxValues, &result.OntologyMapping, &state, false)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)

	tflog.Debug(ctx, "Read ontology mapping", map[string]interface{}{
		"metalake": ctxValues.Metalake, "catalog": ctxValues.Catalog, "schema": ctxValues.Schema,
		"semanticModel": ctxValues.SemanticModel, "name": state.Name.ValueString(),
	})
}

func (r *OntologyMappingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state OntologyMappingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	ctxValues := mappingScope{
		Metalake:      state.Metalake.ValueString(),
		Catalog:       state.Catalog.ValueString(),
		Schema:        state.Schema.ValueString(),
		SemanticModel: state.SemanticModel.ValueString(),
	}
	currentName := state.Name.ValueString()

	tflog.Debug(ctx, "Updating ontology mapping", map[string]interface{}{
		"metalake": ctxValues.Metalake, "catalog": ctxValues.Catalog, "schema": ctxValues.Schema,
		"semanticModel": ctxValues.SemanticModel, "name": currentName,
	})

	nameChanged := !plan.Name.IsUnknown() && !plan.Name.Equal(state.Name)
	commentChanged := !plan.Comment.IsUnknown() && !plan.Comment.Equal(state.Comment)
	oldProps := tfutil.StringMap(ctx, state.Properties, &resp.Diagnostics)
	newProps := tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics)
	propertiesChanged := !plan.Properties.IsUnknown() && !mapsEqual(newProps, oldProps)
	definitionChanged := !plan.Definition.IsUnknown() && !plan.Definition.Equal(state.Definition)
	if resp.Diagnostics.HasError() {
		return
	}

	var updates []interface{}
	if nameChanged {
		updates = append(updates, models.NewRenameOntologyMappingRequest(plan.Name.ValueString()))
	}
	if commentChanged {
		updates = append(updates, models.NewUpdateOntologyMappingCommentRequest(optionalString(plan.Comment)))
	}
	if propertiesChanged {
		for key, value := range newProps {
			if oldValue, ok := oldProps[key]; !ok || oldValue != value {
				updates = append(updates, models.NewSetOntologyMappingPropertyRequest(key, value))
			}
		}
		for key := range oldProps {
			if _, ok := newProps[key]; !ok {
				updates = append(updates, models.NewRemoveOntologyMappingPropertyRequest(key))
			}
		}
	}
	if definitionChanged {
		definition := models.OntologyMappingDefinitionFromObject(ctx, plan.Definition, &resp.Diagnostics)
		if definition == nil || resp.Diagnostics.HasError() {
			return
		}
		updates = append(updates, models.NewReplaceOntologyMappingDefinitionRequest(*definition))
	}

	if len(updates) == 0 {
		result, err := r.Client.GetOntologyMapping(ctx, ctxValues.Metalake, ctxValues.Catalog, ctxValues.Schema, ctxValues.SemanticModel, currentName)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("reading ontology mapping after update", currentName, err)...)
			return
		}
		applyOntologyMapping(ctx, &resp.Diagnostics, ctxValues, &result.OntologyMapping, &plan, true)
	} else {
		result, err := r.Client.UpdateOntologyMapping(ctx, ctxValues.Metalake, ctxValues.Catalog, ctxValues.Schema, ctxValues.SemanticModel, currentName, updates)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating ontology mapping", currentName, err)...)
			return
		}
		applyOntologyMapping(ctx, &resp.Diagnostics, ctxValues, &result.OntologyMapping, &plan, true)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "Updated ontology mapping", map[string]interface{}{
		"metalake": ctxValues.Metalake, "catalog": ctxValues.Catalog, "schema": ctxValues.Schema,
		"semanticModel": ctxValues.SemanticModel, "name": plan.Name.ValueString(),
	})
}

func (r *OntologyMappingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state OntologyMappingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := state.Metalake.ValueString()
	catalog := state.Catalog.ValueString()
	schemaName := state.Schema.ValueString()
	semanticModel := state.SemanticModel.ValueString()
	name := state.Name.ValueString()

	tflog.Debug(ctx, "Deleting ontology mapping", map[string]interface{}{
		"metalake": metalake, "catalog": catalog, "schema": schemaName,
		"semanticModel": semanticModel, "name": name,
	})

	result, err := r.Client.DeleteOntologyMapping(ctx, metalake, catalog, schemaName, semanticModel, name)
	if err != nil {
		if client.IsNotFoundError(err) {
			tflog.Debug(ctx, "Ontology mapping already deleted", map[string]interface{}{"name": name})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting ontology mapping", name, err)...)
		return
	}

	if !result.Dropped {
		tflog.Debug(ctx, "Ontology mapping already absent", map[string]interface{}{"name": name})
		return
	}

	tflog.Debug(ctx, "Deleted ontology mapping", map[string]interface{}{"name": name})
}

func (r *OntologyMappingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportID(req, resp, 5, "metalake.catalog.schema.semantic_model.mapping")
	if !ok {
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("catalog"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("schema"), parts[2])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("semantic_model"), parts[3])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[4])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	// An imported mapping has no Ossie document in state; the format keeps its
	// default so the next plan does not force a replacement.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("ossie_format"), models.OssieFormatYAML)...)
}

// mappingScope is the four-level namespace a mapping lives in.
type mappingScope struct {
	Metalake      string
	Catalog       string
	Schema        string
	SemanticModel string
}

// applyOntologyMapping copies a server snapshot into model. keepDefinition
// preserves the model's definition when the create or update request already
// carried it; a read passes false so state always reflects the server.
func applyOntologyMapping(ctx context.Context, diags *diag.Diagnostics, scope mappingScope, mapping *models.OntologyMapping, model *OntologyMappingResourceModel, keepDefinition bool) {
	model.Metalake = types.StringValue(scope.Metalake)
	model.Catalog = types.StringValue(scope.Catalog)
	model.Schema = types.StringValue(scope.Schema)
	model.SemanticModel = types.StringValue(scope.SemanticModel)

	if mapping != nil {
		model.Name = types.StringValue(mapping.Name)
		model.Ontology = types.StringValue(mapping.Ontology)
		model.ID = types.StringValue(scope.Metalake + "." + scope.Catalog + "." + scope.Schema + "." + scope.SemanticModel + "." + mapping.Name)
		model.Comment = commentFromServer(mapping.Comment, model.Comment)
		model.Properties = propertiesToState(ctx, mapping.Properties, model.Properties, diags)

		if !keepDefinition || model.Definition.IsNull() || model.Definition.IsUnknown() {
			model.Definition = models.OntologyMappingDefinitionToObject(ctx, &mapping.Definition, diags)
		}

		audit, d := models.AuditToObjectValue(ctx, mapping.Audit)
		diags.Append(d...)
		if !diags.HasError() {
			model.Audit = audit
		}
	} else {
		model.ID = types.StringValue(scope.Metalake + "." + scope.Catalog + "." + scope.Schema + "." + scope.SemanticModel + "." + model.Name.ValueString())
	}

	if model.Comment.IsUnknown() {
		model.Comment = types.StringNull()
	}
	if model.Properties.IsUnknown() {
		model.Properties = types.MapNull(types.StringType)
	}
	if model.Definition.IsUnknown() {
		model.Definition = types.ObjectNull(models.OntologyMappingDefinitionAttrTypes())
	}
	if model.Ontology.IsUnknown() {
		model.Ontology = types.StringNull()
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
// the API requests use.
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
