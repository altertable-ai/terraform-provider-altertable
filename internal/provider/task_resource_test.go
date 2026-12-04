package provider

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// taskProtocol drives the altertable_task resource through the plugin protocol, the way Terraform does,
// so write-only values reach the provider exactly as they would from a real configuration.
type taskProtocol struct {
	t          *testing.T
	server     tfprotov6.ProviderServer
	objectType tftypes.Object
}

func newTaskProtocol(t *testing.T) *taskProtocol {
	t.Helper()
	server, err := providerserver.NewProtocol6WithError(New("test")())()
	if err != nil {
		t.Fatalf("create server: %s", err)
	}
	schemaResp, err := server.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("GetProviderSchema: %s", err)
	}
	objectType, ok := schemaResp.ResourceSchemas["altertable_task"].ValueType().(tftypes.Object)
	if !ok {
		t.Fatal("altertable_task schema is not an object")
	}
	return &taskProtocol{t: t, server: server, objectType: objectType}
}

// object builds a value of objectType where every attribute absent from attributes is null.
func object(objectType tftypes.Object, attributes map[string]tftypes.Value) tftypes.Value {
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		if value, ok := attributes[name]; ok {
			values[name] = value
		} else {
			values[name] = tftypes.NewValue(attributeType, nil)
		}
	}
	return tftypes.NewValue(objectType, values)
}

func (p *taskProtocol) nested(name string, attributes map[string]tftypes.Value) tftypes.Value {
	return object(p.objectType.AttributeTypes[name].(tftypes.Object), attributes)
}

func stringValue(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }

func stringSetValue(values ...string) tftypes.Value {
	elements := make([]tftypes.Value, 0, len(values))
	for _, v := range values {
		elements = append(elements, stringValue(v))
	}
	return tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, elements)
}

func stringMapValue(values map[string]string) tftypes.Value {
	elements := map[string]tftypes.Value{}
	for k, v := range values {
		elements[k] = stringValue(v)
	}
	return tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, elements)
}

func (p *taskProtocol) serviceAccountRunAs() tftypes.Value {
	return p.nested("run_as", map[string]tftypes.Value{
		"mode":               stringValue(runAsModeServiceAccount),
		"service_account_id": stringValue("sa_1"),
	})
}

func (p *taskProtocol) sandboxedScriptConfig(attributes map[string]tftypes.Value) map[string]tftypes.Value {
	config := map[string]tftypes.Value{
		"environment_id":   stringValue("env_1"),
		"run_as":           p.serviceAccountRunAs(),
		"sandboxed_script": p.nested("sandboxed_script", map[string]tftypes.Value{"script": stringValue("./sync.sh"), "allow_overlapping_runs": tftypes.NewValue(tftypes.Bool, false)}),
	}
	for k, v := range attributes {
		config[k] = v
	}
	return config
}

func dynamicValue(t *testing.T, objectType tftypes.Object, value tftypes.Value) *tfprotov6.DynamicValue {
	t.Helper()
	dv, err := tfprotov6.NewDynamicValue(objectType, value)
	if err != nil {
		t.Fatalf("dynamic value: %s", err)
	}
	return &dv
}

// plan runs PlanResourceChange. As Terraform does, the proposed new state is the configuration without
// its write-only attributes.
func (p *taskProtocol) plan(prior tftypes.Value, config map[string]tftypes.Value) (map[string]tftypes.Value, *tfprotov6.PlanResourceChangeResponse) {
	p.t.Helper()
	proposed := map[string]tftypes.Value{}
	for k, v := range config {
		if k != "secrets_wo" {
			proposed[k] = v
		}
	}
	if !prior.IsNull() {
		var priorAttributes map[string]tftypes.Value
		_ = prior.As(&priorAttributes)
		for _, computed := range []string{"id", "slug", "url", "created_at", "updated_at", "title", "active", "secret_names"} {
			if _, ok := proposed[computed]; !ok {
				proposed[computed] = priorAttributes[computed]
			}
		}
	}
	resp, err := p.server.PlanResourceChange(context.Background(), &tfprotov6.PlanResourceChangeRequest{
		TypeName:         "altertable_task",
		PriorState:       dynamicValue(p.t, p.objectType, prior),
		ProposedNewState: dynamicValue(p.t, p.objectType, object(p.objectType, proposed)),
		Config:           dynamicValue(p.t, p.objectType, object(p.objectType, config)),
	})
	if err != nil {
		p.t.Fatalf("PlanResourceChange: %s", err)
	}
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			p.t.Fatalf("plan diagnostic: %s: %s", d.Summary, d.Detail)
		}
	}
	planned, err := resp.PlannedState.Unmarshal(p.objectType)
	if err != nil {
		p.t.Fatalf("unmarshal planned state: %s", err)
	}
	var attributes map[string]tftypes.Value
	if err := planned.As(&attributes); err != nil {
		p.t.Fatalf("planned state: %s", err)
	}
	return attributes, resp
}

