package semantic_model

import (
	"context"
	"fmt"
	"sort"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &SemanticModelResource{}
var _ resource.ResourceWithImportState = &SemanticModelResource{}
var _ resource.ResourceWithConfigure = &SemanticModelResource{}

// SemanticModelResource manages a Gravitino Semantic Model.
type SemanticModelResource struct {
	providerbase.Resource
}

// New returns a new gravitino_semantic_model resource.
func New() resource.Resource {
	return &SemanticModelResource{}
}

func (r *SemanticModelResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_semantic_model"
}

func (r *SemanticModelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Gravitino Semantic Model: a schema-scoped, vendor-neutral set of dataset, " +
			"field, relationship and metric definitions. Requires Gravitino >= 2.0.0, which introduced the " +
			"Semantic Model API.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Compound identifier in the format metalake.catalog.schema.semantic_model.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					models.CompoundID("metalake", "catalog", "schema", "name"),
				},
			},
			"metalake": schema.StringAttribute{
				Description: "The metalake name.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"catalog": schema.StringAttribute{
				Description: "The relational catalog name. Semantic Models are supported only for relational catalogs. Changing the catalog replaces the model.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"schema": schema.StringAttribute{
				Description: "The schema name. Changing it moves the model to another schema in the same catalog through the `rename` update, which requires Gravitino >= 2.0.0 support for `newSchemaName`.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The Semantic Model name. Gravitino renames it in place through the `rename` update.",
				Required:    true,
			},
			"comment": schema.StringAttribute{
				Description: "A comment describing the Semantic Model. Updated in place; removing it clears the comment.",
				Optional:    true,
			},
			"definition": schema.SingleNestedAttribute{
				Description: "The complete semantic definition: AI context, datasets with their fields, relationships, metrics and custom extensions. " +
					"Replaced atomically with `replaceDefinition`, which requires the revision last read by the provider. " +
					"To create a model from an Apache Ossie document instead, use `gravitino_semantic_model_ossie`.",
				Required: true,
				Attributes: map[string]schema.Attribute{
					"ai_context": schema.SingleNestedAttribute{
						Description: "Additional context for AI tools. The API accepts exactly one string or object value: set `text` for the string form, or the object members for the structured form. Omitting `ai_context` differs from supplying an empty object.",
						Optional:    true,
						Attributes: map[string]schema.Attribute{
							"text": schema.StringAttribute{
								Description: "The AI context as a plain string. Cannot be combined with `instructions`, `synonyms`, `examples` or `extra`.",
								Optional:    true,
							},
							"instructions": schema.StringAttribute{
								Description: "Instructions for AI tools on how to use the entity.",
								Optional:    true,
							},
							"synonyms": schema.ListAttribute{
								Description: "Alternative names and terms. An omitted list differs from an explicit empty list in the API payload.",
								Optional:    true,
								ElementType: types.StringType,
							},
							"examples": schema.ListAttribute{
								Description: "Sample questions or use cases. An omitted list differs from an explicit empty list in the API payload.",
								Optional:    true,
								ElementType: types.StringType,
							},
							"extra": schema.MapAttribute{
								Description: "Additional AI context properties the API retains verbatim. Each value must be a JSON-encoded value, for example `\"true\"`, `\"0.95\"` or `\"\\\"text\\\"\"`.",
								Optional:    true,
								ElementType: types.StringType,
							},
						},
					},
					"datasets": schema.ListNestedAttribute{
						Description: "The ordered, non-empty datasets of the model. Each dataset is backed by a governed table or logical view. At least one is required.",
						Required:    true,
						Validators: []validator.List{
							listvalidator.SizeAtLeast(1),
						},
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"name": schema.StringAttribute{
									Description: "The dataset name, unique within the Semantic Model.",
									Required:    true,
									Validators: []validator.String{
										stringvalidator.LengthAtLeast(1),
									},
								},
								"source": schema.SingleNestedAttribute{
									Description: "The governed table or logical view that backs the dataset, as catalog.schema.name. The metalake is inherited from the resource.",
									Required:    true,
									Attributes: map[string]schema.Attribute{
										"namespace": schema.ListAttribute{
											Description: "Exactly the catalog and schema containing the source, in that order.",
											Required:    true,
											ElementType: types.StringType,
											Validators: []validator.List{
												listvalidator.SizeBetween(2, 2),
											},
										},
										"name": schema.StringAttribute{
											Description: "The source table or view name.",
											Required:    true,
											Validators: []validator.String{
												stringvalidator.LengthAtLeast(1),
											},
										},
									},
								},
								"primary_key": schema.ListAttribute{
									Description: "Field names declared in this dataset's fields that form the primary key. An omitted list differs from an explicit empty list in the API payload.",
									Optional:    true,
									ElementType: types.StringType,
								},
								"unique_keys": schema.ListAttribute{
									Description: "Sets of field names declared in this dataset's fields that form unique keys.",
									Optional:    true,
									ElementType: types.ListType{ElemType: types.StringType},
								},
								"description": schema.StringAttribute{
									Description: "The human-readable dataset description.",
									Optional:    true,
								},
								"ai_context": schema.SingleNestedAttribute{
									Description: "Additional context for AI tools, in either the string or object form.",
									Optional:    true,
									Attributes:  semanticModelAIContextSchemaAttributes(),
								},
								"fields": schema.ListNestedAttribute{
									Description: "The ordered fields of the dataset.",
									Optional:    true,
									NestedObject: schema.NestedAttributeObject{
										Attributes: semanticModelFieldSchemaAttributes(),
									},
								},
								"custom_extensions": schema.ListNestedAttribute{
									Description: "Vendor-specific extensions attached to the dataset.",
									Optional:    true,
									NestedObject: schema.NestedAttributeObject{
										Attributes: semanticModelCustomExtensionSchemaAttributes(),
									},
								},
							},
						},
					},
					"relationships": schema.ListNestedAttribute{
						Description: "The ordered relationships between datasets in this model.",
						Optional:    true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"name": schema.StringAttribute{
									Description: "The relationship name, unique within the Semantic Model.",
									Required:    true,
									Validators: []validator.String{
										stringvalidator.LengthAtLeast(1),
									},
								},
								"from": schema.StringAttribute{
									Description: "The source dataset name.",
									Required:    true,
									Validators: []validator.String{
										stringvalidator.LengthAtLeast(1),
									},
								},
								"to": schema.StringAttribute{
									Description: "The target dataset name.",
									Required:    true,
									Validators: []validator.String{
										stringvalidator.LengthAtLeast(1),
									},
								},
								"from_columns": schema.ListAttribute{
									Description: "Non-empty field names declared by the `from` dataset. Must have the same number of entries as `to_columns`.",
									Required:    true,
									ElementType: types.StringType,
									Validators: []validator.List{
										listvalidator.SizeAtLeast(1),
									},
								},
								"to_columns": schema.ListAttribute{
									Description: "Non-empty field names declared by the `to` dataset. Must have the same number of entries as `from_columns`.",
									Required:    true,
									ElementType: types.StringType,
									Validators: []validator.List{
										listvalidator.SizeAtLeast(1),
									},
								},
								"ai_context": schema.SingleNestedAttribute{
									Description: "Additional context for AI tools, in either the string or object form.",
									Optional:    true,
									Attributes:  semanticModelAIContextSchemaAttributes(),
								},
								"custom_extensions": schema.ListNestedAttribute{
									Description: "Vendor-specific extensions attached to the relationship.",
									Optional:    true,
									NestedObject: schema.NestedAttributeObject{
										Attributes: semanticModelCustomExtensionSchemaAttributes(),
									},
								},
							},
						},
					},
					"metrics": schema.ListNestedAttribute{
						Description: "The ordered model-scoped metrics.",
						Optional:    true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"name": schema.StringAttribute{
									Description: "The metric name, unique within the Semantic Model.",
									Required:    true,
									Validators: []validator.String{
										stringvalidator.LengthAtLeast(1),
									},
								},
								"expression": schema.SingleNestedAttribute{
									Description: "The metric expression, with one or more dialect-specific representations.",
									Required:    true,
									Attributes:  semanticModelExpressionSchemaAttributes(),
								},
								"description": schema.StringAttribute{
									Description: "The human-readable metric description.",
									Optional:    true,
								},
								"datatype": schema.StringAttribute{
									Description: "The logical data type. One of: `String`, `Integer`, `Decimal`, `Float`, `Boolean`, `Date`, `Time`, `DateTime`, `DateTimeTz`, `Opaque`.",
									Optional:    true,
									Validators: []validator.String{
										stringvalidator.OneOf(models.SemanticModelDataTypes...),
									},
								},
								"ai_context": schema.SingleNestedAttribute{
									Description: "Additional context for AI tools, in either the string or object form.",
									Optional:    true,
									Attributes:  semanticModelAIContextSchemaAttributes(),
								},
								"custom_extensions": schema.ListNestedAttribute{
									Description: "Vendor-specific extensions attached to the metric.",
									Optional:    true,
									NestedObject: schema.NestedAttributeObject{
										Attributes: semanticModelCustomExtensionSchemaAttributes(),
									},
								},
							},
						},
					},
					"custom_extensions": schema.ListNestedAttribute{
						Description: "Vendor-specific extensions attached to the model. The root vendor name `GRAVITINO_PROPERTIES` is reserved and rejected by the server.",
						Optional:    true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: semanticModelCustomExtensionSchemaAttributes(),
						},
					},
				},
			},
			"properties": schema.MapAttribute{
				Description: "Gravitino-specific properties, including the Ossie version. Updated in place with `setProperty` and `removeProperty`.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Map{
					// A property map that is not known during planning is
					// resolved by Terraform before the next apply; diffing it
					// now would send bogus removeProperty updates.
					mapplanmodifier.UseStateForUnknown(),
				},
			},
			"revision": schema.Int64Attribute{
				Description: "The latest saved revision. Sent as `expectedRevision` with every update so a concurrent change fails with an explicit conflict instead of overwriting it.",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "Whether the latest revision is `DRAFT` or `PUBLISHED`.",
				Computed:    true,
			},
			"published_by": schema.StringAttribute{
				Description: "The publishing principal. Null for a draft.",
				Computed:    true,
			},
			"published_at": schema.StringAttribute{
				Description: "The publication time. Null for a draft.",
				Computed:    true,
			},
			"audit": schema.ObjectAttribute{
				Description:    "Audit information for the Semantic Model.",
				Computed:       true,
				AttributeTypes: models.AuditAttrTypes,
			},
		},
	}
}

