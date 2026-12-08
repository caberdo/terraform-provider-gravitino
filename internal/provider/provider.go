package provider

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gravitino/terraform-provider-gravitino/internal/client"
	"github.com/gravitino/terraform-provider-gravitino/internal/client/auth"
	dsauthentication "github.com/gravitino/terraform-provider-gravitino/internal/datasources/authentication"
	dscatalog "github.com/gravitino/terraform-provider-gravitino/internal/datasources/catalog"
	dscredential "github.com/gravitino/terraform-provider-gravitino/internal/datasources/credential"
	dsdomain "github.com/gravitino/terraform-provider-gravitino/internal/datasources/domain"
	dsfileset "github.com/gravitino/terraform-provider-gravitino/internal/datasources/fileset"
	dsfunction "github.com/gravitino/terraform-provider-gravitino/internal/datasources/function"
	dsgroup "github.com/gravitino/terraform-provider-gravitino/internal/datasources/group"
	dshealth "github.com/gravitino/terraform-provider-gravitino/internal/datasources/health"
	dsicebergrest "github.com/gravitino/terraform-provider-gravitino/internal/datasources/iceberg_rest_service"
	dsidpgroup "github.com/gravitino/terraform-provider-gravitino/internal/datasources/idp_group"
	dsidpuser "github.com/gravitino/terraform-provider-gravitino/internal/datasources/idp_user"
	dsjob "github.com/gravitino/terraform-provider-gravitino/internal/datasources/job"
	dsjobtemplate "github.com/gravitino/terraform-provider-gravitino/internal/datasources/job_template"
	dskbarticle "github.com/gravitino/terraform-provider-gravitino/internal/datasources/kb_article"
	dsmetalake "github.com/gravitino/terraform-provider-gravitino/internal/datasources/metalake"
	dsmodel "github.com/gravitino/terraform-provider-gravitino/internal/datasources/model"
	dsmodelversion "github.com/gravitino/terraform-provider-gravitino/internal/datasources/model_version"
	dsontology "github.com/gravitino/terraform-provider-gravitino/internal/datasources/ontology"
	dsontologymapping "github.com/gravitino/terraform-provider-gravitino/internal/datasources/ontology_mapping"
	dsowner "github.com/gravitino/terraform-provider-gravitino/internal/datasources/owner"
	dspartition "github.com/gravitino/terraform-provider-gravitino/internal/datasources/partition"
	dspolicy "github.com/gravitino/terraform-provider-gravitino/internal/datasources/policy"
	dsrole "github.com/gravitino/terraform-provider-gravitino/internal/datasources/role"
	dsschema "github.com/gravitino/terraform-provider-gravitino/internal/datasources/schema"
	dssecretproviders "github.com/gravitino/terraform-provider-gravitino/internal/datasources/secret_providers"
	dssecrets "github.com/gravitino/terraform-provider-gravitino/internal/datasources/secrets"
	dssemanticmodel "github.com/gravitino/terraform-provider-gravitino/internal/datasources/semantic_model"
	dsstatistics "github.com/gravitino/terraform-provider-gravitino/internal/datasources/statistics"
	dstable "github.com/gravitino/terraform-provider-gravitino/internal/datasources/table"
	dstag "github.com/gravitino/terraform-provider-gravitino/internal/datasources/tag"
	dsterm "github.com/gravitino/terraform-provider-gravitino/internal/datasources/term"
	dstopic "github.com/gravitino/terraform-provider-gravitino/internal/datasources/topic"
	dsuser "github.com/gravitino/terraform-provider-gravitino/internal/datasources/user"
	dsview "github.com/gravitino/terraform-provider-gravitino/internal/datasources/view"
	"github.com/gravitino/terraform-provider-gravitino/internal/models"
	rscatalog "github.com/gravitino/terraform-provider-gravitino/internal/resources/catalog"
	rsdomain "github.com/gravitino/terraform-provider-gravitino/internal/resources/domain"
	rsfileset "github.com/gravitino/terraform-provider-gravitino/internal/resources/fileset"
	rsfunction "github.com/gravitino/terraform-provider-gravitino/internal/resources/function"
	rsgroup "github.com/gravitino/terraform-provider-gravitino/internal/resources/group"
	rsidpgroup "github.com/gravitino/terraform-provider-gravitino/internal/resources/idp_group"
	rsidpuser "github.com/gravitino/terraform-provider-gravitino/internal/resources/idp_user"
	rsjob "github.com/gravitino/terraform-provider-gravitino/internal/resources/job"
	rsjobtemplate "github.com/gravitino/terraform-provider-gravitino/internal/resources/job_template"
	rskbarticle "github.com/gravitino/terraform-provider-gravitino/internal/resources/kb_article"
	rsmetalake "github.com/gravitino/terraform-provider-gravitino/internal/resources/metalake"
	rsmodel "github.com/gravitino/terraform-provider-gravitino/internal/resources/model"
	rsmodelversion "github.com/gravitino/terraform-provider-gravitino/internal/resources/model_version"
	rsontology "github.com/gravitino/terraform-provider-gravitino/internal/resources/ontology"
	rsontologymapping "github.com/gravitino/terraform-provider-gravitino/internal/resources/ontology_mapping"
	rsowner "github.com/gravitino/terraform-provider-gravitino/internal/resources/owner"
	rspartition "github.com/gravitino/terraform-provider-gravitino/internal/resources/partition"
	rspolicy "github.com/gravitino/terraform-provider-gravitino/internal/resources/policy"
	rsrole "github.com/gravitino/terraform-provider-gravitino/internal/resources/role"
	rsschema "github.com/gravitino/terraform-provider-gravitino/internal/resources/schema"
	rssemanticmodel "github.com/gravitino/terraform-provider-gravitino/internal/resources/semantic_model"
	rsstatistics "github.com/gravitino/terraform-provider-gravitino/internal/resources/statistics"
	rstable "github.com/gravitino/terraform-provider-gravitino/internal/resources/table"
	rstag "github.com/gravitino/terraform-provider-gravitino/internal/resources/tag"
	rsterm "github.com/gravitino/terraform-provider-gravitino/internal/resources/term"
	rstopic "github.com/gravitino/terraform-provider-gravitino/internal/resources/topic"
	rsuser "github.com/gravitino/terraform-provider-gravitino/internal/resources/user"
	rsview "github.com/gravitino/terraform-provider-gravitino/internal/resources/view"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ provider.Provider = (*GravitinoProvider)(nil)

