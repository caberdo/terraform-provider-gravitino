package kb_article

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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &KbArticleResource{}
var _ resource.ResourceWithImportState = &KbArticleResource{}
var _ resource.ResourceWithConfigure = &KbArticleResource{}

// KbArticleResource manages a Gravitino knowledge base article.
type KbArticleResource struct {
	providerbase.Resource
}

// NewKbArticleResource returns a new gravitino_kb_article resource.
func NewKbArticleResource() resource.Resource {
	return &KbArticleResource{}
}

func (r *KbArticleResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "gravitino_kb_article"
}

func (r *KbArticleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Gravitino knowledge base article and its governing domain, term and asset " +
			"bindings. Requires Gravitino >= 2.0.0, which introduced the knowledge base API.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Compound identifier in the format `metalake.article`.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"metalake": schema.StringAttribute{
				Description: "The metalake name.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The immutable article name. When omitted Gravitino generates a name from the title. " +
					"Changing the name replaces the article, because the API has no rename operation.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"title": schema.StringAttribute{
				Description: "The article title, at most 512 Unicode code points after trimming.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 512),
				},
			},
			"body": schema.SingleNestedAttribute{
				Description: "The article body. `content` is stored verbatim: Markdown source or sanitized HTML, " +
					"never a JSON-encoded string.",
				Required: true,
				Attributes: map[string]schema.Attribute{
					"format": schema.StringAttribute{
						Description: "The body format: `MARKDOWN` or `HTML`.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.OneOf(models.ArticleFormats...),
						},
					},
					"content": schema.StringAttribute{
						Description: "The Markdown source or sanitized HTML. The server's configurable UTF-8 byte limit defaults to 1 MiB.",
						Required:    true,
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
						},
					},
				},
			},
			"status": schema.StringAttribute{
				Description: "The article status: `DRAFT`, `PUBLISHED` or `DEPRECATED`. Defaults to `PUBLISHED`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(models.ArticleStatusPublished),
				Validators: []validator.String{
					stringvalidator.OneOf(models.ArticleStatuses...),
				},
			},
			"domains": schema.SetAttribute{
				Description: "The single governing domain of the article. An empty set moves the article to General. " +
					"Shrinking the set sends the documented `DELETE .../domains/{domain}` request; growing it uses `updateDomains`.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Set{
					setvalidator.SizeAtMost(1),
				},
			},
			"terms": schema.SetAttribute{
				Description: "Names of the approved glossary terms bound to the article.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			"objects": schema.ListNestedAttribute{
				Description: "Assets bound to the article. The service reads bindings in stable binding order.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Description: "The asset type: `CATALOG`, `SCHEMA`, `TABLE`, `VIEW`, `FILESET`, `TOPIC`, `MODEL`, `SEMANTIC_MODEL` or `COLUMN`.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.OneOf(models.ArticleObjectTypes...),
							},
						},
						"namespace": schema.ListAttribute{
							Description: "The asset namespace from outermost to innermost: empty for a catalog, one component for a schema, two for a schema child and three for a table column.",
							Required:    true,
							ElementType: types.StringType,
							Validators: []validator.List{
								listvalidator.SizeAtMost(3),
							},
						},
						"name": schema.StringAttribute{
							Description: "The asset name. Dots are literal.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.LengthAtLeast(1),
							},
						},
					},
				},
			},
			"comment": schema.StringAttribute{
				Description: "A short comment, at most 256 characters.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(256),
				},
			},
			"synonyms": schema.SetAttribute{
				Description: "Search synonyms, at most 20 distinct entries of at most 128 characters each.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Set{
					setvalidator.SizeAtMost(20),
				},
			},
			"source_reference": schema.StringAttribute{
				Description: "An optional source reference, at most 1024 characters.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(1024),
				},
			},
			"properties": schema.MapAttribute{
				Description: "Key-value properties of the article.",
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
			"owner": schema.SingleNestedAttribute{
				Description: "The current direct owner, or null when there is none.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					"name": schema.StringAttribute{
						Description: "The owner name.",
						Computed:    true,
					},
					"type": schema.StringAttribute{
						Description: "The owner type: `USER` or `GROUP`.",
						Computed:    true,
					},
				},
			},
			"audit": schema.ObjectAttribute{
				Description:    "Audit information for the article.",
				Computed:       true,
				AttributeTypes: models.AuditAttrTypes,
			},
			"revision_token": schema.StringAttribute{
				Description: "Opaque token identifying the article revision that the body was read from.",
				Computed:    true,
			},
		},
	}
}