func setStringsOf(t *testing.T, value tftypes.Value) []string {
	t.Helper()
	if !value.IsKnown() {
		t.Fatalf("set is unknown")
	}
	var elements []tftypes.Value
	if err := value.As(&elements); err != nil {
		t.Fatalf("set: %s", err)
	}
	out := make([]string, 0, len(elements))
	for _, element := range elements {
		var s string
		_ = element.As(&s)
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func (p *taskProtocol) priorState(attributes map[string]tftypes.Value) tftypes.Value {
	state := map[string]tftypes.Value{
		"id":               stringValue("tsk_1"),
		"slug":             stringValue("TSK-1"),
		"url":              stringValue("https://app/tasks/TSK-1"),
		"created_at":       stringValue("2026-01-01T00:00:00Z"),
		"updated_at":       stringValue("2026-01-01T00:00:00Z"),
		"title":            stringValue("Sync"),
		"active":           tftypes.NewValue(tftypes.Bool, true),
		"environment_id":   stringValue("env_1"),
		"run_as":           p.serviceAccountRunAs(),
		"sandboxed_script": p.nested("sandboxed_script", map[string]tftypes.Value{"script": stringValue("./sync.sh"), "allow_overlapping_runs": tftypes.NewValue(tftypes.Bool, false)}),
		"secret_names":     stringSetValue("SECRET_A"),
	}
	for k, v := range attributes {
		state[k] = v
	}
	return object(p.objectType, state)
}

func TestTaskPlanReadsWriteOnlySecretNamesFromConfig(t *testing.T) {
	p := newTaskProtocol(t)

	planned, _ := p.plan(tftypes.NewValue(p.objectType, nil), p.sandboxedScriptConfig(map[string]tftypes.Value{
		"secrets_wo": stringMapValue(map[string]string{"SECRET_B": "b", "SECRET_A": "a"}),
	}))

	if got := setStringsOf(t, planned["secret_names"]); strings.Join(got, ",") != "SECRET_A,SECRET_B" {
		t.Errorf("secret_names = %v, want the keys of secrets_wo", got)
	}
	if !planned["secrets_wo"].IsNull() {
		t.Error("secrets_wo must stay null in the plan")
	}
}

func TestTaskPlanUpdatesWhenSecretNamesChange(t *testing.T) {
	p := newTaskProtocol(t)

	planned, _ := p.plan(p.priorState(nil), p.sandboxedScriptConfig(map[string]tftypes.Value{
		"secrets_wo": stringMapValue(map[string]string{"SECRET_A": "a", "SECRET_B": "b"}),
	}))

	if got := setStringsOf(t, planned["secret_names"]); strings.Join(got, ",") != "SECRET_A,SECRET_B" {
		t.Errorf("secret_names = %v, want [SECRET_A SECRET_B]", got)
	}
	if planned["updated_at"].IsKnown() {
		t.Error("updated_at must be unknown when the secret names are the only change")
	}
}

func TestTaskPlanKeepsSecretNamesWithoutSecretsWO(t *testing.T) {
	p := newTaskProtocol(t)

	planned, _ := p.plan(p.priorState(nil), p.sandboxedScriptConfig(nil))

	if got := setStringsOf(t, planned["secret_names"]); strings.Join(got, ",") != "SECRET_A" {
		t.Errorf("secret_names = %v, want the saved names kept", got)
	}
	if !planned["updated_at"].IsKnown() {
		t.Error("updated_at must stay known when nothing changes")
	}
}

func TestTaskPlanUnknownSecretsWOMakesSecretNamesUnknown(t *testing.T) {
	p := newTaskProtocol(t)

	planned, _ := p.plan(p.priorState(nil), p.sandboxedScriptConfig(map[string]tftypes.Value{
		"secrets_wo": tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, tftypes.UnknownValue),
	}))

	if planned["secret_names"].IsKnown() {
		t.Error("secret_names must be unknown while secrets_wo is")
	}
}

func TestTaskPlanServiceAccountIDFollowsRunAsMode(t *testing.T) {
	p := newTaskProtocol(t)
	specificPermissions := func(serviceAccountID tftypes.Value) tftypes.Value {
		return p.nested("run_as", map[string]tftypes.Value{
			"mode": stringValue(runAsModeSpecificPermissions),
			"roles": tftypes.NewValue(p.objectType.AttributeTypes["run_as"].(tftypes.Object).AttributeTypes["roles"], []tftypes.Value{
				object(p.objectType.AttributeTypes["run_as"].(tftypes.Object).AttributeTypes["roles"].(tftypes.Set).ElementType.(tftypes.Object), map[string]tftypes.Value{
					"role": stringValue("environment:reader"), "resource_id": stringValue("env_1"),
				}),
			}),
			"service_account_id": serviceAccountID,
		})
	}
	runAsServiceAccountID := func(planned map[string]tftypes.Value) tftypes.Value {
		var runAs map[string]tftypes.Value
		_ = planned["run_as"].As(&runAs)
		return runAs["service_account_id"]
	}
	prior := p.priorState(map[string]tftypes.Value{"run_as": specificPermissions(stringValue("sa_dedicated"))})

	kept, _ := p.plan(prior, p.sandboxedScriptConfig(map[string]tftypes.Value{"run_as": specificPermissions(tftypes.NewValue(tftypes.String, nil))}))
	if !runAsServiceAccountID(kept).Equal(stringValue("sa_dedicated")) {
		t.Errorf("service_account_id = %v, want the dedicated account kept", runAsServiceAccountID(kept))
	}

	switched, _ := p.plan(prior, p.sandboxedScriptConfig(nil))
	if !runAsServiceAccountID(switched).Equal(stringValue("sa_1")) {
		t.Errorf("service_account_id = %v, want the configured account once running as it", runAsServiceAccountID(switched))
	}
}

func TestTaskPlanReplacesOnTypeChange(t *testing.T) {
	p := newTaskProtocol(t)

	_, resp := p.plan(p.priorState(nil), map[string]tftypes.Value{
		"environment_id": stringValue("env_1"),
		"run_as":         p.serviceAccountRunAs(),
		"ask_ai":         p.nested("ask_ai", map[string]tftypes.Value{"instructions": stringValue("Check revenue")}),
	})

	if len(resp.RequiresReplace) == 0 {
		t.Error("switching from sandboxed_script to ask_ai must replace the task")
	}
}

func (p *taskProtocol) validationErrors(config map[string]tftypes.Value) []string {
	p.t.Helper()
	resp, err := p.server.ValidateResourceConfig(context.Background(), &tfprotov6.ValidateResourceConfigRequest{
		TypeName:           "altertable_task",
		Config:             dynamicValue(p.t, p.objectType, object(p.objectType, config)),
		ClientCapabilities: &tfprotov6.ValidateResourceConfigClientCapabilities{WriteOnlyAttributesAllowed: true},
	})
	if err != nil {
		p.t.Fatalf("ValidateResourceConfig: %s", err)
	}
	var summaries []string
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			summaries = append(summaries, d.Summary)
		}
	}
	return summaries
}