type GravitinoProvider struct {
	version string
}

type GravitinoProviderModel struct {
	URI     types.String `tfsdk:"uri"`
	Auth    types.String `tfsdk:"auth"`
	Timeout types.String `tfsdk:"timeout"`

	// ActiveRoles narrows every request to the listed Gravitino roles
	// (X-Gravitino-Active-Roles, Gravitino >= 2.0.0).
	ActiveRoles types.Set `tfsdk:"active_roles"`

	// Simple / Basic
	Username types.String `tfsdk:"username"`
	Password types.String `tfsdk:"password"`

	// OAuth static + client credentials
	OAuthToken        types.String `tfsdk:"oauth_token"`
	OAuthClientID     types.String `tfsdk:"oauth_client_id"`
	OAuthClientSecret types.String `tfsdk:"oauth_client_secret"`
	OAuthServerURI    types.String `tfsdk:"oauth_server_uri"`
	OAuthTokenPath    types.String `tfsdk:"oauth_token_path"`
	OAuthScope        types.String `tfsdk:"oauth_scope"`

	// Kerberos
	KerberosPrincipal      types.String `tfsdk:"kerberos_principal"`
	KerberosKeytab         types.String `tfsdk:"kerberos_keytab"`
	KerberosUseTicketCache types.Bool   `tfsdk:"kerberos_use_ticket_cache"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &GravitinoProvider{
			version: version,
		}
	}
}

func (p *GravitinoProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "gravitino"
	resp.Version = p.version
}

func (p *GravitinoProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"uri": schema.StringAttribute{
				Optional:    true,
				Description: "The URI of the Gravitino server. Can also be set via GRAVITINO_URI environment variable.",
			},
			"auth": schema.StringAttribute{
				Optional:    true,
				Description: "Authentication method: 'none', 'simple', 'basic', 'oauth', or 'kerberos'. 'simple' authenticates as the OS user (honouring the GRAVITINO_USER environment variable). Can also be set via GRAVITINO_AUTH environment variable.",
				Validators: []validator.String{
					stringvalidator.OneOf("simple", "basic", "oauth", "kerberos", "none"),
				},
			},
			"timeout": schema.StringAttribute{
				Optional: true,
				Description: "HTTP request timeout as a Go duration string, for example `30s` or `2m`. " +
					"Defaults to `30s`. Can also be set via GRAVITINO_TIMEOUT environment variable.",
				Validators: []validator.String{durationValidator{}},
			},
			"active_roles": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Roles to activate on every Gravitino API request, sent as the " +
					"`X-Gravitino-Active-Roles` header. The server evaluates each request against the " +
					"union of just these roles instead of every role the caller holds, which narrows but " +
					"never widens access; a `DENY` carried by any role still applies. Role names are " +
					"matched exactly and percent-encoded as they are sent, so non-ASCII names, commas " +
					"and a literal `%` are supported. The keyword `ALL` activates every role and `NONE` " +
					"activates none; an unset or empty set sends no header, which the server reads as " +
					"`ALL`. Requires Gravitino >= 2.0.0; configuring it against an older server is a " +
					"configure-time error. This is a per-provider setting: Terraform has no per-resource " +
					"argument for it, so declare a second `provider \"gravitino\"` block with `alias` and " +
					"select it from a resource with `provider = gravitino.<alias>` to vary the active " +
					"roles per resource. Can also be set via the comma-separated GRAVITINO_ACTIVE_ROLES " +
					"environment variable.",
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
				},
			},
			"username": schema.StringAttribute{
				Optional:    true,
				Description: "Username for simple/basic authentication (simple falls back to GRAVITINO_USER). Can also be set via GRAVITINO_USERNAME environment variable.",
			},
			"password": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Password for basic authentication. Can also be set via GRAVITINO_PASSWORD environment variable.",
			},
			"oauth_token": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "OAuth2 bearer token. Can also be set via GRAVITINO_OAUTH_TOKEN environment variable.",
			},
			"oauth_client_id": schema.StringAttribute{
				Optional:    true,
				Description: "OAuth2 client ID for client credentials flow. Can also be set via GRAVITINO_OAUTH_CLIENT_ID environment variable.",
			},
			"oauth_client_secret": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "OAuth2 client secret for client credentials flow. Can also be set via GRAVITINO_OAUTH_CLIENT_SECRET environment variable.",
			},
			"oauth_server_uri": schema.StringAttribute{
				Optional:    true,
				Description: "OAuth2 server URI for client credentials flow. Can also be set via GRAVITINO_OAUTH_SERVER_URI environment variable.",
			},
			"oauth_token_path": schema.StringAttribute{
				Optional:    true,
				Description: "OAuth2 token endpoint path (e.g. /oauth2/token). Can also be set via GRAVITINO_OAUTH_TOKEN_PATH environment variable.",
			},
			"oauth_scope": schema.StringAttribute{
				Optional:    true,
				Description: "OAuth2 scope for client credentials flow. Can also be set via GRAVITINO_OAUTH_SCOPE environment variable.",
			},
			"kerberos_principal": schema.StringAttribute{
				Optional:    true,
				Description: "Kerberos principal (e.g. HTTP/server@REALM). Can also be set via GRAVITINO_KERBEROS_PRINCIPAL environment variable.",
			},
			"kerberos_keytab": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Path to Kerberos keytab file. Can also be set via GRAVITINO_KERBEROS_KEYTAB environment variable.",
			},
			"kerberos_use_ticket_cache": schema.BoolAttribute{
				Optional:    true,
				Description: "Use Kerberos ticket cache instead of keytab. Can also be set via GRAVITINO_KERBEROS_USE_TICKET_CACHE environment variable.",
			},
		},
	}
}