// semanticModelFieldSchemaAttributes describes one field of a dataset.
func semanticModelFieldSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"name": schema.StringAttribute{
			Description: "The field name, unique within its dataset.",
			Required:    true,
			Validators: []validator.String{
				stringvalidator.LengthAtLeast(1),
			},
		},
		"expression": schema.SingleNestedAttribute{
			Description: "The field expression, with one or more dialect-specific representations.",
			Required:    true,
			Attributes:  semanticModelExpressionSchemaAttributes(),
		},
		"dimension": schema.SingleNestedAttribute{
			Description: "Dimension metadata for the field. An empty object is valid and stays distinct from an omitted dimension.",
			Optional:    true,
			Attributes: map[string]schema.Attribute{
				"is_time": schema.BoolAttribute{
					Description: "Whether consumers should treat the field as a time dimension.",
					Optional:    true,
				},
			},
		},
		"label": schema.StringAttribute{
			Description: "The display label used to categorize the field.",
			Optional:    true,
		},
		"description": schema.StringAttribute{
			Description: "The human-readable field description.",
			Optional:    true,
		},
		"datatype": schema.StringAttribute{
			Description: "The logical data type. One of: `String`, `Integer`, `Decimal`, `Float`, `Boolean`, `Date`, `Time`, `DateTime`, `DateTimeTz`, `Opaque`.",
			Optional:    true,
			Validators: []validator.String{
				stringvalidator.OneOf(models.SemanticModelDataTypes...),
			},
		},
		"ai_context": schema.SingleNestedAttribute{
			Description: "Additional context for AI tools, in either the string or object form.",
			Optional:    true,
			Attributes:  semanticModelAIContextSchemaAttributes(),
		},
		"custom_extensions": schema.ListNestedAttribute{
			Description: "Vendor-specific extensions attached to the field.",
			Optional:    true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: semanticModelCustomExtensionSchemaAttributes(),
			},
		},
	}
}

