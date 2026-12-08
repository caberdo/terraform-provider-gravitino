package models

import "strings"

const (
	PrivilegeCreateCatalog            = "CREATE_CATALOG"
	PrivilegeUseCatalog               = "USE_CATALOG"
	PrivilegeCreateSchema             = "CREATE_SCHEMA"
	PrivilegeUseSchema                = "USE_SCHEMA"
	PrivilegeCreateTable              = "CREATE_TABLE"
	PrivilegeProbeTableLike           = "PROBE_TABLE_LIKE"
	PrivilegeModifyTable              = "MODIFY_TABLE"
	PrivilegeSelectTable              = "SELECT_TABLE"
	PrivilegeCreateFileset            = "CREATE_FILESET"
	PrivilegeWriteFileset             = "WRITE_FILESET"
	PrivilegeReadFileset              = "READ_FILESET"
	PrivilegeCreateTopic              = "CREATE_TOPIC"
	PrivilegeProduceTopic             = "PRODUCE_TOPIC"
	PrivilegeConsumeTopic             = "CONSUME_TOPIC"
	PrivilegeManageUsers              = "MANAGE_USERS"
	PrivilegeManageGroups             = "MANAGE_GROUPS"
	PrivilegeCreateRole               = "CREATE_ROLE"
	PrivilegeManageGrants             = "MANAGE_GRANTS"
	PrivilegeRegisterModel            = "REGISTER_MODEL"
	PrivilegeLinkModelVersion         = "LINK_MODEL_VERSION"
	PrivilegeUseModel                 = "USE_MODEL"
	PrivilegeUseSecrets               = "USE_SECRETS"
	PrivilegeIncludeCredentialSecrets = "INCLUDE_CREDENTIAL_SECRETS"
	PrivilegeRegisterFunction         = "REGISTER_FUNCTION"
	PrivilegeExecuteFunction          = "EXECUTE_FUNCTION"
	PrivilegeModifyFunction           = "MODIFY_FUNCTION"
	PrivilegeCreateTag                = "CREATE_TAG"
	PrivilegeApplyTag                 = "APPLY_TAG"
	PrivilegeViewTag                  = "VIEW_TAG"
	PrivilegeCreatePolicy             = "CREATE_POLICY"
	PrivilegeApplyPolicy              = "APPLY_POLICY"
	PrivilegeViewPolicy               = "VIEW_POLICY"
	PrivilegeViewSecretProviders      = "VIEW_SECRET_PROVIDERS"
	PrivilegeRegisterJob              = "REGISTER_JOB_TEMPLATE"
	PrivilegeUseJob                   = "USE_JOB_TEMPLATE"
	PrivilegeRunJob                   = "RUN_JOB"
	PrivilegeCreateView               = "CREATE_VIEW"
	PrivilegeSelectView               = "SELECT_VIEW"
	PrivilegeCreateSemanticModel      = "CREATE_SEMANTIC_MODEL"
	PrivilegeUseSemanticModel         = "USE_SEMANTIC_MODEL"
	PrivilegeModifySemanticModel      = "MODIFY_SEMANTIC_MODEL"
	PrivilegeManageDomain             = "MANAGE_DOMAIN"
	PrivilegeUseDomain                = "USE_DOMAIN"
	PrivilegeCreateOntology           = "CREATE_ONTOLOGY"
	PrivilegeUseOntology              = "USE_ONTOLOGY"
	PrivilegeModifyOntology           = "MODIFY_ONTOLOGY"
	PrivilegeViewDefinition           = "VIEW_DEFINITION"
	PrivilegeCreateDefinition         = "CREATE_DEFINITION"
	PrivilegeManageDefinitions        = "MANAGE_DEFINITIONS"
)

// AllPrivileges holds the privilege names accepted in `securable_objects[].privileges[].name`,
// exactly as listed in the roles.yaml#/components/schemas/Privilege enum of the
// v2.0.0 spec. Gravitino 2.0.0 added the other 19 names, spread through the
// enum; see PrivilegeRequiresGravitino200 and client.CheckRoleValuesSupported,
// which the role resource uses to reject them against an older server.
var AllPrivileges = []string{
	PrivilegeCreateCatalog,
	PrivilegeUseCatalog,
	PrivilegeCreateSchema,
	PrivilegeUseSchema,
	PrivilegeCreateTable,
	PrivilegeProbeTableLike,
	PrivilegeModifyTable,
	PrivilegeSelectTable,
	PrivilegeCreateFileset,
	PrivilegeWriteFileset,
	PrivilegeReadFileset,
	PrivilegeCreateTopic,
	PrivilegeProduceTopic,
	PrivilegeConsumeTopic,
	PrivilegeManageUsers,
	PrivilegeManageGroups,
	PrivilegeCreateRole,
	PrivilegeManageGrants,
	PrivilegeRegisterModel,
	PrivilegeLinkModelVersion,
	PrivilegeUseModel,
	PrivilegeUseSecrets,
	PrivilegeIncludeCredentialSecrets,
	PrivilegeRegisterFunction,
	PrivilegeExecuteFunction,
	PrivilegeModifyFunction,
	PrivilegeCreateTag,
	PrivilegeApplyTag,
	PrivilegeViewTag,
	PrivilegeCreatePolicy,
	PrivilegeApplyPolicy,
	PrivilegeViewPolicy,
	PrivilegeViewSecretProviders,
	PrivilegeRegisterJob,
	PrivilegeUseJob,
	PrivilegeRunJob,
	PrivilegeCreateView,
	PrivilegeSelectView,
	PrivilegeCreateSemanticModel,
	PrivilegeUseSemanticModel,
	PrivilegeModifySemanticModel,
	PrivilegeManageDomain,
	PrivilegeUseDomain,
	PrivilegeCreateOntology,
	PrivilegeUseOntology,
	PrivilegeModifyOntology,
	PrivilegeViewDefinition,
	PrivilegeCreateDefinition,
	PrivilegeManageDefinitions,
}