func (p *GravitinoProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config GravitinoProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	uri := os.Getenv("GRAVITINO_URI")
	if !config.URI.IsNull() {
		uri = config.URI.ValueString()
	}
	if uri == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("uri"),
			"Missing Gravitino URI",
			"Set the uri attribute in the provider block or the GRAVITINO_URI environment variable.",
		)
		return
	}

	timeout, err := resolveTimeout(config.Timeout, "GRAVITINO_TIMEOUT")
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("timeout"),
			"Invalid timeout",
			err.Error(),
		)
		return
	}

	authMethod := readConfigString(config.Auth, "GRAVITINO_AUTH")
	activeRoles, err := resolveActiveRoles(ctx, config.ActiveRoles)
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("active_roles"),
			"Invalid active_roles",
			err.Error(),
		)
		return
	}
	username := readConfigString(config.Username, "GRAVITINO_USERNAME")
	password := readConfigString(config.Password, "GRAVITINO_PASSWORD")
	oauthToken := readConfigString(config.OAuthToken, "GRAVITINO_OAUTH_TOKEN")
	oauthClientID := readConfigString(config.OAuthClientID, "GRAVITINO_OAUTH_CLIENT_ID")
	oauthClientSecret := readConfigString(config.OAuthClientSecret, "GRAVITINO_OAUTH_CLIENT_SECRET")
	oauthServerURI := readConfigString(config.OAuthServerURI, "GRAVITINO_OAUTH_SERVER_URI")
	oauthTokenPath := readConfigString(config.OAuthTokenPath, "GRAVITINO_OAUTH_TOKEN_PATH")
	oauthScope := readConfigString(config.OAuthScope, "GRAVITINO_OAUTH_SCOPE")
	kerberosPrincipal := readConfigString(config.KerberosPrincipal, "GRAVITINO_KERBEROS_PRINCIPAL")
	kerberosKeytab := readConfigString(config.KerberosKeytab, "GRAVITINO_KERBEROS_KEYTAB")

	kerberosUseTicketCache := false
	if envVal := os.Getenv("GRAVITINO_KERBEROS_USE_TICKET_CACHE"); envVal != "" {
		parsed, err := strconv.ParseBool(envVal)
		if err != nil {
			resp.Diagnostics.AddAttributeError(
				path.Root("kerberos_use_ticket_cache"),
				"Invalid GRAVITINO_KERBEROS_USE_TICKET_CACHE value",
				fmt.Sprintf("Expected a boolean, got %q.", envVal),
			)
			return
		}
		kerberosUseTicketCache = parsed
	}
	if !config.KerberosUseTicketCache.IsNull() {
		kerberosUseTicketCache = config.KerberosUseTicketCache.ValueBool()
	}

	ap, err := buildAuthProvider(authMethod, username, password, oauthToken,
		oauthClientID, oauthClientSecret, oauthServerURI, oauthTokenPath, oauthScope,
		kerberosPrincipal, kerberosKeytab, kerberosUseTicketCache)
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("auth"),
			"Invalid authentication configuration",
			err.Error(),
		)
		return
	}

	opts := []client.Option{client.WithTimeout(timeout), client.WithUserAgent(p.version)}
	if len(activeRoles) > 0 {
		// The header value is built once here and reused by every request; a
		// second provider block (an alias) is the only way to vary it per
		// resource.
		opts = append(opts, client.WithActiveRoles(activeRoles))
	}

	c, err := client.New(uri, ap, opts...)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create client", err.Error())
		return
	}

	// Version detection is best effort: on failure the client keeps an unknown
	// version. Permissive gates (client.AtLeast, client.SupportsExternalType)
	// then treat version specific features as supported, while fail-closed
	// gates re-probe and reject a restricted value when the version is still
	// unknown. The URI is not logged: it may embed credentials in its userinfo.
	if err := c.DetectServerVersion(ctx); err != nil {
		tflog.Warn(ctx, "Could not detect the Gravitino server version; version-restricted values will be checked again before they are used", map[string]interface{}{
			"error": err.Error(),
		})
	} else {
		tflog.Debug(ctx, "Detected the Gravitino server version", map[string]interface{}{
			"version": c.ServerVersion(),
		})
	}

	// Active roles are a 2.0.0 addition. Resolve the version rather than trusting
	// a failed probe: silently dropping the header on an older server would make
	// a narrowing configuration look effective while it is not.
	if len(activeRoles) > 0 {
		if err := checkActiveRolesSupported(ctx, c); err != nil {
			resp.Diagnostics.AddAttributeError(
				path.Root("active_roles"),
				"Requires Gravitino >= 2.0.0",
				err.Error(),
			)
			return
		}
		tflog.Debug(ctx, "Sending active roles on every Gravitino API request", map[string]interface{}{
			"roles": len(activeRoles),
		})
	}

	resp.DataSourceData = c
	resp.ResourceData = c
}