func TestTaskValidation(t *testing.T) {
	p := newTaskProtocol(t)
	runAs := func(attributes map[string]tftypes.Value) map[string]tftypes.Value {
		return p.sandboxedScriptConfig(map[string]tftypes.Value{"run_as": p.nested("run_as", attributes)})
	}
	dbtRunConfig := func(attributes map[string]tftypes.Value) map[string]tftypes.Value {
		dbtRun := map[string]tftypes.Value{
			"repository": object(p.objectType.AttributeTypes["dbt_run"].(tftypes.Object).AttributeTypes["repository"].(tftypes.Object), map[string]tftypes.Value{
				"provider": stringValue("github"), "repo_full_name": stringValue("acme/dbt"),
			}),
			"target_database_id": stringValue("db_1"),
			"target_schema":      stringValue("analytics"),
			"dbt_select":         stringValue("tag:nightly"),
		}
		for k, v := range attributes {
			dbtRun[k] = v
		}
		return map[string]tftypes.Value{
			"environment_id": stringValue("env_1"),
			"run_as":         p.serviceAccountRunAs(),
			"dbt_run":        p.nested("dbt_run", dbtRun),
		}
	}
	cases := []struct {
		name        string
		config      map[string]tftypes.Value
		wantSummary string
	}{
		{"valid sandboxed script with secrets", p.sandboxedScriptConfig(map[string]tftypes.Value{
			"secrets_wo": stringMapValue(map[string]string{"SECRET_A": "a"}),
		}), ""},
		{"no type", map[string]tftypes.Value{
			"environment_id": stringValue("env_1"),
			"run_as":         p.serviceAccountRunAs(),
		}, "Missing Attribute Configuration"},
		{"two types", p.sandboxedScriptConfig(map[string]tftypes.Value{
			"ask_ai": p.nested("ask_ai", map[string]tftypes.Value{"instructions": stringValue("x")}),
		}), "Invalid Attribute Combination"},
		{"specific permissions without roles", runAs(map[string]tftypes.Value{"mode": stringValue(runAsModeSpecificPermissions)}), "Missing roles"},
		{"specific permissions with a service account", runAs(map[string]tftypes.Value{
			"mode":               stringValue(runAsModeSpecificPermissions),
			"roles":              tftypes.NewValue(p.objectType.AttributeTypes["run_as"].(tftypes.Object).AttributeTypes["roles"], []tftypes.Value{}),
			"service_account_id": stringValue("sa_1"),
		}), "Unexpected service account"},
		{"service account without its id", runAs(map[string]tftypes.Value{"mode": stringValue(runAsModeServiceAccount)}), "Missing service account"},
		{"service account with roles", runAs(map[string]tftypes.Value{
			"mode":               stringValue(runAsModeServiceAccount),
			"roles":              tftypes.NewValue(p.objectType.AttributeTypes["run_as"].(tftypes.Object).AttributeTypes["roles"], []tftypes.Value{}),
			"service_account_id": stringValue("sa_1"),
		}), "Unexpected roles"},
		{"running as the creator", runAs(map[string]tftypes.Value{"mode": stringValue(runAsModeCreator)}), "Invalid Attribute Value Match"},
		{"secrets on an ask_ai task", map[string]tftypes.Value{
			"environment_id": stringValue("env_1"),
			"run_as":         p.serviceAccountRunAs(),
			"ask_ai":         p.nested("ask_ai", map[string]tftypes.Value{"instructions": stringValue("x")}),
			"secrets_wo":     stringMapValue(map[string]string{"SECRET_A": "a"}),
		}, "Secrets not supported by this task type"},
		{"invalid dbt_vars", dbtRunConfig(map[string]tftypes.Value{"dbt_vars": stringValue("[1, 2]")}), "Invalid dbt_vars"},
		{"null dbt_vars", dbtRunConfig(map[string]tftypes.Value{"dbt_vars": stringValue("null")}), "Invalid dbt_vars"},
		{"valid dbt_vars", dbtRunConfig(map[string]tftypes.Value{"dbt_vars": stringValue(`{"start_date":"2024-01-01"}`)}), ""},
		{"specific permissions with no role", runAs(map[string]tftypes.Value{
			"mode":  stringValue(runAsModeSpecificPermissions),
			"roles": tftypes.NewValue(p.objectType.AttributeTypes["run_as"].(tftypes.Object).AttributeTypes["roles"], []tftypes.Value{}),
		}), "Invalid Attribute Value"},
		{"empty dlt_run instructions", map[string]tftypes.Value{
			"environment_id": stringValue("env_1"),
			"run_as":         p.serviceAccountRunAs(),
			"dlt_run": p.nested("dlt_run", map[string]tftypes.Value{
				"target_database_id": stringValue("db_1"),
				"target_schema":      stringValue("raw"),
				"instructions":       stringValue(""),
			}),
		}, "Invalid Attribute Value Length"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			summaries := p.validationErrors(tc.config)
			if tc.wantSummary == "" {
				if len(summaries) > 0 {
					t.Fatalf("unexpected errors: %v", summaries)
				}
				return
			}
			for _, summary := range summaries {
				if summary == tc.wantSummary {
					return
				}
			}
			t.Errorf("errors = %v, want %q", summaries, tc.wantSummary)
		})
	}
}