// semanticModelExpressionSchemaAttributes describes an expression.
func semanticModelExpressionSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"dialects": schema.ListNestedAttribute{
			Description: "The ordered, non-empty dialect representations of the expression. Each dialect identifier may occur at most once.",
			Required:    true,
			Validators: []validator.List{
				listvalidator.SizeAtLeast(1),
			},
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"dialect": schema.StringAttribute{
						Description: "An open dialect identifier. `ANSI_SQL`, `SNOWFLAKE`, `MDX`, `TABLEAU`, `DATABRICKS`, `MAQL` and `BIGQUERY` are the well-known Apache Ossie values; other non-empty identifiers are preserved without conversion.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
						},
					},
					"expression": schema.StringAttribute{
						Description: "The non-empty dialect-specific expression text.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
						},
					},
				},
			},
		},
	}
}

// semanticModelAIContextSchemaAttributes describes an AI context object.
func semanticModelAIContextSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"text": schema.StringAttribute{
			Description: "The AI context as a plain string. Cannot be combined with `instructions`, `synonyms`, `examples` or `extra`.",
			Optional:    true,
		},
		"instructions": schema.StringAttribute{
			Description: "Instructions for AI tools on how to use the entity.",
			Optional:    true,
		},
		"synonyms": schema.ListAttribute{
			Description: "Alternative names and terms. An omitted list differs from an explicit empty list in the API payload.",
			Optional:    true,
			ElementType: types.StringType,
		},
		"examples": schema.ListAttribute{
			Description: "Sample questions or use cases. An omitted list differs from an explicit empty list in the API payload.",
			Optional:    true,
			ElementType: types.StringType,
		},
		"extra": schema.MapAttribute{
			Description: "Additional AI context properties the API retains verbatim. Each value must be a JSON-encoded value, for example `\"true\"`, `\"0.95\"` or `\"\\\"text\\\"\"`.",
			Optional:    true,
			ElementType: types.StringType,
		},
	}
}