// checkServerVersion rejects a server that predates Gravitino 2.0.0, which
// introduced the knowledge base API. An unknown version stays permissive,
// matching client.AtLeast.
func (r *KbArticleResource) checkServerVersion(diags *diag.Diagnostics) bool {
	if err := r.Client.CheckMinimumVersion(2, 0, 0, "the gravitino_kb_article resource"); err != nil {
		diags.AddError("Gravitino 2.0.0 or newer required", err.Error())
		return false
	}
	return true
}

func (r *KbArticleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan models.KbArticleResourceTFModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	tflog.Debug(ctx, "Creating knowledge base article", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "name": plan.Name.ValueString()})

	body := models.ArticleBodyFromObject(ctx, plan.Body, &resp.Diagnostics)
	if body == nil {
		if !resp.Diagnostics.HasError() {
			resp.Diagnostics.AddAttributeError(path.Root("body"), "Unknown article body", "The article body must be known before the article can be created.")
		}
		return
	}

	createReq := &models.ArticleCreateRequest{
		Name:            knownString(plan.Name),
		Title:           plan.Title.ValueString(),
		Body:            models.ArticleBodyToAPI(body),
		Status:          knownString(plan.Status),
		Comment:         knownString(plan.Comment),
		SourceReference: knownString(plan.SourceReference),
		Synonyms:        tfutil.SetToStrings(plan.Synonyms),
		Properties:      tfutil.StringMap(ctx, plan.Properties, &resp.Diagnostics),
	}
	if !plan.Domains.IsUnknown() {
		createReq.Domains = tfutil.SetToStrings(plan.Domains)
	}
	if !plan.Terms.IsUnknown() {
		createReq.Terms = tfutil.SetToStrings(plan.Terms)
	}
	if !plan.Objects.IsUnknown() {
		createReq.Objects = models.ArticleObjectsToAPI(models.ArticleObjectsFromList(ctx, plan.Objects, &resp.Diagnostics))
	}
	if resp.Diagnostics.HasError() {
		return
	}

	articleResp, err := r.Client.CreateKnowledgeBaseArticle(ctx, plan.Metalake.ValueString(), createReq)
	if err != nil {
		resp.Diagnostics.Append(client.NewResourceError("creating knowledge base article", plan.Name.ValueString(), err)...)
		return
	}

	r.articleToState(ctx, &plan, &articleResp.Article, false, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "Created knowledge base article", map[string]interface{}{"metalake": plan.Metalake.ValueString(), "name": plan.Name.ValueString()})
}

func (r *KbArticleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state models.KbArticleResourceTFModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	tflog.Debug(ctx, "Reading knowledge base article", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})

	articleResp, err := r.Client.GetKnowledgeBaseArticle(ctx, state.Metalake.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading knowledge base article", state.Name.ValueString(), err)...)
		return
	}

	contentResp, err := r.Client.GetKnowledgeBaseArticleContent(ctx, state.Metalake.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("reading knowledge base article body", state.Name.ValueString(), err)...)
		return
	}

	r.articleToState(ctx, &state, &articleResp.Article, true, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	body := models.ArticleBodyToTFSDK(contentResp.Body)
	state.Body = models.ArticleBodyToObject(ctx, body, &resp.Diagnostics)
	state.RevisionToken = types.StringValue(contentResp.RevisionToken)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)

	tflog.Debug(ctx, "Read knowledge base article", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})
}

