package provider

import (
	"reflect"
	"testing"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func sqlExpression(sql string) accessPolicyExpressionModel {
	return accessPolicyExpressionModel{SQL: types.StringValue(sql)}
}

func TestAccessPolicyDefinitionSortsReplacementsByType(t *testing.T) {
	model := accessPolicyResourceModel{
		Masks: []accessPolicyMaskModel{{
			Target: accessPolicyMaskTargetModel{Tags: []string{"pii"}},
			Replacement: accessPolicyReplacementModel{
				ByType: map[string]accessPolicyExpressionModel{
					"VARCHAR": sqlExpression("'***'"),
					"DATE":    sqlExpression("date_trunc('year', val)"),
					"DECIMAL": sqlExpression("round(val, -3)"),
				},
			},
		}},
	}

	var columnTypes []string
	for _, typeReplacement := range model.definition().Masks[0].Replacement.ByType {
		columnTypes = append(columnTypes, typeReplacement.Type)
	}
	if !reflect.DeepEqual(columnTypes, []string{"DATE", "DECIMAL", "VARCHAR"}) {
		t.Errorf("by_type order = %v", columnTypes)
	}
	if model.definition().RowFilters == nil || model.definition().VisibilityAllowlists == nil {
		t.Error("row_filters and visibility_allowlists must be sent as [] when the policy has none")
	}
}

func TestApplyAccessPolicyReadsEmptyListsAsNull(t *testing.T) {
	defaultExpression := client.AccessPolicyExpression{SQL: "NULL"}
	var model accessPolicyResourceModel
	applyAccessPolicy(&model, &client.AccessPolicy{
		ID:            "ap_1",
		EnvironmentID: "env_1",
		ScopeType:     client.AccessPolicyScopeEnvironment,
		ScopeID:       "env_1",
		Name:          "PII",
		Enabled:       true,
		Definition: client.AccessPolicyDefinition{
			RowFilters: []client.AccessPolicyRowFilter{},
			Masks: []client.AccessPolicyMask{{
				Target:      client.AccessPolicyTarget{Tags: []string{"pii"}, Columns: []string{}, TablePatterns: []string{}},
				Replacement: client.AccessPolicyReplacement{Default: &defaultExpression},
			}},
		},
	})

	mask := model.Masks[0]
	if mask.Target.Columns != nil || mask.Target.TablePatterns != nil || mask.Replacement.ByType != nil {
		t.Errorf("empty lists must read back as null: %+v", mask)
	}
	if mask.Replacement.Default == nil || mask.Replacement.Default.SQL.ValueString() != "NULL" {
		t.Errorf("default = %+v", mask.Replacement.Default)
	}
	if model.RowFilters == nil || len(model.RowFilters) != 0 {
		t.Errorf("row_filter blocks = %#v, want an empty list", model.RowFilters)
	}
	if !model.CatalogID.IsNull() || !model.Description.IsNull() {
		t.Errorf("catalog_id and description must be null: %+v", model)
	}
}

func TestAccessPolicyVisibilityAllowlistsRoundTrip(t *testing.T) {
	model := accessPolicyResourceModel{
		Visibilities: []accessPolicyVisibilityModel{
			{Target: accessPolicyTablesTargetModel{TablePatterns: []string{"hr.*"}}, AuthorizeViews: types.BoolValue(false)},
			{Target: accessPolicyTablesTargetModel{TablePatterns: []string{"reporting.headcount"}}, AuthorizeViews: types.BoolValue(true)},
		},
	}
	definition := model.definition()
	want := []client.AccessPolicyVisibility{
		{Target: client.AccessPolicyTarget{TablePatterns: []string{"hr.*"}}},
		{Target: client.AccessPolicyTarget{TablePatterns: []string{"reporting.headcount"}}, AuthorizeViews: true},
	}
	if !reflect.DeepEqual(definition.VisibilityAllowlists, want) {
		t.Errorf("visibility_allowlists = %+v", definition.VisibilityAllowlists)
	}

	var readModel accessPolicyResourceModel
	applyAccessPolicy(&readModel, &client.AccessPolicy{Definition: definition})
	if !reflect.DeepEqual(readModel.Visibilities, model.Visibilities) {
		t.Errorf("visibility_allowlist blocks read back as %+v", readModel.Visibilities)
	}
}

func TestAccessPolicyScopeFollowsCatalogID(t *testing.T) {
	model := accessPolicyResourceModel{EnvironmentID: types.StringValue("env_1"), CatalogID: types.StringNull()}
	if scopeType, scopeID := model.scope(); scopeType != "environment" || scopeID != "env_1" {
		t.Errorf("unset catalog_id: scope = %s %s", scopeType, scopeID)
	}

	model.CatalogID = types.StringValue("db_1")
	if scopeType, scopeID := model.scope(); scopeType != "catalog" || scopeID != "db_1" {
		t.Errorf("catalog_id: scope = %s %s", scopeType, scopeID)
	}

	var readModel accessPolicyResourceModel
	applyAccessPolicy(&readModel, &client.AccessPolicy{EnvironmentID: "env_1", ScopeType: client.AccessPolicyScopeCatalog, ScopeID: "db_1"})
	if readModel.CatalogID.ValueString() != "db_1" {
		t.Errorf("catalog_id read back as %s", readModel.CatalogID)
	}
}