// checkActiveRolesSupported fails closed when the server cannot be proven to be
// Gravitino 2.0.0 or newer: the X-Gravitino-Active-Roles header only changes
// authorization decisions from that release on, and a server of unknown version
// must not be assumed to honour a narrowing the operator asked for.
func checkActiveRolesSupported(ctx context.Context, c *client.Client) error {
	version, err := c.ResolveServerVersion(ctx)
	if err != nil {
		return fmt.Errorf("cannot verify that the server supports active_roles: %w", err)
	}
	if !models.ServerVersionAtLeast(version, 2, 0, 0) {
		return fmt.Errorf("active_roles sends the %s header, which Gravitino added in 2.0.0, "+
			"but the server reports version %q. Remove active_roles or upgrade the server",
			client.ActiveRolesHeader, version)
	}
	return nil
}

// resolveActiveRoles reads the active_roles set, falling back to the
// comma-separated GRAVITINO_ACTIVE_ROLES environment variable. Blank entries
// are dropped: an empty set means "send no header", not "send an empty name".
func resolveActiveRoles(ctx context.Context, value types.Set) ([]string, error) {
	if !value.IsNull() && !value.IsUnknown() {
		var roles []string
		if diags := value.ElementsAs(ctx, &roles, false); diags.HasError() {
			return nil, fmt.Errorf("cannot read the configured roles: %v", diags)
		}
		return compactRoles(roles), nil
	}

	return compactRoles(strings.Split(os.Getenv("GRAVITINO_ACTIVE_ROLES"), ",")), nil
}