// semanticModelCustomExtensionSchemaAttributes describes a custom extension.
func semanticModelCustomExtensionSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"vendor_name": schema.StringAttribute{
			Description: "The extension vendor name.",
			Required:    true,
			Validators: []validator.String{
				stringvalidator.LengthAtLeast(1),
			},
		},
		"data": schema.StringAttribute{
			Description: "Opaque vendor-specific data, retained as a string.",
			Required:    true,
		},
	}
}

// checkServerVersion rejects a server that predates Gravitino 2.0.0, which
// introduced the Semantic Model API. An unknown version stays permissive,
// matching client.AtLeast.
func (r *SemanticModelResource) checkServerVersion(diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_semantic_model resource"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

func (r *SemanticModelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan models.SemanticModelResourceTFModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake, catalog, schema, name := pathParts(plan)
	tflog.Debug(ctx, "Creating semantic model", map[string]interface{}{"metalake": metalake, "catalog": catalog, "schema": schema, "name": name})

	if !tfutil.FullyKnown(plan.Definition) {
		resp.Diagnostics.AddAttributeError(path.Root("definition"), "Unknown semantic model definition",
			"The definition must be fully known when the Semantic Model is created. Reference only values that are known during apply.")
		return
	}
	definition := models.SemanticModelDefinitionFromObject(ctx, plan.Definition, &resp.Diagnostics)
	comment := knownStringPointer(plan.Comment)
	properties := tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq := &models.SemanticModelCreateRequest{
		Name:       name,
		Comment:    comment,
		Definition: definition,
		Properties: &properties,
	}
	created, err := r.Client.CreateSemanticModel(ctx, metalake, catalog, schema, createReq)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("creating semantic model", name, err)...)
		return
	}
	r.modelToState(ctx, &plan, &created.SemanticModel, false, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "Created semantic model", map[string]interface{}{"metalake": metalake, "catalog": catalog, "schema": schema, "name": name})
}

