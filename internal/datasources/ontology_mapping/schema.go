package ontology_mapping

import (
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
)

// computedMappingDefinitionAttribute builds the read-only `definition` block of
// the gravitino_ontology_mapping data source.
func computedMappingDefinitionAttribute(description string) dsschema.SingleNestedAttribute {
	return dsschema.SingleNestedAttribute{
		Computed:    true,
		Description: description,
		Attributes: map[string]dsschema.Attribute{
			"concept_mappings": dsschema.ListNestedAttribute{
				Computed:    true,
				Description: "The concept mappings of the definition.",
				NestedObject: dsschema.NestedAttributeObject{
					Attributes: map[string]dsschema.Attribute{
						"concept": dsschema.StringAttribute{
							Computed:    true,
							Description: "The ontology concept the entry maps.",
						},
						"object_mappings": dsschema.ListNestedAttribute{
							Computed:    true,
							Description: "The object mappings of the concept.",
							NestedObject: dsschema.NestedAttributeObject{
								Attributes: computedObjectMappingAttributes(),
							},
						},
						"link_mappings": dsschema.ListNestedAttribute{
							Computed:    true,
							Description: "The link mappings of the concept.",
							NestedObject: dsschema.NestedAttributeObject{
								Attributes: map[string]dsschema.Attribute{
									"object_mapping": dsschema.SingleNestedAttribute{
										Computed:    true,
										Description: "The object mapping the link starts from.",
										Attributes:  computedObjectMappingAttributes(),
									},
									"relationship": dsschema.StringAttribute{
										Computed:    true,
										Description: "The relationship the link mapping represents.",
									},
									"children": dsschema.StringAttribute{
										Computed:    true,
										CustomType:  jsontypes.NormalizedType{},
										Description: "Nested link mappings as JSON text.",
									},
								},
							},
						},
					},
				},
			},
			"nonportable_extensions": dsschema.ListNestedAttribute{
				Computed:    true,
				Description: "Vendor-specific extensions that have no portable equivalent.",
				NestedObject: dsschema.NestedAttributeObject{
					Attributes: map[string]dsschema.Attribute{
						"vendor_name": dsschema.StringAttribute{
							Computed:    true,
							Description: "The vendor the extension belongs to.",
						},
						"data": dsschema.MapAttribute{
							Computed:    true,
							ElementType: jsontypes.NormalizedType{},
							Description: "The vendor data, keyed by name, each value JSON text.",
						},
					},
				},
			},
		},
	}
}

// computedObjectMappingAttributes builds a read-only object mapping.
func computedObjectMappingAttributes() map[string]dsschema.Attribute {
	return map[string]dsschema.Attribute{
		"concept": dsschema.StringAttribute{
			Computed:    true,
			Description: "The concept the object mapping targets.",
		},
		"expression": dsschema.StringAttribute{
			Computed:    true,
			Description: "The expression that produces the object.",
		},
		"referent_mappings": dsschema.StringAttribute{
			Computed:    true,
			CustomType:  jsontypes.NormalizedType{},
			Description: "Referent mappings as JSON text.",
		},
	}
}
