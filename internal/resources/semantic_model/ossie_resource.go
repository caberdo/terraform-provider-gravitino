package semantic_model

import (
	"context"
	"fmt"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &SemanticModelOssieResource{}
var _ resource.ResourceWithImportState = &SemanticModelOssieResource{}
var _ resource.ResourceWithConfigure = &SemanticModelOssieResource{}

// SemanticModelOssieResource imports one standalone Apache Ossie document and
// then tracks the Semantic Model the server created from it.
type SemanticModelOssieResource struct {
	providerbase.Resource
}

// NewOssie returns a new gravitino_semantic_model_ossie resource.
func NewOssie() resource.Resource {
	return &SemanticModelOssieResource{}
}

func (r *SemanticModelOssieResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_semantic_model_ossie"
}

func (r *SemanticModelOssieResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Imports one standalone Apache Ossie document as a Gravitino Semantic Model. The document is sent " +
			"to the server verbatim, so the semantic model keeps its full fidelity; the resulting model is then tracked " +
			"by name. Use `gravitino_semantic_model` to manage a model through its native definition instead. " +
			"Requires Gravitino >= 2.0.0, which introduced the Semantic Model API.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Compound identifier in the format metalake.catalog.schema.semantic_model, read from the imported model.",
				Computed:    true,
			},
			"metalake": schema.StringAttribute{
				Description: "The metalake name.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"catalog": schema.StringAttribute{
				Description: "The relational catalog name. Changing it replaces the imported model.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"schema": schema.StringAttribute{
				Description: "The schema name. Changing it replaces the imported model.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"document": schema.StringAttribute{
				Description: "The standalone Apache Ossie document, as YAML or JSON. It is sent to the server unchanged; " +
					"its `name` becomes the model name. Changing it replaces the model, because the API only imports at create time.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"format": schema.StringAttribute{
				Description: "The document format: `yaml` (default) or `json`. It selects the Content-Type the import endpoint parses and must match `document`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("yaml"),
				Validators: []validator.String{
					stringvalidator.OneOf("yaml", "json"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The Semantic Model name, read from the document by the server.",
				Computed:    true,
			},
			"comment": schema.StringAttribute{
				Description: "The model comment the server read from the document.",
				Computed:    true,
			},
			"definition": schema.SingleNestedAttribute{
				Description: "The native definition the server built from the document.",
				Computed:    true,
				Attributes:  definitionSchemaAttributes(),
			},
			"properties": schema.MapAttribute{
				Description: "Gravitino-specific properties, including the Ossie version.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"revision": schema.Int64Attribute{
				Description: "The latest saved revision.",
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

// checkServerVersion rejects a server that predates Gravitino 2.0.0. An unknown
// version stays permissive, matching client.AtLeast.
func (r *SemanticModelOssieResource) checkServerVersion(diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_semantic_model_ossie resource"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

func (r *SemanticModelOssieResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan models.SemanticModelOssieResourceTFModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	metalake := plan.Metalake.ValueString()
	catalog := plan.Catalog.ValueString()
	schemaName := plan.Schema.ValueString()
	format := plan.Format.ValueString()
	tflog.Debug(ctx, "Importing Ossie semantic model", map[string]interface{}{"metalake": metalake, "catalog": catalog, "schema": schemaName, "format": format})

	imported, err := r.Client.ImportOssieSemanticModel(ctx, metalake, catalog, schemaName, client.SemanticModelOssieMediaType(format), []byte(plan.Document.ValueString()))
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("importing Ossie semantic model", schemaName, err)...)
		return
	}

	r.modelToState(ctx, &plan, &imported.SemanticModel, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "Imported Ossie semantic model", map[string]interface{}{"metalake": metalake, "catalog": catalog, "schema": schemaName, "name": plan.Name.ValueString()})
}

func (r *SemanticModelOssieResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state models.SemanticModelOssieResourceTFModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	tflog.Debug(ctx, "Reading Ossie-imported semantic model", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})

	read, err := r.Client.GetSemanticModel(ctx, state.Metalake.ValueString(), state.Catalog.ValueString(), state.Schema.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading semantic model", state.Name.ValueString(), err)...)
		return
	}

	r.modelToState(ctx, &state, &read.SemanticModel, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update never changes server state: every configured attribute requires
// replacement. It reads the model back so a plan that reaches Update still
// produces a complete state.
func (r *SemanticModelOssieResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan models.SemanticModelOssieResourceTFModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	read, err := r.Client.GetSemanticModel(ctx, plan.Metalake.ValueString(), plan.Catalog.ValueString(), plan.Schema.ValueString(), plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("reading semantic model after update", plan.Name.ValueString(), err)...)
		return
	}

	r.modelToState(ctx, &plan, &read.SemanticModel, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *SemanticModelOssieResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state models.SemanticModelOssieResourceTFModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting Ossie-imported semantic model", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})

	result, err := r.Client.DropSemanticModel(ctx, state.Metalake.ValueString(), state.Catalog.ValueString(), state.Schema.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			tflog.Debug(ctx, "Semantic model already deleted", map[string]interface{}{"name": state.Name.ValueString()})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting semantic model", state.Name.ValueString(), err)...)
		return
	}
	if !result.Dropped {
		tflog.Debug(ctx, "Semantic model was already gone", map[string]interface{}{"name": state.Name.ValueString()})
	}
}

func (r *SemanticModelOssieResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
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

// modelToState writes the server response into the model.
func (r *SemanticModelOssieResource) modelToState(ctx context.Context, model *models.SemanticModelOssieResourceTFModel, semanticModel *models.SemanticModel, diags *diag.Diagnostics) {
	model.Name = types.StringValue(semanticModel.Name)
	model.Comment = stringFromResponse(semanticModel.Comment, model.Comment)
	model.Definition = models.SemanticModelDefinitionToObject(ctx, semanticModel.Definition, diags)
	model.Properties = propertiesToState(ctx, semanticModel.Properties, model.Properties, true, diags)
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