func (r *SemanticModelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state models.SemanticModelResourceTFModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake, catalog, schema, name := pathParts(state)
	tflog.Debug(ctx, "Reading semantic model", map[string]interface{}{"metalake": metalake, "catalog": catalog, "schema": schema, "name": name})

	read, err := r.Client.GetSemanticModel(ctx, metalake, catalog, schema, name)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading semantic model", name, err)...)
		return
	}

	r.modelToState(ctx, &state, &read.SemanticModel, true, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)

	tflog.Debug(ctx, "Read semantic model", map[string]interface{}{"metalake": metalake, "catalog": catalog, "schema": schema, "name": name})
}

func (r *SemanticModelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state models.SemanticModelResourceTFModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake, catalog, oldSchema, oldName := pathParts(state)
	tflog.Debug(ctx, "Updating semantic model", map[string]interface{}{"metalake": metalake, "catalog": catalog, "schema": oldSchema, "name": oldName})

	current := &state
	renamed := r.renameIfNeeded(ctx, &plan, current, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	schema, name := current.Schema.ValueString(), current.Name.ValueString()

	revision, ok := r.currentRevision(ctx, metalake, catalog, schema, name, current, &resp.Diagnostics)
	if !ok {
		return
	}

	updates := r.buildUpdates(ctx, plan, *current, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	var altered *models.SemanticModel
	if len(updates) > 0 {
		request := &models.SemanticModelUpdatesRequest{ExpectedRevision: &revision, Updates: updates}
		result, err := r.Client.AlterSemanticModel(ctx, metalake, catalog, schema, name, request)
		if err != nil {
			appendAlterError(&resp.Diagnostics, "updating semantic model", name, revision, err)
			return
		}
		altered = &result.SemanticModel
	} else if !renamed {
		result, err := r.Client.GetSemanticModel(ctx, metalake, catalog, schema, name)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("reading semantic model after update", name, err)...)
			return
		}
		altered = &result.SemanticModel
	}

	if altered != nil {
		r.modelToState(ctx, &plan, altered, false, &resp.Diagnostics)
	} else {
		// A rename response is the only server answer so far; it carries the
		// unchanged revision and audit data, so refresh the computed fields.
		result, err := r.Client.GetSemanticModel(ctx, metalake, catalog, schema, name)
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("reading semantic model after rename", name, err)...)
			return
		}
		r.modelToState(ctx, &plan, &result.SemanticModel, false, &resp.Diagnostics)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	tflog.Debug(ctx, "Updated semantic model", map[string]interface{}{"metalake": metalake, "catalog": catalog, "schema": schema, "name": name})
}

// renameIfNeeded sends the `rename` update (which may also move the model to
// another schema) as its own request, because the API requires a rename to be
// the only update of a batch. It updates current to the new identifier and
// reports whether a rename happened.
func (r *SemanticModelResource) renameIfNeeded(ctx context.Context, plan, current *models.SemanticModelResourceTFModel, diags *diag.Diagnostics) bool {
	newName := plan.Name.ValueString()
	newSchema := plan.Schema.ValueString()
	if plan.Name.IsUnknown() || plan.Schema.IsUnknown() {
		return false
	}
	if newName == current.Name.ValueString() && newSchema == current.Schema.ValueString() {
		return false
	}

	metalake, catalog, schema, name := pathParts(*current)
	request := &models.SemanticModelUpdatesRequest{
		Updates: []interface{}{models.NewRenameSemanticModelRequest(newName, newSchema)},
	}
	result, err := r.Client.AlterSemanticModel(ctx, metalake, catalog, schema, name, request)
	if err != nil {
		revision := int32(0)
		if !current.Revision.IsNull() && !current.Revision.IsUnknown() {
			revision = int32(current.Revision.ValueInt64())
		}
		appendAlterError(diags, "renaming semantic model", name, revision, err)
		return false
	}

	current.Name = types.StringValue(result.SemanticModel.Name)
	current.Schema = types.StringValue(newSchema)
	current.Revision = types.Int64Value(int64(result.SemanticModel.Revision))
	return true
}

