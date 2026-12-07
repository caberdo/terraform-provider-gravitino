package semantic_model

import (
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// definitionSchemaAttributes describes the computed definition of an imported
// model. Every child is computed because the server builds the definition from
// the Ossie document.
func definitionSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"ai_context": schema.SingleNestedAttribute{
			Description: "Additional context for AI tools, in either the string or object form.",
			Computed:    true,
			Attributes: map[string]schema.Attribute{
				"text": schema.StringAttribute{
					Description: "The AI context as a plain string, or null when the object form is used.",
					Computed:    true,
				},
				"instructions": schema.StringAttribute{
					Description: "Instructions for AI tools on how to use the entity.",
					Computed:    true,
				},
				"synonyms": schema.ListAttribute{
					Description: "Alternative names and terms.",
					Computed:    true,
					ElementType: types.StringType,
				},
				"examples": schema.ListAttribute{
					Description: "Sample questions or use cases.",
					Computed:    true,
					ElementType: types.StringType,
				},
				"extra": schema.MapAttribute{
					Description: "Additional AI context properties, each retained as JSON-encoded text.",
					Computed:    true,
					ElementType: types.StringType,
				},
			},
		},
		"datasets": schema.ListNestedAttribute{
			Description: "The ordered datasets of the model.",
			Computed:    true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"name": schema.StringAttribute{
						Description: "The dataset name, unique within the Semantic Model.",
						Computed:    true,
					},
					"source": schema.SingleNestedAttribute{
						Description: "The governed table or logical view that backs the dataset, as catalog.schema.name.",
						Computed:    true,
						Attributes: map[string]schema.Attribute{
							"namespace": schema.ListAttribute{
								Description: "Exactly the catalog and schema containing the source, in that order.",
								Computed:    true,
								ElementType: types.StringType,
							},
							"name": schema.StringAttribute{
								Description: "The source table or view name.",
								Computed:    true,
							},
						},
					},
					"primary_key": schema.ListAttribute{
						Description: "Field names that form the primary key.",
						Computed:    true,
						ElementType: types.StringType,
					},
					"unique_keys": schema.ListAttribute{
						Description: "Sets of field names that form unique keys.",
						Computed:    true,
						ElementType: types.ListType{ElemType: types.StringType},
					},
					"description": schema.StringAttribute{
						Description: "The human-readable dataset description.",
						Computed:    true,
					},
					"ai_context": schema.SingleNestedAttribute{
						Description: "Additional context for AI tools, in either the string or object form.",
						Computed:    true,
						Attributes:  computedAIContextSchemaAttributes(),
					},
					"fields": schema.ListNestedAttribute{
						Description: "The ordered fields of the dataset.",
						Computed:    true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: computedFieldSchemaAttributes(),
						},
					},
					"custom_extensions": schema.ListNestedAttribute{
						Description: "Vendor-specific extensions attached to the dataset.",
						Computed:    true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: computedCustomExtensionSchemaAttributes(),
						},
					},
				},
			},
		},
		"relationships": schema.ListNestedAttribute{
			Description: "The ordered relationships between datasets in this model.",
			Computed:    true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"name": schema.StringAttribute{
						Description: "The relationship name, unique within the Semantic Model.",
						Computed:    true,
					},
					"from": schema.StringAttribute{
						Description: "The source dataset name.",
						Computed:    true,
					},
					"to": schema.StringAttribute{
						Description: "The target dataset name.",
						Computed:    true,
					},
					"from_columns": schema.ListAttribute{
						Description: "Field names declared by the `from` dataset.",
						Computed:    true,
						ElementType: types.StringType,
					},
					"to_columns": schema.ListAttribute{
						Description: "Field names declared by the `to` dataset.",
						Computed:    true,
						ElementType: types.StringType,
					},
					"ai_context": schema.SingleNestedAttribute{
						Description: "Additional context for AI tools, in either the string or object form.",
						Computed:    true,
						Attributes:  computedAIContextSchemaAttributes(),
					},
					"custom_extensions": schema.ListNestedAttribute{
						Description: "Vendor-specific extensions attached to the relationship.",
						Computed:    true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: computedCustomExtensionSchemaAttributes(),
						},
					},
				},
			},
		},
		"metrics": schema.ListNestedAttribute{
			Description: "The ordered model-scoped metrics.",
			Computed:    true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"name": schema.StringAttribute{
						Description: "The metric name, unique within the Semantic Model.",
						Computed:    true,
					},
					"expression": schema.SingleNestedAttribute{
						Description: "The metric expression, with its dialect representations.",
						Computed:    true,
						Attributes:  computedExpressionSchemaAttributes(),
					},
					"description": schema.StringAttribute{
						Description: "The human-readable metric description.",
						Computed:    true,
					},
					"datatype": schema.StringAttribute{
						Description: "The logical data type.",
						Computed:    true,
					},
					"ai_context": schema.SingleNestedAttribute{
						Description: "Additional context for AI tools, in either the string or object form.",
						Computed:    true,
						Attributes:  computedAIContextSchemaAttributes(),
					},
					"custom_extensions": schema.ListNestedAttribute{
						Description: "Vendor-specific extensions attached to the metric.",
						Computed:    true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: computedCustomExtensionSchemaAttributes(),
						},
					},
				},
			},
		},
		"custom_extensions": schema.ListNestedAttribute{
			Description: "Vendor-specific extensions attached to the model.",
			Computed:    true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: computedCustomExtensionSchemaAttributes(),
			},
		},
	}
}

func computedFieldSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"name": schema.StringAttribute{
			Description: "The field name, unique within its dataset.",
			Computed:    true,
		},
		"expression": schema.SingleNestedAttribute{
			Description: "The field expression, with its dialect representations.",
			Computed:    true,
			Attributes:  computedExpressionSchemaAttributes(),
		},
		"dimension": schema.SingleNestedAttribute{
			Description: "Dimension metadata for the field, or null when the field is not a dimension.",
			Computed:    true,
			Attributes: map[string]schema.Attribute{
				"is_time": schema.BoolAttribute{
					Description: "Whether consumers should treat the field as a time dimension.",
					Computed:    true,
				},
			},
		},
		"label": schema.StringAttribute{
			Description: "The display label used to categorize the field.",
			Computed:    true,
		},
		"description": schema.StringAttribute{
			Description: "The human-readable field description.",
			Computed:    true,
		},
		"datatype": schema.StringAttribute{
			Description: "The logical data type.",
			Computed:    true,
		},
		"ai_context": schema.SingleNestedAttribute{
			Description: "Additional context for AI tools, in either the string or object form.",
			Computed:    true,
			Attributes:  computedAIContextSchemaAttributes(),
		},
		"custom_extensions": schema.ListNestedAttribute{
			Description: "Vendor-specific extensions attached to the field.",
			Computed:    true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: computedCustomExtensionSchemaAttributes(),
			},
		},
	}
}

func computedExpressionSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"dialects": schema.ListNestedAttribute{
			Description: "The ordered dialect representations of the expression.",
			Computed:    true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"dialect": schema.StringAttribute{
						Description: "The dialect identifier.",
						Computed:    true,
					},
					"expression": schema.StringAttribute{
						Description: "The dialect-specific expression text.",
						Computed:    true,
					},
				},
			},
		},
	}
}

func computedAIContextSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"text": schema.StringAttribute{
			Description: "The AI context as a plain string, or null when the object form is used.",
			Computed:    true,
		},
		"instructions": schema.StringAttribute{
			Description: "Instructions for AI tools on how to use the entity.",
			Computed:    true,
		},
		"synonyms": schema.ListAttribute{
			Description: "Alternative names and terms.",
			Computed:    true,
			ElementType: types.StringType,
		},
		"examples": schema.ListAttribute{
			Description: "Sample questions or use cases.",
			Computed:    true,
			ElementType: types.StringType,
		},
		"extra": schema.MapAttribute{
			Description: "Additional AI context properties, each retained as JSON-encoded text.",
			Computed:    true,
			ElementType: types.StringType,
		},
	}
}

func computedCustomExtensionSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"vendor_name": schema.StringAttribute{
			Description: "The extension vendor name.",
			Computed:    true,
		},
		"data": schema.StringAttribute{
			Description: "Opaque vendor-specific data.",
			Computed:    true,
		},
	}
}
