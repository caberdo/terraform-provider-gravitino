package tag

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	"github.com/gravitino/terraform-provider-gravitino/internal/providerbase"
	"github.com/gravitino/terraform-provider-gravitino/internal/resources/resourceutil"
	"github.com/gravitino/terraform-provider-gravitino/internal/tfutil"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &TagAssociationResource{}
var _ resource.ResourceWithImportState = &TagAssociationResource{}
var _ resource.ResourceWithConfigure = &TagAssociationResource{}
var _ resource.ResourceWithValidateConfig = &TagAssociationResource{}

// TagAssociationResource attaches and detaches tags on one metadata object. The
// Gravitino API has no DELETE for an association: adding and removing tags both
// go through associateTags (POST with tagsToAdd / tagsToRemove), so destroy
// sends one POST that removes every tag recorded in state.
//
// Gravitino 2.0.0 adds assignment values. They travel in the same endpoint with
// the application/vnd.gravitino.v2+json media type and a {name, value} body, so
// a name-only association keeps the exact v1 request shape on every supported
// server and only a value-bearing one switches to v2.
type TagAssociationResource struct {
	providerbase.Resource
}

func NewAssociation() resource.Resource {
	return &TagAssociationResource{}
}

// TagAssignmentModel is one entry of the assignments set: a tag name and the
// value it is assigned with. A tag without a value belongs in tags instead.
type TagAssignmentModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.String `tfsdk:"value"`
}

// TagAssignmentAttrTypes is the object type of an assignments entry.
var TagAssignmentAttrTypes = map[string]attr.Type{
	"name":  types.StringType,
	"value": types.StringType,
}

type TagAssociationResourceModel struct {
	ID             types.String `tfsdk:"id"`
	Metalake       types.String `tfsdk:"metalake"`
	ObjectType     types.String `tfsdk:"object_type"`
	ObjectFullName types.String `tfsdk:"object_full_name"`
	Tags           types.Set    `tfsdk:"tags"`
	Assignments    types.Set    `tfsdk:"assignments"`
}

func (r *TagAssociationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_tag_association"
}

func (r *TagAssociationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Attaches tags to a catalog, schema, table, view, column, fileset, topic, model or function in a metalake. " +
			"Only direct associations are managed: tags inherited from a parent object are ignored by Read and are never removed by destroy. " +
			"Gravitino exposes no DELETE for an association, so destroy sends one associateTags request with tagsToRemove for every tag in state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					models.CompoundID("metalake", "object_type", "object_full_name"),
				},
				Description: "Composite identifier in the format 'metalake.object_type.object_full_name'.",
			},
			"metalake": schema.StringAttribute{
				Required:    true,
				Description: "The metalake name. Changing this forces the association to be recreated.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"object_type": schema.StringAttribute{
				Required: true,
				Description: fmt.Sprintf("The metadata object type. One of: %s. VIEW requires Gravitino >= 1.3.1 and SEMANTIC_MODEL and ONTOLOGY require Gravitino >= 2.0.0; they are rejected on an older server with an explicit diagnostic.",
					strings.Join(models.TagObjectTypes, ", ")),
				Validators: []validator.String{
					stringvalidator.OneOf(models.TagObjectTypes...),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"object_full_name": schema.StringAttribute{
				Required: true,
				Description: "The full name of the metadata object relative to the metalake, for example 'my_catalog' for a CATALOG, " +
					"'my_catalog.my_schema' for a SCHEMA, 'my_catalog.my_schema.my_table' for a TABLE and " +
					"'my_catalog.my_schema.my_table.my_column' for a COLUMN. Do not prefix it with the metalake name. Changing this forces the association to be recreated.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"tags": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "The names of the tags to attach directly to the object without a value. Adding and removing entries is applied in place through associateTags. " +
					"Set it to [] to detach every tag this resource manages while keeping the resource. Tags inherited from a parent object are not part of this set. " +
					"A tag that needs an assignment value belongs in assignments, not here.",
			},
			"assignments": schema.SetNestedAttribute{
				Optional: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Required:    true,
							Description: "The tag name. It may not also appear in tags.",
						},
						"value": schema.StringAttribute{
							Required:    true,
							Description: "The assignment value for this tag. It must be one of the tag's allowed_values, and at most 256 characters.",
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
								stringvalidator.LengthAtMost(256),
							},
						},
					},
				},
				Description: "The value-bearing tag assignments to attach directly to the object, each a name/value pair. " +
					"A name may appear in assignments or in tags, not in both. Whenever at least one value is set, the resource sends the Gravitino v2 " +
					"associateTags request (Content-Type application/vnd.gravitino.v2+json); a name-only association keeps the exact v1 request. " +
					"Requires Gravitino >= 2.0.0 and is rejected on an older server with an explicit diagnostic.",
			},
		},
	}
}