// appendAlterError renders a failed alter request. A 409 is a revision conflict,
// so it becomes an actionable diagnostic instead of the server's opaque message.
func appendAlterError(diags *diag.Diagnostics, operation, name string, expectedRevision int32, err error) {
	if client.IsConflictError(err) {
		diags.AddError(
			"Semantic model revision conflict",
			client.SemanticModelConflictError(name, expectedRevision, err).Error(),
		)
		return
	}
	diags.Append(client.NewResourceError(operation, name, err)...)
}

// currentRevision returns the revision a conditional update is based on. A
// missing revision is read back from the server first, because a definition
// replacement cannot be sent without expectedRevision.
func (r *SemanticModelResource) currentRevision(ctx context.Context, metalake, catalog, schema, name string, current *models.SemanticModelResourceTFModel, diags *diag.Diagnostics) (int32, bool) {
	if !current.Revision.IsNull() && !current.Revision.IsUnknown() {
		return int32(current.Revision.ValueInt64()), true
	}
	result, err := r.Client.GetSemanticModel(ctx, metalake, catalog, schema, name)
	if err != nil {
		diags.Append(client.NewResourceError("reading semantic model revision", name, err)...)
		return 0, false
	}
	current.Revision = types.Int64Value(int64(result.SemanticModel.Revision))
	return result.SemanticModel.Revision, true
}

// buildUpdates compares the plan with the state and returns the
// `replaceDefinition`, `updateComment`, `setProperty` and `removeProperty`
// updates the API supports.
func (r *SemanticModelResource) buildUpdates(ctx context.Context, plan, state models.SemanticModelResourceTFModel, diags *diag.Diagnostics) []interface{} {
	var updates []interface{}

	if !plan.Definition.IsUnknown() && !state.Definition.IsUnknown() && !plan.Definition.Equal(state.Definition) {
		if tfutil.FullyKnown(plan.Definition) {
			definition := models.SemanticModelDefinitionFromObject(ctx, plan.Definition, diags)
			if diags.HasError() {
				return nil
			}
			updates = append(updates, models.NewReplaceSemanticModelDefinitionRequest(definition))
		} else {
			diags.AddAttributeError(path.Root("definition"), "Unknown semantic model definition",
				"The definition must be fully known before it can replace the stored definition.")
			return nil
		}
	}

	if comment, changed := changedString(plan.Comment, state.Comment); changed {
		updates = append(updates, models.NewUpdateSemanticModelCommentRequest(comment))
	}

	if !plan.Properties.IsUnknown() && !state.Properties.IsUnknown() && !plan.Properties.Equal(state.Properties) {
		oldProps := tfutil.StringMap(ctx, state.Properties, diags)
		newProps := tfutil.StringMap(ctx, plan.Properties, diags)
		if diags.HasError() {
			return nil
		}
		for _, key := range sortedKeys(oldProps) {
			if _, exists := newProps[key]; !exists {
				updates = append(updates, models.NewRemoveSemanticModelPropertyRequest(key))
			}
		}
		for _, key := range sortedKeys(newProps) {
			if oldValue, exists := oldProps[key]; !exists || oldValue != newProps[key] {
				updates = append(updates, models.NewSetSemanticModelPropertyRequest(key, newProps[key]))
			}
		}
	}

	return updates
}

