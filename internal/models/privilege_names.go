package models

import "strings"

const (
	PrivilegeCreateCatalog    = "CREATE_CATALOG"
	PrivilegeUseCatalog       = "USE_CATALOG"
	PrivilegeCreateSchema     = "CREATE_SCHEMA"
	PrivilegeUseSchema        = "USE_SCHEMA"
	PrivilegeCreateTable      = "CREATE_TABLE"
	PrivilegeModifyTable      = "MODIFY_TABLE"
	PrivilegeSelectTable      = "SELECT_TABLE"
	PrivilegeCreateFileset    = "CREATE_FILESET"
	PrivilegeWriteFileset     = "WRITE_FILESET"
	PrivilegeReadFileset      = "READ_FILESET"
	PrivilegeCreateTopic      = "CREATE_TOPIC"
	PrivilegeProduceTopic     = "PRODUCE_TOPIC"
	PrivilegeConsumeTopic     = "CONSUME_TOPIC"
	PrivilegeManageUsers      = "MANAGE_USERS"
	PrivilegeManageGroups     = "MANAGE_GROUPS"
	PrivilegeCreateRole       = "CREATE_ROLE"
	PrivilegeManageGrants     = "MANAGE_GRANTS"
	PrivilegeRegisterModel    = "REGISTER_MODEL"
	PrivilegeLinkModelVersion = "LINK_MODEL_VERSION"
	PrivilegeUseModel         = "USE_MODEL"
	PrivilegeRegisterFunction = "REGISTER_FUNCTION"
	PrivilegeExecuteFunction  = "EXECUTE_FUNCTION"
	PrivilegeModifyFunction   = "MODIFY_FUNCTION"
	PrivilegeCreateTag        = "CREATE_TAG"
	PrivilegeApplyTag         = "APPLY_TAG"
	PrivilegeCreatePolicy     = "CREATE_POLICY"
	PrivilegeApplyPolicy      = "APPLY_POLICY"
	PrivilegeRegisterJob      = "REGISTER_JOB_TEMPLATE"
	PrivilegeUseJob           = "USE_JOB_TEMPLATE"
	PrivilegeRunJob           = "RUN_JOB"
)

var AllPrivileges = []string{
	PrivilegeCreateCatalog,
	PrivilegeUseCatalog,
	PrivilegeCreateSchema,
	PrivilegeUseSchema,
	PrivilegeCreateTable,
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
	PrivilegeRegisterFunction,
	PrivilegeExecuteFunction,
	PrivilegeModifyFunction,
	PrivilegeCreateTag,
	PrivilegeApplyTag,
	PrivilegeCreatePolicy,
	PrivilegeApplyPolicy,
	PrivilegeRegisterJob,
	PrivilegeUseJob,
	PrivilegeRunJob,
}

const (
	ObjectTypeMetalake    = "METALAKE"
	ObjectTypeCatalog     = "CATALOG"
	ObjectTypeSchema      = "SCHEMA"
	ObjectTypeTable       = "TABLE"
	ObjectTypeView        = "VIEW"
	ObjectTypeColumn      = "COLUMN"
	ObjectTypeFileset     = "FILESET"
	ObjectTypeTopic       = "TOPIC"
	ObjectTypeRole        = "ROLE"
	ObjectTypeModel       = "MODEL"
	ObjectTypeFunction    = "FUNCTION"
	ObjectTypeTag         = "TAG"
	ObjectTypePolicy      = "POLICY"
	ObjectTypeJobTemplate = "JOB_TEMPLATE"

	// Object types added to the shared metadataObjectType enums by Gravitino
	// 2.0.0. They are not part of AllObjectTypes (the roles/securable-objects
	// enum, tracked separately) but are listed by the tag, policy, statistics,
	// credentials and owner surfaces.
	ObjectTypeSemanticModel        = "SEMANTIC_MODEL"
	ObjectTypeOntology             = "ONTOLOGY"
	ObjectTypeDomain               = "DOMAIN"
	ObjectTypeGlossaryTerm         = "GLOSSARY_TERM"
	ObjectTypeKnowledgeBaseArticle = "KNOWLEDGE_BASE_ARTICLE"
)

// AllObjectTypes holds the metadata object types accepted in the
// `metadataObjectType` path parameter and in SecurableObject.type, exactly as listed
// in the enums of roles.yaml (metadataObjectTypeOfRole) and openapi.yaml
// (metadataObjectType): METALAKE, CATALOG, SCHEMA, TABLE, FILESET, TOPIC, ROLE,
// MODEL, FUNCTION, TAG, POLICY and JOB_TEMPLATE.
//
// Gravitino is case-insensitive on input (it parses the value with
// `MetadataObject.Type.valueOf(type.toUpperCase(Locale.ROOT))`) but always serialises
// lower case in its responses, so resources and data sources normalise the values of a
// response with CanonicalObjectType before they reach the Terraform state.
var AllObjectTypes = []string{
	ObjectTypeMetalake,
	ObjectTypeCatalog,
	ObjectTypeSchema,
	ObjectTypeTable,
	ObjectTypeFileset,
	ObjectTypeTopic,
	ObjectTypeRole,
	ObjectTypeModel,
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