func compactRoles(roles []string) []string {
	compacted := make([]string, 0, len(roles))
	for _, role := range roles {
		if role = strings.TrimSpace(role); role != "" {
			compacted = append(compacted, role)
		}
	}
	return compacted
}

func readConfigString(val types.String, envVar string) string {
	if !val.IsNull() {
		return val.ValueString()
	}
	return os.Getenv(envVar)
}

// resolveTimeout parses the provider's timeout attribute, falling back to
// GRAVITINO_TIMEOUT and then to the client default, so the documented number
// and the one the client uses cannot drift.
func resolveTimeout(value types.String, envVar string) (time.Duration, error) {
	raw := readConfigString(value, envVar)
	if raw == "" {
		return client.DefaultTimeout, nil
	}

	timeout, err := time.ParseDuration(raw)
	if err != nil || timeout <= 0 {
		return 0, fmt.Errorf("expected a positive Go duration such as \"30s\" or \"2m\", got %q", raw)
	}
	return timeout, nil
}

// durationValidator rejects a malformed timeout during plan, before Configure
// would fail the apply.
type durationValidator struct{}

func (durationValidator) Description(_ context.Context) string {
	return "value must be a positive Go duration such as \"30s\" or \"2m\""
}

func (v durationValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (durationValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	raw := req.ConfigValue.ValueString()
	if timeout, err := time.ParseDuration(raw); err != nil || timeout <= 0 {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid timeout",
			fmt.Sprintf("Expected a positive Go duration such as \"30s\" or \"2m\", got %q.", raw),
		)
	}
}