func (r *KbArticleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state models.KbArticleResourceTFModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !r.checkServerVersion(&resp.Diagnostics) {
		return
	}

	tflog.Debug(ctx, "Updating knowledge base article", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})

	updates := r.buildUpdates(ctx, plan, state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// A shrinking domain set is detached through the documented DELETE
	// endpoint, which moves the article to General. This must happen before the
	// PUT so that a replacement (A -> B) detaches A and then sets B.
	if !plan.Domains.IsUnknown() {
		oldDomains := tfutil.SetToStrings(state.Domains)
		newDomains := tfutil.SetToStrings(plan.Domains)
		for _, domain := range oldDomains {
			if containsString(newDomains, domain) {
				continue
			}
			if err := r.Client.DetachKnowledgeBaseArticleFromDomain(ctx, state.Metalake.ValueString(), state.Name.ValueString(), domain); err != nil {
				resp.Diagnostics.Append(client.NewResourceError("detaching knowledge base article from domain", state.Name.ValueString(), err)...)
				return
			}
		}
	}

	var article *models.ArticleMetadata
	if len(updates) > 0 {
		articleResp, err := r.Client.UpdateKnowledgeBaseArticle(ctx, state.Metalake.ValueString(), state.Name.ValueString(), &models.ArticleUpdatesRequest{Updates: updates})
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("updating knowledge base article", state.Name.ValueString(), err)...)
			return
		}
		article = &articleResp.Article
	} else {
		// No update operation was needed. A detach already advanced the
		// revision, so read the metadata back; otherwise this still refreshes
		// the computed owner, audit and revision fields.
		articleResp, err := r.Client.GetKnowledgeBaseArticle(ctx, state.Metalake.ValueString(), state.Name.ValueString())
		if err != nil {
			resp.Diagnostics.Append(client.NewResourceError("reading knowledge base article after update", state.Name.ValueString(), err)...)
			return
		}
		article = &articleResp.Article
	}

	r.articleToState(ctx, &plan, article, false, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)

	tflog.Debug(ctx, "Updated knowledge base article", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})
}

// buildUpdates compares the plan with the state and returns the updateTitle,
// updateBody, updateStatus, updateComment, updateSynonyms,
// updateSourceReference, setProperty/removeProperty, addTerms/removeTerms,
// addObjects/removeObjects and grown updateDomains operations the API supports.
func (r *KbArticleResource) buildUpdates(ctx context.Context, plan, state models.KbArticleResourceTFModel, diags *diag.Diagnostics) []interface{} {
	var updates []interface{}

	if !plan.Title.IsUnknown() && !plan.Title.Equal(state.Title) {
		updates = append(updates, models.NewUpdateArticleTitleRequest(plan.Title.ValueString()))
	}

	if !plan.Body.IsUnknown() && !plan.Body.Equal(state.Body) {
		body := models.ArticleBodyFromObject(ctx, plan.Body, diags)
		if diags.HasError() {
			return nil
		}
		if body != nil {
			updates = append(updates, models.NewUpdateArticleBodyRequest(models.ArticleBodyToAPI(body)))
		}
	}

	if !plan.Status.IsUnknown() && !plan.Status.Equal(state.Status) {
		updates = append(updates, models.NewUpdateArticleStatusRequest(plan.Status.ValueString()))
	}

	if comment, changed := changedString(plan.Comment, state.Comment); changed {
		updates = append(updates, models.NewUpdateArticleCommentRequest(comment))
	}

	if !plan.Synonyms.IsUnknown() && !plan.Synonyms.Equal(state.Synonyms) {
		updates = append(updates, models.NewUpdateArticleSynonymsRequest(tfutil.SetToStrings(plan.Synonyms)))
	}

	if sourceReference, changed := changedString(plan.SourceReference, state.SourceReference); changed {
		updates = append(updates, models.NewUpdateArticleSourceReferenceRequest(sourceReference))
	}

	if !plan.Properties.IsUnknown() && !state.Properties.IsUnknown() && !plan.Properties.Equal(state.Properties) {
		oldProps := tfutil.StringMap(ctx, state.Properties, diags)
		newProps := tfutil.StringMap(ctx, plan.Properties, diags)
		if diags.HasError() {
			return nil
		}
		for _, key := range sortedKeys(oldProps) {
			if _, exists := newProps[key]; !exists {
				updates = append(updates, models.NewRemoveArticlePropertyRequest(key))
			}
		}
		for _, key := range sortedKeys(newProps) {
			if oldValue, exists := oldProps[key]; !exists || oldValue != newProps[key] {
				updates = append(updates, models.NewSetArticlePropertyRequest(key, newProps[key]))
			}
		}
	}

	if !plan.Terms.IsUnknown() && !state.Terms.IsUnknown() && !plan.Terms.Equal(state.Terms) {
		added, removed := diffStringSets(tfutil.SetToStrings(state.Terms), tfutil.SetToStrings(plan.Terms))
		if len(added) > 0 {
			updates = append(updates, models.NewAddArticleTermsRequest(added))
		}
		if len(removed) > 0 {
			updates = append(updates, models.NewRemoveArticleTermsRequest(removed))
		}
	}

	if !plan.Objects.IsUnknown() && !state.Objects.IsUnknown() && !plan.Objects.Equal(state.Objects) {
		oldObjects := models.ArticleObjectsToAPI(models.ArticleObjectsFromList(ctx, state.Objects, diags))
		newObjects := models.ArticleObjectsToAPI(models.ArticleObjectsFromList(ctx, plan.Objects, diags))
		if diags.HasError() {
			return nil
		}
		added, removed := diffArticleObjects(oldObjects, newObjects)
		if len(added) > 0 {
			updates = append(updates, models.NewAddArticleObjectsRequest(added))
		}
		if len(removed) > 0 {
			updates = append(updates, models.NewRemoveArticleObjectsRequest(removed))
		}
	}

	if !plan.Domains.IsUnknown() {
		oldDomains := tfutil.SetToStrings(state.Domains)
		newDomains := tfutil.SetToStrings(plan.Domains)
		if grewStringSet(oldDomains, newDomains) {
			updates = append(updates, models.NewUpdateArticleDomainsRequest(newDomains))
		}
	}

	return updates
}

