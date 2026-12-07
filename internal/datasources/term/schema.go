package term

import (
	"github.com/gravitino/terraform-provider-gravitino/internal/models"

	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func computedString(description string) dsschema.Attribute {
	return dsschema.StringAttribute{Computed: true, Description: description}
}

func computedInt64(description string) dsschema.Attribute {
	return dsschema.Int64Attribute{Computed: true, Description: description}
}

func computedStringSet(description string) dsschema.Attribute {
	return dsschema.SetAttribute{Computed: true, ElementType: types.StringType, Description: description}
}

func computedStringMap(description string) dsschema.Attribute {
	return dsschema.MapAttribute{Computed: true, ElementType: types.StringType, Description: description}
}

func computedAudit(description string) dsschema.Attribute {
	return dsschema.ObjectAttribute{Computed: true, AttributeTypes: models.AuditAttrTypes, Description: description}
}

func computedLinks(description string) dsschema.Attribute {
	return dsschema.ListNestedAttribute{
		Computed:    true,
		Description: description,
		NestedObject: dsschema.NestedAttributeObject{
			Attributes: map[string]dsschema.Attribute{
				"label": dsschema.StringAttribute{
					Computed:    true,
					Description: "The optional label of the link.",
				},
				"url": dsschema.StringAttribute{
					Computed:    true,
					Description: "The absolute HTTP or HTTPS URL of the link.",
				},
			},
		},
	}
}

func computedMatches(description string) dsschema.Attribute {
	return dsschema.ListNestedAttribute{
		Computed:    true,
		Description: description,
		NestedObject: dsschema.NestedAttributeObject{
			Attributes: map[string]dsschema.Attribute{
				"word": dsschema.StringAttribute{
					Computed:    true,
					Description: "The matched word, with its request spelling.",
				},
				"field": dsschema.StringAttribute{
					Computed:    true,
					Description: "The field that matched: NAME or SYNONYM.",
				},
			},
		},
	}
}

func computedOwner(description string) dsschema.Attribute {
	return dsschema.SingleNestedAttribute{
		Computed:    true,
		Description: description,
		Attributes: map[string]dsschema.Attribute{
			"name": dsschema.StringAttribute{
				Computed:    true,
				Description: "The owner name.",
			},
			"type": dsschema.StringAttribute{
				Computed:    true,
				Description: "The owner type: user or group.",
			},
		},
	}
}

func computedBindings(description string) dsschema.Attribute {
	return dsschema.ListNestedAttribute{
		Computed:    true,
		Description: description,
		NestedObject: dsschema.NestedAttributeObject{
			Attributes: map[string]dsschema.Attribute{
				"kind": dsschema.StringAttribute{
					Computed:    true,
					Description: "The binding kind: implemented_by or used_by.",
				},
				"object_type": dsschema.StringAttribute{
					Computed:    true,
					Description: "The bound metadata object type (catalog, schema, table, view, column, fileset, topic, model or semantic_model).",
				},
				"object_full_name": dsschema.StringAttribute{
					Computed:    true,
					Description: "The fully qualified name of the bound object, or of the semantic model that contains the metric.",
				},
				"metric": dsschema.StringAttribute{
					Computed:    true,
					Description: "The metric name when the binding is a semantic-model metric; null otherwise.",
				},
			},
		},
	}
}

func termsListAttribute(description string) dsschema.Attribute {
	return dsschema.ListNestedAttribute{
		Computed:     true,
		Description:  description,
		NestedObject: dsschema.NestedAttributeObject{Attributes: termItemAttributes()},
	}
}

func computedPublication(description string) dsschema.Attribute {
	return dsschema.SingleNestedAttribute{
		Computed:    true,
		Description: description,
		Attributes: map[string]dsschema.Attribute{
			"term_id": dsschema.StringAttribute{
				Computed:    true,
				Description: "The stable term identity, encoded as a decimal string.",
			},
			"revision_id": dsschema.Int64Attribute{
				Computed:    true,
				Description: "The business revision of the returned snapshot.",
			},
			"state": dsschema.StringAttribute{
				Computed:    true,
				Description: "The publication state: PUBLISHED, DRAFT, SUBMITTED, REJECTED or SUPERSEDED.",
			},
			"published_revision_id": dsschema.Int64Attribute{
				Computed:    true,
				Description: "The current published revision, or null before the first publication.",
			},
			"candidate_revision_id": dsschema.Int64Attribute{
				Computed:    true,
				Description: "The current candidate revision, or null when none is visible.",
			},
		},
	}
}