// NewClientFromEnv builds a client for uri using the authentication configured
// through the GRAVITINO_* environment variables. The live acceptance pre-check
// uses it so it authenticates exactly like the provider does, instead of probing
// anonymously against a server that requires authentication.
func NewClientFromEnv(uri string) (*client.Client, error) {
	ap, err := buildAuthProvider(
		os.Getenv("GRAVITINO_AUTH"),
		os.Getenv("GRAVITINO_USERNAME"),
		os.Getenv("GRAVITINO_PASSWORD"),
		os.Getenv("GRAVITINO_OAUTH_TOKEN"),
		os.Getenv("GRAVITINO_OAUTH_CLIENT_ID"),
		os.Getenv("GRAVITINO_OAUTH_CLIENT_SECRET"),
		os.Getenv("GRAVITINO_OAUTH_SERVER_URI"),
		os.Getenv("GRAVITINO_OAUTH_TOKEN_PATH"),
		os.Getenv("GRAVITINO_OAUTH_SCOPE"),
		os.Getenv("GRAVITINO_KERBEROS_PRINCIPAL"),
		os.Getenv("GRAVITINO_KERBEROS_KEYTAB"),
		envBool("GRAVITINO_KERBEROS_USE_TICKET_CACHE"),
	)
	if err != nil {
		return nil, err
	}
	timeout, err := resolveTimeout(types.StringNull(), "GRAVITINO_TIMEOUT")
	if err != nil {
		return nil, err
	}
	opts := []client.Option{client.WithTimeout(timeout)}
	if roles := compactRoles(strings.Split(os.Getenv("GRAVITINO_ACTIVE_ROLES"), ",")); len(roles) > 0 {
		opts = append(opts, client.WithActiveRoles(roles))
	}
	return client.New(uri, ap, opts...)
}

func envBool(name string) bool {
	val, err := strconv.ParseBool(os.Getenv(name))
	return err == nil && val
}

func buildAuthProvider(authMethod, username, password, oauthToken, oauthClientID, oauthClientSecret, oauthServerURI, oauthTokenPath, oauthScope, kerberosPrincipal, kerberosKeytab string, kerberosUseTicketCache bool) (auth.AuthProvider, error) {
	switch authMethod {
	case "", "none":
		return nil, nil
	case "simple":
		return auth.NewSimpleProvider(username), nil
	case "basic":
		if username == "" {
			return nil, fmt.Errorf("username is required for basic authentication")
		}
		return auth.NewBasicProvider(username, password), nil
	case "oauth":
		if oauthToken != "" {
			return auth.NewOAuthStaticProvider(oauthToken), nil
		}
		if oauthClientID != "" && oauthClientSecret != "" && oauthServerURI != "" && oauthTokenPath != "" {
			return auth.NewOAuthCredentialsProvider(oauthClientID, oauthClientSecret, oauthServerURI, oauthTokenPath, oauthScope), nil
		}
		return nil, fmt.Errorf("oauth requires either oauth_token (static) or oauth_client_id + oauth_client_secret + oauth_server_uri + oauth_token_path (client credentials)")
	case "kerberos":
		if kerberosPrincipal == "" {
			return nil, fmt.Errorf("kerberos_principal is required for kerberos authentication")
		}
		return auth.NewKerberosProvider(kerberosPrincipal, kerberosKeytab, kerberosUseTicketCache)
	default:
		return nil, fmt.Errorf("unknown authentication method: %q", authMethod)
	}
}