const (
	ObjectTypeMetalake      = "METALAKE"
	ObjectTypeCatalog       = "CATALOG"
	ObjectTypeSchema        = "SCHEMA"
	ObjectTypeTable         = "TABLE"
	ObjectTypeView          = "VIEW"
	ObjectTypeColumn        = "COLUMN"
	ObjectTypeFileset       = "FILESET"
	ObjectTypeTopic         = "TOPIC"
	ObjectTypeRole          = "ROLE"
	ObjectTypeModel         = "MODEL"
	ObjectTypeSemanticModel = "SEMANTIC_MODEL"
	ObjectTypeOntology      = "ONTOLOGY"
	ObjectTypeDomain        = "DOMAIN"
	ObjectTypeFunction      = "FUNCTION"
	ObjectTypeTag           = "TAG"
	ObjectTypePolicy        = "POLICY"
	ObjectTypeJobTemplate   = "JOB_TEMPLATE"

	// Object types that Gravitino 2.0.0 added to the owners.yaml enum. They are
	// not securable object types and therefore not part of AllObjectTypes; the
	// owner resource and data source list them in OwnerObjectTypes.
	ObjectTypeGlossaryTerm         = "GLOSSARY_TERM"
	ObjectTypeKnowledgeBaseArticle = "KNOWLEDGE_BASE_ARTICLE"
)

// AllObjectTypes holds the securable object types accepted in
// SecurableObject.type (roles.yaml), in the SecurableObject.type order of the
// v2.0.0 spec. The `metadataObjectType` path parameter of the roles endpoints
// (roles.yaml#/parameters/metadataObjectTypeOfRole) lists the same 15 values,
// with DOMAIN after ONTOLOGY instead of before CATALOG. DOMAIN, SEMANTIC_MODEL
// and ONTOLOGY were added by Gravitino 2.0.0; see ObjectTypeRequiresGravitino200
// and client.CheckRoleValuesSupported, which the role resource and the
// gravitino_roles data source use to reject them against an older server.
//
// Gravitino is case-insensitive on input (it parses the value with
// `MetadataObject.Type.valueOf(type.toUpperCase(Locale.ROOT))`) but always serialises
// lower case in its responses, so resources and data sources normalise the values of a
// response with CanonicalObjectType before they reach the Terraform state.
var AllObjectTypes = []string{
	ObjectTypeMetalake,
	ObjectTypeDomain,
	ObjectTypeCatalog,
	ObjectTypeSchema,
	ObjectTypeTable,
	ObjectTypeFileset,
	ObjectTypeTopic,
	ObjectTypeRole,
	ObjectTypeModel,
	ObjectTypeSemanticModel,
	ObjectTypeOntology,
	ObjectTypeFunction,
	ObjectTypeTag,
	ObjectTypePolicy,
	ObjectTypeJobTemplate,
}

// CanonicalObjectType returns the upper-case spelling of a metadata object type. It is
// the spelling of the spec enums and the spelling this provider reports in the state:
// Gravitino accepts any casing on input but always answers with lower case, which would
// otherwise cause "Provider produced inconsistent result after apply".
func CanonicalObjectType(objectType string) string {
	return strings.ToUpper(strings.TrimSpace(objectType))
}

// CanonicalPrivilege returns the upper-case spelling of a privilege name or condition
// (Privilege.name and Privilege.condition), for the same reason as CanonicalObjectType.
func CanonicalPrivilege(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

const (
	PrivilegeConditionAllow = "ALLOW"
	PrivilegeConditionDeny  = "DENY"
)

const (
	OwnerTypeUser  = "USER"
	OwnerTypeGroup = "GROUP"
)

// OwnerObjectTypes is the `metadataObjectType` enum of owners.yaml in the
// v2.0.0 order. DOMAIN, GLOSSARY_TERM and KNOWLEDGE_BASE_ARTICLE were added by
// Gravitino 2.0.0; see ObjectTypeRequiresGravitino200, which the owner resource
// and data source use to reject them against an older server.
var OwnerObjectTypes = []string{
	ObjectTypeMetalake,
	ObjectTypeDomain,
	ObjectTypeGlossaryTerm,
	ObjectTypeKnowledgeBaseArticle,
	ObjectTypeCatalog,
	ObjectTypeSchema,
	ObjectTypeTable,
	ObjectTypeFileset,
	ObjectTypeTopic,
	ObjectTypeRole,
}

// StatisticsObjectTypes is the `metadataObjectType` enum of the statistics
// endpoint (openapi.yaml). VIEW and FUNCTION were added by Gravitino 1.3.1 (the
// 1.3.0 enum stops at ROLE) and SEMANTIC_MODEL and ONTOLOGY by 2.0.0; see
// ObjectTypeRequiresGravitino131 and ObjectTypeRequiresGravitino200, which the
// statistics data source uses to reject them against an older server.
var StatisticsObjectTypes = []string{
	ObjectTypeMetalake,
	ObjectTypeCatalog,
	ObjectTypeSchema,
	ObjectTypeTable,
	ObjectTypeView,
	ObjectTypeSemanticModel,
	ObjectTypeOntology,
	ObjectTypeColumn,
	ObjectTypeFileset,
	ObjectTypeTopic,
	ObjectTypeModel,
	ObjectTypeFunction,
	ObjectTypeRole,
}
