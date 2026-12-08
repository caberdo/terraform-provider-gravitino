package ontology

import (
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// computedDefinitionAttribute builds the read-only `definition` block of the
// gravitino_ontology data source.
func computedDefinitionAttribute(description string) dsschema.SingleNestedAttribute {
	return dsschema.SingleNestedAttribute{
		Computed:    true,
		Description: description,
		Attributes:  computedDefinitionAttributes(),
	}
}

func computedDefinitionAttributes() map[string]dsschema.Attribute {
	return map[string]dsschema.Attribute{
		"ai_context": dsschema.StringAttribute{
			Computed:    true,
			CustomType:  jsontypes.NormalizedType{},
			Description: "Context for AI consumers of the ontology, as JSON text.",
		},
		"prefixes": dsschema.MapAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Maps namespace prefixes to the IRIs they abbreviate.",
		},
		"requires": dsschema.ListAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Expressions that constrain the population of the ontology.",
		},
		"annotations": dsschema.MapAttribute{
			Computed:    true,
			ElementType: jsontypes.NormalizedType{},
			Description: "Free-form annotations, each value JSON text.",
		},
		"ontology": dsschema.ListNestedAttribute{
			Computed:    true,
			Description: "The concepts of the ontology.",
			NestedObject: dsschema.NestedAttributeObject{
				Attributes: computedConceptAttributes(),
			},
		},
	}
}

func computedConceptAttributes() map[string]dsschema.Attribute {
	return map[string]dsschema.Attribute{
		"concept": dsschema.StringAttribute{
			Computed:    true,
			Description: "The unique concept name.",
		},
		"type": dsschema.StringAttribute{
			Computed:    true,
			Description: "The concept type: EntityType or ValueType.",
		},
		"description": dsschema.StringAttribute{
			Computed:    true,
			Description: "A human-readable description of the concept.",
		},
		"extends": dsschema.ListAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Concepts this concept extends.",
		},
		"identify_by": dsschema.ListAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Relationships that identify an instance of the concept.",
		},
		"derived_by": dsschema.ListAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Expressions that derive the concept.",
		},
		"requires": dsschema.ListAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Expressions that constrain the population of the concept.",
		},
		"relationships": dsschema.ListNestedAttribute{
			Computed:    true,
			Description: "The relationships the concept has.",
			NestedObject: dsschema.NestedAttributeObject{
				Attributes: computedRelationshipAttributes(),
			},
		},
		"iri": dsschema.StringAttribute{
			Computed:    true,
			Description: "The IRI of the concept.",
		},
		"annotations": dsschema.MapAttribute{
			Computed:    true,
			ElementType: jsontypes.NormalizedType{},
			Description: "Free-form annotations of the concept, each value JSON text.",
		},
	}
}

func computedRelationshipAttributes() map[string]dsschema.Attribute {
	return map[string]dsschema.Attribute{
		"name": dsschema.StringAttribute{
			Computed:    true,
			Description: "The relationship name.",
		},
		"roles": dsschema.ListNestedAttribute{
			Computed:    true,
			Description: "The roles the relationship connects.",
			NestedObject: dsschema.NestedAttributeObject{
				Attributes: map[string]dsschema.Attribute{
					"concept": dsschema.StringAttribute{
						Computed:    true,
						Description: "The concept the role refers to.",
					},
					"name": dsschema.StringAttribute{
						Computed:    true,
						Description: "The optional role name.",
					},
					"annotations": dsschema.MapAttribute{
						Computed:    true,
						ElementType: jsontypes.NormalizedType{},
						Description: "Free-form annotations of the role, each value JSON text.",
					},
				},
			},
		},
		"multiplicity": dsschema.StringAttribute{
			Computed:    true,
			Description: "The relationship multiplicity: ManyToOne or OneToOne.",
		},
		"description": dsschema.StringAttribute{
			Computed:    true,
			Description: "A human-readable description of the relationship.",
		},
		"verbalizes": dsschema.ListAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "The natural-language statements the relationship verbalizes.",
		},
		"derived_by": dsschema.ListAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Expressions that derive the relationship.",
		},
		"requires": dsschema.ListAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Expressions that constrain the relationship.",
		},
		"iri": dsschema.StringAttribute{
			Computed:    true,
			Description: "The IRI of the relationship.",
		},
		"annotations": dsschema.MapAttribute{
			Computed:    true,
			ElementType: jsontypes.NormalizedType{},
			Description: "Free-form annotations of the relationship, each value JSON text.",
		},
	}
}
