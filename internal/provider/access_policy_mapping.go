package provider

import (
	"sort"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type accessPolicyResourceModel struct {
	ID            types.String                  `tfsdk:"id"`
	EnvironmentID types.String                  `tfsdk:"environment_id"`
	CatalogID     types.String                  `tfsdk:"catalog_id"`
	Name          types.String                  `tfsdk:"name"`
	Slug          types.String                  `tfsdk:"slug"`
	Description   types.String                  `tfsdk:"description"`
	Enabled       types.Bool                    `tfsdk:"enabled"`
	RowFilters    []accessPolicyRowFilterModel  `tfsdk:"row_filter"`
	Masks         []accessPolicyMaskModel       `tfsdk:"mask"`
	Visibilities  []accessPolicyVisibilityModel `tfsdk:"visibility_allowlist"`
	CreatedAt     types.String                  `tfsdk:"created_at"`
	UpdatedAt     types.String                  `tfsdk:"updated_at"`
}

type accessPolicyRowFilterModel struct {
	Target accessPolicyTablesTargetModel `tfsdk:"target"`
	Filter accessPolicyExpressionModel   `tfsdk:"filter"`
}

type accessPolicyTablesTargetModel struct {
	TablePatterns []string `tfsdk:"table_patterns"`
}

type accessPolicyVisibilityModel struct {
	Target         accessPolicyTablesTargetModel `tfsdk:"target"`
	AuthorizeViews types.Bool                    `tfsdk:"authorize_views"`
}

type accessPolicyMaskModel struct {
	Target      accessPolicyMaskTargetModel  `tfsdk:"target"`
	Replacement accessPolicyReplacementModel `tfsdk:"replacement"`
}

// A nil slice is a null list: the API answers an omitted list with [], which must read back as
// the attribute the config left out.
type accessPolicyMaskTargetModel struct {
	Tags          []string `tfsdk:"tags"`
	Columns       []string `tfsdk:"columns"`
	TablePatterns []string `tfsdk:"table_patterns"`
}

type accessPolicyReplacementModel struct {
	ByType  map[string]accessPolicyExpressionModel `tfsdk:"by_type"`
	Default *accessPolicyExpressionModel           `tfsdk:"default"`
}

type accessPolicyExpressionModel struct {
	SQL types.String `tfsdk:"sql"`
}

func (m *accessPolicyResourceModel) definition() client.AccessPolicyDefinition {
	definition := client.AccessPolicyDefinition{
		RowFilters:           make([]client.AccessPolicyRowFilter, 0, len(m.RowFilters)),
		Masks:                make([]client.AccessPolicyMask, 0, len(m.Masks)),
		VisibilityAllowlists: make([]client.AccessPolicyVisibility, 0, len(m.Visibilities)),
	}
	for _, rowFilter := range m.RowFilters {
		definition.RowFilters = append(definition.RowFilters, client.AccessPolicyRowFilter{
			Target: client.AccessPolicyTarget{TablePatterns: rowFilter.Target.TablePatterns},
			Filter: rowFilter.Filter.toClient(),
		})
	}
	for _, mask := range m.Masks {
		definition.Masks = append(definition.Masks, client.AccessPolicyMask{
			Target: client.AccessPolicyTarget{
				Tags:          mask.Target.Tags,
				Columns:       mask.Target.Columns,
				TablePatterns: mask.Target.TablePatterns,
			},
			Replacement: mask.Replacement.toClient(),
		})
	}
	for _, visibility := range m.Visibilities {
		definition.VisibilityAllowlists = append(definition.VisibilityAllowlists, client.AccessPolicyVisibility{
			Target:         client.AccessPolicyTarget{TablePatterns: visibility.Target.TablePatterns},
			AuthorizeViews: visibility.AuthorizeViews.ValueBool(),
		})
	}
	return definition
}

// scope sends an unset catalog_id as the environment scope.
func (m *accessPolicyResourceModel) scope() (scopeType string, scopeID string) {
	if m.CatalogID.IsNull() {
		return client.AccessPolicyScopeEnvironment, m.EnvironmentID.ValueString()
	}
	return client.AccessPolicyScopeCatalog, m.CatalogID.ValueString()
}

func (e accessPolicyExpressionModel) toClient() client.AccessPolicyExpression {
	return client.AccessPolicyExpression{SQL: e.SQL.ValueString()}
}

// toClient sorts by_type by type, so the API stores the same replacements in the same order on
// every apply: Terraform maps have no order.
func (r accessPolicyReplacementModel) toClient() client.AccessPolicyReplacement {
	replacement := client.AccessPolicyReplacement{}
	for _, columnType := range sortedKeys(r.ByType) {
		replacement.ByType = append(replacement.ByType, client.AccessPolicyTypeReplacement{
			Type:       columnType,
			Expression: r.ByType[columnType].toClient(),
		})
	}
	if r.Default != nil {
		defaultExpression := r.Default.toClient()
		replacement.Default = &defaultExpression
	}
	return replacement
}

func applyAccessPolicy(m *accessPolicyResourceModel, policy *client.AccessPolicy) {
	m.ID = types.StringValue(policy.ID)
	m.EnvironmentID = types.StringValue(policy.EnvironmentID)
	m.CatalogID = catalogID(policy)
	m.Name = types.StringValue(policy.Name)
	m.Slug = types.StringValue(policy.Slug)
	m.Description = optString(policy.Description)
	m.Enabled = types.BoolValue(policy.Enabled)
	m.RowFilters = rowFilterModels(policy.Definition.RowFilters)
	m.Masks = maskModels(policy.Definition.Masks)
	m.Visibilities = visibilityModels(policy.Definition.VisibilityAllowlists)
	m.CreatedAt = types.StringValue(policy.CreatedAt)
	m.UpdatedAt = types.StringValue(policy.UpdatedAt)
}

// Blocks are never null in Terraform, so no rule maps to an empty list of blocks.
func rowFilterModels(rowFilters []client.AccessPolicyRowFilter) []accessPolicyRowFilterModel {
	models := make([]accessPolicyRowFilterModel, 0, len(rowFilters))
	for _, rowFilter := range rowFilters {
		models = append(models, accessPolicyRowFilterModel{
			Target: accessPolicyTablesTargetModel{TablePatterns: nilIfEmpty(rowFilter.Target.TablePatterns)},
			Filter: expressionModel(rowFilter.Filter),
		})
	}
	return models
}

func maskModels(masks []client.AccessPolicyMask) []accessPolicyMaskModel {
	models := make([]accessPolicyMaskModel, 0, len(masks))
	for _, mask := range masks {
		models = append(models, accessPolicyMaskModel{
			Target: accessPolicyMaskTargetModel{
				Tags:          nilIfEmpty(mask.Target.Tags),
				Columns:       nilIfEmpty(mask.Target.Columns),
				TablePatterns: nilIfEmpty(mask.Target.TablePatterns),
			},
			Replacement: replacementModel(mask.Replacement),
		})
	}
	return models
}

func visibilityModels(visibilities []client.AccessPolicyVisibility) []accessPolicyVisibilityModel {
	models := make([]accessPolicyVisibilityModel, 0, len(visibilities))
	for _, visibility := range visibilities {
		models = append(models, accessPolicyVisibilityModel{
			Target:         accessPolicyTablesTargetModel{TablePatterns: nilIfEmpty(visibility.Target.TablePatterns)},
			AuthorizeViews: types.BoolValue(visibility.AuthorizeViews),
		})
	}
	return models
}

func replacementModel(replacement client.AccessPolicyReplacement) accessPolicyReplacementModel {
	model := accessPolicyReplacementModel{}
	if len(replacement.ByType) > 0 {
		model.ByType = make(map[string]accessPolicyExpressionModel, len(replacement.ByType))
		for _, typeReplacement := range replacement.ByType {
			model.ByType[typeReplacement.Type] = expressionModel(typeReplacement.Expression)
		}
	}
	if replacement.Default != nil {
		defaultExpression := expressionModel(*replacement.Default)
		model.Default = &defaultExpression
	}
	return model
}

func expressionModel(expression client.AccessPolicyExpression) accessPolicyExpressionModel {
	return accessPolicyExpressionModel{SQL: types.StringValue(expression.SQL)}
}

func catalogID(policy *client.AccessPolicy) types.String {
	if policy.ScopeType == client.AccessPolicyScopeCatalog {
		return types.StringValue(policy.ScopeID)
	}
	return types.StringNull()
}

func nilIfEmpty(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	return values
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