func (r *KbArticleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state models.KbArticleResourceTFModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting knowledge base article", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})

	result, err := r.Client.DropKnowledgeBaseArticle(ctx, state.Metalake.ValueString(), state.Name.ValueString())
	if err != nil {
		if client.IsNotFoundError(err) {
			tflog.Debug(ctx, "Knowledge base article already deleted", map[string]interface{}{"name": state.Name.ValueString()})
			return
		}
		resp.Diagnostics.Append(client.NewResourceError("deleting knowledge base article", state.Name.ValueString(), err)...)
		return
	}
	if !result.Dropped {
		tflog.Debug(ctx, "Knowledge base article was already gone", map[string]interface{}{"name": state.Name.ValueString()})
		return
	}

	tflog.Debug(ctx, "Deleted knowledge base article", map[string]interface{}{"metalake": state.Metalake.ValueString(), "name": state.Name.ValueString()})
}

func (r *KbArticleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := resourceutil.SplitImportIDExact(req, resp, 2, "metalake.article")
	if !ok {
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("metalake"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// articleToState writes the article metadata into the model. refresh is true on
// a Read and false during Create/Update: in apply mode the planned values of
// fields the server may normalise are kept, because a differing applied value
// fails with "Provider produced inconsistent result after apply".
func (r *KbArticleResource) articleToState(ctx context.Context, model *models.KbArticleResourceTFModel, article *models.ArticleMetadata, refresh bool, diags *diag.Diagnostics) {
	model.Name = types.StringValue(article.Name)
	if refresh || model.Title.IsNull() || model.Title.IsUnknown() {
		model.Title = types.StringValue(article.Title)
	}
	model.Status = types.StringValue(article.Status)
	model.Domains = stringSetValue(article.Domains)
	model.Synonyms = stringSetValue(article.Synonyms)
	model.Comment = stringFromResponse(article.Comment, model.Comment)
	model.SourceReference = stringFromResponse(article.SourceReference, model.SourceReference)
	model.Properties = propertiesToState(ctx, article.Properties, model.Properties, refresh, diags)
	model.Owner = models.ArticleOwnerToObject(ctx, article.Owner, diags)
	model.RevisionToken = types.StringValue(article.RevisionToken)
	model.ID = types.StringValue(fmt.Sprintf("%s.%s", model.Metalake.ValueString(), article.Name))

	bindings, err := r.articleBindings(ctx, model.Metalake.ValueString(), article)
	if err != nil {
		diags.Append(client.NewResourceError("reading knowledge base article bindings", article.Name, err)...)
		return
	}
	model.Terms = stringSetValue(models.ArticleTermNames(bindings.terms))
	model.Objects = models.ArticleObjectsToList(ctx, models.ArticleObjectsToTFSDK(bindings.objects), diags)

	auditObj, auditDiags := models.AuditToObjectValue(ctx, article.Audit)
	diags.Append(auditDiags...)
	model.Audit = auditObj
}

// articleBindings returns the complete term and asset bindings. The metadata
// response only carries a bounded preview, so a preview flagged with hasMore is
// followed through the paginated binding endpoints.
func (r *KbArticleResource) articleBindings(ctx context.Context, metalake string, article *models.ArticleMetadata) (articleBindings, error) {
	bindings := articleBindings{
		terms:   article.Terms,
		objects: article.Objects,
	}
	if article.TermsHasMore {
		terms, err := r.Client.ListAllKnowledgeBaseArticleTerms(ctx, metalake, article.Name)
		if err != nil {
			return articleBindings{}, err
		}
		bindings.terms = terms
	}
	if article.ObjectsHasMore {
		objects, err := r.Client.ListAllKnowledgeBaseArticleObjects(ctx, metalake, article.Name)
		if err != nil {
			return articleBindings{}, err
		}
		bindings.objects = objects
	}
	return bindings, nil
}

type articleBindings struct {
	terms   []models.ArticleTerm
	objects []models.ArticleObjectIdentifier
}

// knownString returns the configured string, or the empty string when the value
// is null or unknown.
func knownString(value types.String) string {
	if value.IsNull() || value.IsUnknown() {
		return ""
	}
	return value.ValueString()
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
// may add server-owned keys and a differing applied value would fail.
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

// stringSetValue encodes a string slice as a known set, so state never carries
// an unknown value after apply.
func stringSetValue(values []string) types.Set {
	if values == nil {
		values = []string{}
	}
	return types.SetValueMust(types.StringType, stringAttrValues(values))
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

// containsString reports whether values contains value.
func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// grewStringSet reports whether newValues adds a value that oldValues did not
// have.
func grewStringSet(oldValues, newValues []string) bool {
	for _, value := range newValues {
		if !containsString(oldValues, value) {
			return true
		}
	}
	return false
}

// diffStringSets returns the values added to and removed from a string set.
func diffStringSets(oldValues, newValues []string) (added, removed []string) {
	for _, value := range newValues {
		if !containsString(oldValues, value) {
			added = append(added, value)
		}
	}
	for _, value := range oldValues {
		if !containsString(newValues, value) {
			removed = append(removed, value)
		}
	}
	return added, removed
}

// diffArticleObjects returns the bindings added to and removed from an article,
// comparing them by type, namespace and name.
func diffArticleObjects(oldObjects, newObjects []models.ArticleObjectIdentifier) (added, removed []models.ArticleObjectIdentifier) {
	oldKeys := make(map[string]struct{}, len(oldObjects))
	for _, object := range oldObjects {
		oldKeys[models.ArticleObjectKey(object)] = struct{}{}
	}
	newKeys := make(map[string]struct{}, len(newObjects))
	for _, object := range newObjects {
		newKeys[models.ArticleObjectKey(object)] = struct{}{}
	}
	for _, object := range newObjects {
		if _, exists := oldKeys[models.ArticleObjectKey(object)]; !exists {
			added = append(added, object)
		}
	}
	for _, object := range oldObjects {
		if _, exists := newKeys[models.ArticleObjectKey(object)]; !exists {
			removed = append(removed, object)
		}
	}
	return added, removed
}

// stringAttrValues converts a string slice into framework attribute values.
func stringAttrValues(values []string) []attr.Value {
	result := make([]attr.Value, 0, len(values))
	for _, value := range values {
		result = append(result, types.StringValue(value))
	}
	return result
}