// ValidateConfig rejects a tag name that appears both in tags and in
// assignments, which would make the payload ambiguous.
func (r *TagAssociationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config TagAssociationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A value the framework has not resolved yet is validated during apply.
	if !setFullyKnown(config.Tags) || !setFullyKnown(config.Assignments) {
		return
	}

	assignments := assignmentsFromSet(ctx, config.Assignments, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := validateTagAssignments(tfutil.SetToStrings(config.Tags), assignments); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("assignments"), "Invalid tag assignments", err.Error())
	}
}

func (r *TagAssociationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan TagAssociationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := plan.Metalake.ValueString()
	objectType := plan.ObjectType.ValueString()
	objectFullName := plan.ObjectFullName.ValueString()

	tflog.Debug(ctx, "Creating tag association", map[string]interface{}{
		"metalake": metalake, "object_type": objectType, "object_full_name": objectFullName,
	})

	if !r.checkObjectTypeSupported(ctx, objectType, &resp.Diagnostics) {
		return
	}

	names := tfutil.SetToStrings(plan.Tags)
	assignments := assignmentsFromSet(ctx, plan.Assignments, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := validateTagAssignments(names, assignments); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("assignments"), "Invalid tag assignments", err.Error())
		return
	}

	if len(assignments) > 0 {
		if !r.checkTagValuesSupported(&resp.Diagnostics) {
			return
		}
		request := &models.TagValuesAssociateRequest{TagsToAdd: tagValues(tagPairs(names, assignments))}
		if _, err := r.Client.AssociateTagValues(ctx, metalake, objectType, objectFullName, request); err != nil {
			resp.Diagnostics.Append(client.NewResourceError("associating tag values with", objectFullName, err)...)
			return
		}
	} else if len(names) > 0 {
		if _, err := r.Client.AssociateTags(ctx, metalake, objectType, objectFullName, &models.TagsAssociateRequest{TagsToAdd: names}); err != nil {
			resp.Diagnostics.Append(client.NewResourceError("associating tags with", objectFullName, err)...)
			return
		}
	}

	resp.Diagnostics.Append(setTagAssociationState(ctx, &plan, metalake, names, assignments)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Created tag association", map[string]interface{}{
		"metalake": metalake, "object_type": objectType, "object_full_name": objectFullName,
	})
}

func (r *TagAssociationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state TagAssociationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := state.Metalake.ValueString()
	objectType := state.ObjectType.ValueString()
	objectFullName := state.ObjectFullName.ValueString()

	tflog.Debug(ctx, "Reading tag association", map[string]interface{}{
		"metalake": metalake, "object_type": objectType, "object_full_name": objectFullName,
	})

	if !r.checkObjectTypeSupported(ctx, objectType, &resp.Diagnostics) {
		return
	}

	result, err := r.Client.ListTagsForObject(ctx, metalake, objectType, objectFullName)
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading tags of", objectFullName, err)...)
		return
	}

	names := make([]string, 0, len(result.Tags))
	var assignments []tagAssignment
	for _, tag := range result.Tags {
		// Inherited tags cannot be detached at this object; another object owns
		// the association. Keeping them in state would make destroy try to
		// remove them and produce a perpetual diff. Inherited values are
		// reported by the gravitino_object_tags data source instead.
		if tag.Inherited != nil && *tag.Inherited {
			continue
		}
		if len(tag.AssignmentValues) == 0 {
			names = append(names, tag.Name)
			continue
		}
		for _, value := range tag.AssignmentValues {
			assignments = append(assignments, tagAssignment{Name: tag.Name, Value: value})
		}
	}

	resp.Diagnostics.Append(setTagAssociationState(ctx, &state, metalake, names, assignments)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)

	tflog.Debug(ctx, "Read tag association", map[string]interface{}{
		"metalake": metalake, "object_type": objectType, "object_full_name": objectFullName,
	})
}