func (p *GravitinoProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		dsmetalake.NewMetalakesDataSource,
		dsmetalake.NewMetalakeDataSource,
		dscatalog.NewListDataSource,
		dscatalog.NewGetDataSource,
		dscatalog.NewConnectionTestDataSource,
		dsjob.NewListDataSource,
		dsjob.NewGetDataSource,
		dsjobtemplate.NewJobTemplateDataSource,
		dsjobtemplate.NewJobTemplatesDataSource,
		dsschema.NewSchemaDataSource,
		dsschema.NewSchemasDataSource,
		dsmodel.NewModelDataSource,
		dsmodel.NewModelsDataSource,
		dsmodelversion.NewModelVersionDataSource,
		dsmodelversion.NewModelVersionsDataSource,
		dsontology.NewOntologiesDataSource,
		dsontology.NewOntologyDataSource,
		dsontology.NewOntologyOssieDataSource,
		dsontologymapping.NewOntologyMappingsDataSource,
		dsontologymapping.NewOntologyMappingDataSource,
		dsontologymapping.NewOntologyMappingOssieDataSource,
		dstag.NewListDataSource,
		dstag.NewGetDataSource,
		dstag.NewObjectTagsDataSource,
		dstag.NewTagObjectsDataSource,
		dstag.NewTagPoliciesDataSource,
		dsterm.New,
		dsterm.NewTermsDataSource,
		dsterm.NewBindingsDataSource,
		dsterm.NewHierarchyDataSource,
		dsterm.NewRevisionDataSource,
		dsview.NewViewsDataSource,
		dsview.NewViewDataSource,
		dsfunction.NewFunctionsDataSource,
		dsfunction.NewFunctionDataSource,
		dsfileset.NewListDataSource,
		dsfileset.NewGetDataSource,
		dstopic.NewTopicsDataSource,
		dstopic.NewTopicDataSource,
		dsgroup.NewListDataSource,
		dsgroup.NewGetDataSource,
		dspartition.NewPartitionsDataSource,
		dspartition.NewPartitionDataSource,
		dstable.NewTablesDataSource,
		dstable.NewTableDataSource,
		dshealth.NewHealthDataSource,
		dshealth.NewLivenessDataSource,
		dshealth.NewReadinessDataSource,
		dsicebergrest.New,
		dspolicy.NewListDataSource,
		dspolicy.NewDataSource,
		dspolicy.NewObjectPoliciesDataSource,
		dspolicy.NewPolicyObjectsDataSource,
		dspolicy.NewPolicyTagsDataSource,
		dsdomain.NewListDataSource,
		dsdomain.NewDataSource,
		dsdomain.NewDomainObjectsDataSource,
		dsdomain.NewObjectDomainsDataSource,
		dscredential.New,
		dssecrets.New,
		dssecretproviders.New,
		dsrole.New,
		dsrole.NewRoleDataSource,
		dsrole.NewMetalakeRolesDataSource,
		dsrole.NewRolesListDataSource,
		dsstatistics.New,
		dsstatistics.NewPartition,
		dsauthentication.New,
		dsowner.NewOwnerDataSource,
		dsuser.NewListDataSource,
		dsuser.NewGetDataSource,
		dsidpuser.NewDataSource,
		dsidpgroup.NewDataSource,
		dskbarticle.NewListDataSource,
		dskbarticle.NewDataSource,
		dskbarticle.NewTermsDataSource,
		dskbarticle.NewObjectsDataSource,
		dssemanticmodel.NewListDataSource,
		dssemanticmodel.NewDataSource,
		dssemanticmodel.NewOssieDataSource,
		dssemanticmodel.NewRevisionsDataSource,
		dssemanticmodel.NewMetricsDataSource,
		dssemanticmodel.NewDatasetsDataSource,
	}
}

func (p *GravitinoProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		rsmetalake.NewMetalakeResource,
		rscatalog.New,
		rsfileset.New,
		rsjob.New,
		rsjobtemplate.NewJobTemplateResource,
		rsschema.NewSchemaResource,
		rsmodel.New,
		rsmodelversion.NewModelVersionResource,
		rsontology.New,
		rsontologymapping.New,
		rsowner.NewOwnerResource,
		rstable.NewTableResource,
		rstag.New,
		rstag.NewAssociation,
		rstag.NewPolicyAssociation,
		rsterm.New,
		rstopic.NewTopicResource,
		rsview.NewViewResource,
		rsfunction.New,
		rsgroup.New,
		rspartition.NewPartitionResource,
		rsstatistics.New,
		rsstatistics.NewPartition,
		rspolicy.New,
		rspolicy.NewAssociation,
		rsdomain.New,
		rsrole.NewRoleResource,
		rsuser.New,
		rsidpuser.New,
		rsidpgroup.New,
		rskbarticle.NewKbArticleResource,
		rssemanticmodel.New,
		rssemanticmodel.NewOssie,
	}
}