func (r *SemanticModelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state models.SemanticModelResourceTFModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake, catalog, schema, name := pathParts(state)
	tflog.Debug(ctx, "Deleting semantic model", map[string]interface{}{"metalake": metalake, "catalog": catalog, "schema": schema, "name": name})

	result, err := r.Client.DropSemanticModel(ctx, metalake, catalog, schema, name)
	if err != nil {
		if client.IsNotFoundError(err) {
			tflog.Debug(ctx, "Semantic model already deleted", map[string]interface{}{"name": name})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting semantic model", name, err)...)
		return
	}
	if !result.Dropped {
		tflog.Debug(ctx, "Semantic model was already gone", map[string]interface{}{"name": name})
		return
	}

	tflog.Debug(ctx, "Deleted semantic model", map[string]interface{}{"metalake": metalake, "catalog": catalog, "schema": schema, "name": name})
}

func (r *SemanticModelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportIDExact(req, resp, 4, "metalake.catalog.schema.semantic_model")
	if !ok {
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("catalog"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("schema"), parts[2])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[3])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// modelToState writes the server response into the model. refresh is true on a
// Read and false during Create/Update: in apply mode the planned definition and
// properties are kept, because the server may normalise them and a differing
// applied value fails with "Provider produced inconsistent result after apply".
func (r *SemanticModelResource) modelToState(ctx context.Context, model *models.SemanticModelResourceTFModel, semanticModel *models.SemanticModel, refresh bool, diags *diag.Diagnostics) {
	model.Name = types.StringValue(semanticModel.Name)
	model.Comment = stringFromResponse(semanticModel.Comment, model.Comment)

	if refresh || model.Definition.IsNull() || model.Definition.IsUnknown() {
		model.Definition = models.SemanticModelDefinitionToObject(ctx, semanticModel.Definition, diags)
	}
	if refresh || model.Properties.IsUnknown() {
		model.Properties = propertiesToState(ctx, semanticModel.Properties, model.Properties, refresh, diags)
	}

	model.Revision = types.Int64Value(int64(semanticModel.Revision))
	model.Status = types.StringValue(semanticModel.Status)
	model.PublishedBy = semanticModelStringValue(semanticModel.PublishedBy)
	model.PublishedAt = semanticModelStringValue(semanticModel.PublishedAt)

	audit, auditDiags := models.AuditToObjectValue(ctx, semanticModel.Audit)
	diags.Append(auditDiags...)
	model.Audit = audit

	model.ID = types.StringValue(fmt.Sprintf("%s.%s.%s.%s",
		model.Metalake.ValueString(),
		model.Catalog.ValueString(),
		model.Schema.ValueString(),
		semanticModel.Name,
	))
}

// pathParts returns the identifier components of a model.
func pathParts(model models.SemanticModelResourceTFModel) (metalake, catalog, schema, name string) {
	return model.Metalake.ValueString(), model.Catalog.ValueString(), model.Schema.ValueString(), model.Name.ValueString()
}

// semanticModelStringValue maps an optional API string to a framework value: the
// empty string is the API's "absent" for these fields.
func semanticModelStringValue(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}

// stringFromResponse maps an optional string response field, preserving an
// explicitly configured empty string so the applied value stays equal to the
// planned value.
func stringFromResponse(value string, previous types.String) types.String {
	if value != "" {
		return types.StringValue(value)
	}
	if !previous.IsNull() && !previous.IsUnknown() {
		return types.StringValue("")
	}
	return types.StringNull()
}

// propertiesToState maps an optional property map. On Read the server is
// authoritative; in apply mode a known planned map is kept, because the server
// adds server-owned keys (the Ossie version) and a differing applied value would
// fail the apply.
func propertiesToState(ctx context.Context, props map[string]string, planned types.Map, refresh bool, diags *diag.Diagnostics) types.Map {
	if !refresh && !planned.IsUnknown() {
		return planned
	}
	if len(props) > 0 {
		value, valueDiags := types.MapValueFrom(ctx, types.StringType, props)
		diags.Append(valueDiags...)
		return value
	}
	if !planned.IsNull() && !planned.IsUnknown() {
		value, valueDiags := types.MapValueFrom(ctx, types.StringType, map[string]string{})
		diags.Append(valueDiags...)
		return value
	}
	return types.MapNull(types.StringType)
}

// knownStringPointer returns the configured string as a pointer, or nil when the
// value is null or unknown.
func knownStringPointer(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	result := value.ValueString()
	return &result
}

// changedString reports whether an optional string changed and returns the value
// to send. A null plan clears the field (a nil pointer becomes JSON null).
func changedString(plan, state types.String) (*string, bool) {
	if plan.IsUnknown() || plan.Equal(state) {
		return nil, false
	}
	if plan.IsNull() {
		return nil, true
	}
	value := plan.ValueString()
	return &value, true
}

// sortedKeys returns the keys of a string map in lexical order, so the update
// payload is deterministic.
func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