func (r *TagAssociationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state TagAssociationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := plan.Metalake.ValueString()
	objectType := plan.ObjectType.ValueString()
	objectFullName := plan.ObjectFullName.ValueString()

	tflog.Debug(ctx, "Updating tag association", map[string]interface{}{
		"metalake": metalake, "object_type": objectType, "object_full_name": objectFullName,
	})

	if !r.checkObjectTypeSupported(ctx, objectType, &resp.Diagnostics) {
		return
	}

	currentNames := tfutil.SetToStrings(state.Tags)
	desiredNames := tfutil.SetToStrings(plan.Tags)
	currentAssignments := assignmentsFromSet(ctx, state.Assignments, &resp.Diagnostics)
	desiredAssignments := assignmentsFromSet(ctx, plan.Assignments, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := validateTagAssignments(desiredNames, desiredAssignments); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("assignments"), "Invalid tag assignments", err.Error())
		return
	}

	if len(currentAssignments) == 0 && len(desiredAssignments) == 0 {
		// Name-only association: keep the exact v1 request shape and send the
		// same single diff request as before tag values existed.
		toAdd, toRemove := resourceutil.DiffAssociationNames(currentNames, desiredNames)
		if len(toAdd) > 0 || len(toRemove) > 0 {
			assocReq := &models.TagsAssociateRequest{TagsToAdd: toAdd, TagsToRemove: toRemove}
			if _, err := r.Client.AssociateTags(ctx, metalake, objectType, objectFullName, assocReq); err != nil {
				resp.Diagnostics.Append(client.NewResourceError("updating tags of", objectFullName, err)...)
				return
			}
		}
	} else {
		toAdd, toRemove := diffTagPairs(tagPairs(currentNames, currentAssignments), tagPairs(desiredNames, desiredAssignments))
		if len(toAdd) > 0 || len(toRemove) > 0 {
			if !r.checkTagValuesSupported(&resp.Diagnostics) {
				return
			}
			if err := r.applyTagValueDiff(ctx, metalake, objectType, objectFullName, toAdd, toRemove); err != nil {
				resp.Diagnostics.Append(client.NewResourceError("updating tag values of", objectFullName, err)...)
				return
			}
		}
	}

	resp.Diagnostics.Append(setTagAssociationState(ctx, &plan, metalake, desiredNames, desiredAssignments)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)

	tflog.Debug(ctx, "Updated tag association", map[string]interface{}{
		"metalake": metalake, "object_type": objectType, "object_full_name": objectFullName,
	})
}

func (r *TagAssociationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state TagAssociationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	metalake := state.Metalake.ValueString()
	objectType := state.ObjectType.ValueString()
	objectFullName := state.ObjectFullName.ValueString()

	tflog.Debug(ctx, "Deleting tag association", map[string]interface{}{
		"metalake": metalake, "object_type": objectType, "object_full_name": objectFullName,
	})

	names := tfutil.SetToStrings(state.Tags)
	assignments := assignmentsFromSet(ctx, state.Assignments, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if len(names) == 0 && len(assignments) == 0 {
		tflog.Debug(ctx, "Deleted tag association", map[string]interface{}{
			"metalake": metalake, "object_type": objectType, "object_full_name": objectFullName,
		})
		return
	}

	var err error
	if len(assignments) > 0 && r.Client.CheckMinimumVersion(2, 0, 0, "tag assignment values") == nil {
		// Remove the exact name/value pairs, so a value-bearing assignment is
		// detached rather than left behind.
		request := &models.TagValuesAssociateRequest{TagsToRemove: tagValues(tagPairs(names, assignments))}
		_, err = r.Client.AssociateTagValues(ctx, metalake, objectType, objectFullName, request)
	} else {
		// Name-only, or a server that cannot serve the v2 media type any more:
		// removing by name detaches the whole relation either way.
		names = append(names, assignmentNames(assignments)...)
		_, err = r.Client.AssociateTags(ctx, metalake, objectType, objectFullName, &models.TagsAssociateRequest{TagsToRemove: names})
	}
	if err != nil {
		if client.IsNotFoundError(err) {
			// The object (or one of its tags) is already gone, so the
			// association is gone with it.
			tflog.Debug(ctx, "Tag association already deleted", map[string]interface{}{
				"metalake": metalake, "object_type": objectType, "object_full_name": objectFullName,
			})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting tags of", objectFullName, err)...)
		return
	}

	tflog.Debug(ctx, "Deleted tag association", map[string]interface{}{
		"metalake": metalake, "object_type": objectType, "object_full_name": objectFullName,
	})
}

func (r *TagAssociationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportID(req, resp, 3, "metalake.object_type.object_full_name")
	if !ok {
		return
	}

	metalake, objectType, objectFullName := parts[0], parts[1], parts[2]
	if !slices.Contains(models.TagObjectTypes, objectType) {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			fmt.Sprintf("Unknown object type %q in import ID %q; expected one of: %s.",
				objectType, req.ID, strings.Join(models.TagObjectTypes, ", ")),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), metalake)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("object_type"), objectType)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("object_full_name"), objectFullName)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), resourceutil.AssociationID(metalake, objectType, objectFullName))...)
}

