package tag

import (
	"context"
	"fmt"
	"strings"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &ObjectTagsDataSource{}
var _ datasource.DataSourceWithConfigure = &ObjectTagsDataSource{}

// ObjectTagsDataSource lists the tags attached to one metadata object. The
// listing includes tags inherited from parent objects; the
// gravitino_tag_association resource manages direct associations only.
type ObjectTagsDataSource struct {
	providerbase.DataSource
}

func NewObjectTagsDataSource() datasource.DataSource {
	return &ObjectTagsDataSource{}
}

type ObjectTagsDataSourceModel struct {
	Metalake       types.String `tfsdk:"metalake"`
	ObjectType     types.String `tfsdk:"object_type"`
	ObjectFullName types.String `tfsdk:"object_full_name"`
	Tags           types.List   `tfsdk:"tags"`
	Assignments    types.List   `tfsdk:"assignments"`
}

// objectTagAssignmentModel is one entry of the assignments list: the tag name,
// the assignment value (null when the tag is attached without a value) and
// whether the association is inherited from an ancestor.
type objectTagAssignmentModel struct {
	Name      types.String `tfsdk:"name"`
	Value     types.String `tfsdk:"value"`
	Inherited types.Bool   `tfsdk:"inherited"`
}

// ObjectTagAssignmentAttrTypes is the object type of an assignments entry.
var ObjectTagAssignmentAttrTypes = map[string]attr.Type{
	"name":      types.StringType,
	"value":     types.StringType,
	"inherited": types.BoolType,
}

func (d *ObjectTagsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "gravitino_object_tags"
}

func (d *ObjectTagsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the tags attached to one metadata object. The result includes tags inherited from the object's ancestors.",
		Attributes: map[string]schema.Attribute{
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name.",
			},
			"object_type": schema.StringAttribute{
				Required: true,
				Description: fmt.Sprintf("The metadata object type. One of: %s. VIEW requires Gravitino >= 1.3.1 and SEMANTIC_MODEL and ONTOLOGY require Gravitino >= 2.0.0; they are rejected on an older server with an explicit diagnostic.",
					strings.Join(models.TagObjectTypes, ", ")),
				Validators: []validator.String{
					stringvalidator.OneOf(models.TagObjectTypes...),
				},
			},
			"object_full_name": schema.StringAttribute{
				Required: true,
				Description: "The full name of the metadata object relative to the metalake, for example 'my_catalog' for a CATALOG " +
					"or 'my_catalog.my_schema.my_table' for a TABLE. Do not prefix it with the metalake name.",
			},
			"tags": schema.ListAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "The names of the tags attached to the object, including inherited tags. Names only: use assignments for the assignment values.",
			},
			"assignments": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Computed:    true,
							Description: "The tag name.",
						},
						"value": schema.StringAttribute{
							Computed:    true,
							Description: "The assignment value reported for this tag, or null when the tag is attached without a value.",
						},
						"inherited": schema.BoolAttribute{
							Computed:    true,
							Description: "Whether the association is inherited from an ancestor of the metadata object. An inherited entry reports the value the ancestor assigned. Null when the server does not report it.",
						},
					},
				},
				Description: "One entry per attached tag, with the assignment value the server reports. A tag assigned several values yields one entry per value. " +
					"The value is null for every tag on Gravitino versions before 2.0.0, which have no tag values; tags stays the names-only view on every supported server.",
			},
		},
	}
}

func (d *ObjectTagsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config ObjectTagsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := config.Metalake.ValueString()
	objectType := config.ObjectType.ValueString()
	objectFullName := config.ObjectFullName.ValueString()

	if err := d.Client.CheckMetadataObjectTypeSupported(ctx, objectType); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("object_type"), "Unsupported object_type value", err.Error())
		return
	}

	result, err := d.Client.ListTagsForObject(ctx, metalake, objectType, objectFullName)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.Diagnostics.AddError(
				"Metadata object not found",
				fmt.Sprintf("Cannot list the tags of %s %q in metalake %q: the object does not exist.", objectType, objectFullName, metalake),
			)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("listing tags of", objectFullName, err)...)
		return
	}

	names := make([]string, 0, len(result.Tags))
	assignments := make([]attr.Value, 0, len(result.Tags))
	for _, tag := range result.Tags {
		names = append(names, tag.Name)

		inherited := types.BoolNull()
		if tag.Inherited != nil {
			inherited = types.BoolValue(*tag.Inherited)
		}

		if len(tag.AssignmentValues) == 0 {
			assignments = append(assignments, objectTagAssignmentValue(ctx, &resp.Diagnostics, tag.Name, types.StringNull(), inherited))
			if resp.Diagnostics.HasError() {
				return
			}
			continue
		}
		for _, value := range tag.AssignmentValues {
			assignments = append(assignments, objectTagAssignmentValue(ctx, &resp.Diagnostics, tag.Name, types.StringValue(value), inherited))
			if resp.Diagnostics.HasError() {
				return
			}
		}
	}

	tags, listDiags := tfutil.StringsToList(names)
	resp.Diagnostics.Append(listDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.Tags = tags

	assignmentsList, assignmentDiags := types.ListValue(types.ObjectType{AttrTypes: ObjectTagAssignmentAttrTypes}, assignments)
	resp.Diagnostics.Append(assignmentDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	config.Assignments = assignmentsList

	resp.Diagnostics.Append(resp.State.Set(ctx, config)...)
}

func objectTagAssignmentValue(ctx context.Context, diags *diag.Diagnostics, name string, value types.String, inherited types.Bool) attr.Value {
	object, objectDiags := types.ObjectValueFrom(ctx, ObjectTagAssignmentAttrTypes, objectTagAssignmentModel{
		Name:      types.StringValue(name),
		Value:     value,
		Inherited: inherited,
	})
	diags.Append(objectDiags...)
	return object
}