// applyTagValueDiff sends the value-aware diff. A tag whose value changed
// appears on both sides; the server rejects one name added and removed in the
// same request when the value presence differs, so removals go first in that
// case. Without a name overlap the two halves travel in one request.
func (r *TagAssociationResource) applyTagValueDiff(ctx context.Context, metalake, objectType, objectFullName string, toAdd, toRemove []tagAssignment) error {
	if !tagAssignmentNamesOverlap(toAdd, toRemove) {
		request := &models.TagValuesAssociateRequest{
			TagsToAdd:    tagValues(toAdd),
			TagsToRemove: tagValues(toRemove),
		}
		_, err := r.Client.AssociateTagValues(ctx, metalake, objectType, objectFullName, request)
		return err
	}

	if len(toRemove) > 0 {
		request := &models.TagValuesAssociateRequest{TagsToRemove: tagValues(toRemove)}
		if _, err := r.Client.AssociateTagValues(ctx, metalake, objectType, objectFullName, request); err != nil {
			return err
		}
	}
	if len(toAdd) > 0 {
		request := &models.TagValuesAssociateRequest{TagsToAdd: tagValues(toAdd)}
		if _, err := r.Client.AssociateTagValues(ctx, metalake, objectType, objectFullName, request); err != nil {
			return err
		}
	}
	return nil
}

// checkObjectTypeSupported resolves the version-restricted object types (VIEW
// from 1.3.1, SEMANTIC_MODEL and ONTOLOGY from 2.0.0) before any request is
// sent, so an older server answers with an explicit "requires Gravitino >=
// x.y.z" diagnostic instead of an opaque 400.
func (r *TagAssociationResource) checkObjectTypeSupported(ctx context.Context, objectType string, diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMetadataObjectTypeSupported(ctx, objectType); err != nil {
		diags.AddAttributeError(path.Root("object_type"), "Unsupported object_type value", err.Error())
		return false
	}
	return true
}

// checkTagValuesSupported rejects a value-bearing association on a server that
// predates the 2.0.0 tag-values API, naming the required version instead of
// letting the endpoint answer with an opaque 404/415.
func (r *TagAssociationResource) checkTagValuesSupported(diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "tag assignment values"); err != nil {
		diags.AddAttributeError(path.Root("assignments"), "Unsupported assignments", err.Error())
		return false
	}
	return true
}

// tagAssignment is one association in its wire-free form: the tag name plus the
// value it is assigned with. An empty Value means "no value", which is what the
// name-only tags attribute carries.
type tagAssignment struct {
	Name  string
	Value string
}

func assignmentsFromSet(ctx context.Context, value types.Set, diags *diag.Diagnostics) []tagAssignment {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	var entries []TagAssignmentModel
	diags.Append(value.ElementsAs(ctx, &entries, false)...)
	if diags.HasError() {
		return nil
	}

	assignments := make([]tagAssignment, 0, len(entries))
	for _, entry := range entries {
		assignments = append(assignments, tagAssignment{Name: entry.Name.ValueString(), Value: entry.Value.ValueString()})
	}
	return assignments
}

// tagPairs merges the two attributes into the (name, value) pairs the
// association is keyed by.
func tagPairs(names []string, assignments []tagAssignment) []tagAssignment {
	pairs := make([]tagAssignment, 0, len(names)+len(assignments))
	for _, name := range names {
		pairs = append(pairs, tagAssignment{Name: name})
	}
	return append(pairs, assignments...)
}

func assignmentNames(assignments []tagAssignment) []string {
	names := make([]string, 0, len(assignments))
	for _, assignment := range assignments {
		names = append(names, assignment.Name)
	}
	return names
}

// diffTagPairs returns the entries to add and to remove when moving from
// current to desired, matching on the name and the value together so a changed
// value is a removal plus an addition.
func diffTagPairs(current, desired []tagAssignment) (toAdd, toRemove []tagAssignment) {
	currentSet := make(map[tagAssignment]struct{}, len(current))
	for _, pair := range current {
		currentSet[pair] = struct{}{}
	}

	desiredSet := make(map[tagAssignment]struct{}, len(desired))
	for _, pair := range desired {
		desiredSet[pair] = struct{}{}
		if _, ok := currentSet[pair]; !ok {
			toAdd = append(toAdd, pair)
		}
	}

	for _, pair := range current {
		if _, ok := desiredSet[pair]; !ok {
			toRemove = append(toRemove, pair)
		}
	}

	return toAdd, toRemove
}

// tagValues renders pairs as the TagValue entries of the v2 request; a pair
// without a value omits the value field, exactly as the spec's example does.
func tagValues(pairs []tagAssignment) []models.TagValue {
	if len(pairs) == 0 {
		return nil
	}
	values := make([]models.TagValue, 0, len(pairs))
	for _, pair := range pairs {
		value := pair.Value
		var valuePtr *string
		if value != "" {
			valuePtr = &value
		}
		values = append(values, models.TagValue{Name: pair.Name, Value: valuePtr})
	}
	return values
}

func tagAssignmentNamesOverlap(left, right []tagAssignment) bool {
	names := make(map[string]struct{}, len(left))
	for _, pair := range left {
		names[pair.Name] = struct{}{}
	}
	for _, pair := range right {
		if _, ok := names[pair.Name]; ok {
			return true
		}
	}
	return false
}

// validateTagAssignments keeps the two attributes disjoint and each assignment
// value non-empty, so the payload is never ambiguous.
func validateTagAssignments(names []string, assignments []tagAssignment) error {
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		seen[name] = struct{}{}
	}

	for _, assignment := range assignments {
		if assignment.Value == "" {
			return fmt.Errorf("assignment for tag %q has an empty value; put a tag without a value in the tags attribute instead", assignment.Name)
		}
		if _, ok := seen[assignment.Name]; ok {
			return fmt.Errorf("tag %q appears in both tags and assignments; use exactly one of them", assignment.Name)
		}
		seen[assignment.Name] = struct{}{}
	}
	return nil
}

func setFullyKnown(value types.Set) bool {
	if value.IsUnknown() {
		return false
	}
	if value.IsNull() {
		return true
	}
	for _, element := range value.Elements() {
		if element.IsUnknown() {
			return false
		}
		if object, ok := element.(types.Object); ok {
			for _, attribute := range object.Attributes() {
				if attribute.IsUnknown() {
					return false
				}
			}
		}
	}
	return true
}

func setTagAssociationState(ctx context.Context, model *TagAssociationResourceModel, metalake string, names []string, assignments []tagAssignment) diag.Diagnostics {
	model.Metalake = types.StringValue(metalake)
	model.ID = types.StringValue(resourceutil.AssociationID(metalake, model.ObjectType.ValueString(), model.ObjectFullName.ValueString()))

	var diags diag.Diagnostics

	tags, tagDiags := tfutil.StringsToSet(names)
	diags.Append(tagDiags...)
	if !diags.HasError() {
		model.Tags = tags
	}

	previous := model.Assignments
	assignmentsSet, assignmentDiags := tagAssignmentsToSet(ctx, assignments, previous)
	diags.Append(assignmentDiags...)
	if !diags.HasError() {
		model.Assignments = assignmentsSet
	}

	return diags
}

// tagAssignmentsToSet maps the server assignments onto a Terraform set. The
// previous value decides between null and [] when there is nothing to report, so
// an omitted attribute stays null and an explicitly empty one stays empty
// instead of producing a diff after every apply.
func tagAssignmentsToSet(ctx context.Context, assignments []tagAssignment, previous types.Set) (types.Set, diag.Diagnostics) {
	objectType := types.ObjectType{AttrTypes: TagAssignmentAttrTypes}

	if len(assignments) == 0 {
		if previous.IsNull() || previous.IsUnknown() {
			return types.SetNull(objectType), nil
		}
		return types.SetValue(objectType, []attr.Value{})
	}

	entries := make([]TagAssignmentModel, 0, len(assignments))
	for _, assignment := range assignments {
		entries = append(entries, TagAssignmentModel{
			Name:  types.StringValue(assignment.Name),
			Value: types.StringValue(assignment.Value),
		})
	}
	return types.SetValueFrom(ctx, objectType, entries)
}
