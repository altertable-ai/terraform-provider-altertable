package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// validateAccessPolicyBindingConfig runs the provider's config validation for an
// altertable_access_policy_binding whose except and subjects list the given principals.
func validateAccessPolicyBindingConfig(t *testing.T, appliesToEveryone bool, except, subjects []map[string]string) []*tfprotov6.Diagnostic {
	t.Helper()
	ctx := context.Background()
	server, err := providerserver.NewProtocol6WithError(New("test")())()
	if err != nil {
		t.Fatalf("create server: %s", err)
	}
	schemaResp, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("GetProviderSchema: %s", err)
	}
	objectType := schemaResp.ResourceSchemas["altertable_access_policy_binding"].ValueType().(tftypes.Object)
	setType := objectType.AttributeTypes["except"].(tftypes.Set)

	config := object(objectType, map[string]tftypes.Value{
		"environment_id":      stringValue("env_1"),
		"access_policy_id":    stringValue("ap_1"),
		"applies_to_everyone": tftypes.NewValue(tftypes.Bool, appliesToEveryone),
		"except":              subjectSetValue(setType, except),
		"subjects":            subjectSetValue(setType, subjects),
	})
	resp, err := server.ValidateResourceConfig(ctx, &tfprotov6.ValidateResourceConfigRequest{
		TypeName: "altertable_access_policy_binding",
		Config:   dynamicValue(t, objectType, config),
	})
	if err != nil {
		t.Fatalf("ValidateResourceConfig: %s", err)
	}
	return resp.Diagnostics
}

func subjectSetValue(setType tftypes.Set, subjects []map[string]string) tftypes.Value {
	if subjects == nil {
		return tftypes.NewValue(setType, nil)
	}
	subjectType := setType.ElementType.(tftypes.Object)
	elements := make([]tftypes.Value, 0, len(subjects))
	for _, subject := range subjects {
		attributes := map[string]tftypes.Value{}
		for name, value := range subject {
			attributes[name] = stringValue(value)
		}
		elements = append(elements, object(subjectType, attributes))
	}
	return tftypes.NewValue(setType, elements)
}

func TestAccessPolicyBindingValidateConfig(t *testing.T) {
	cousteau := map[string]string{"bot_slug": "cousteau"}
	user := map[string]string{"user_id": "usr_1"}
	cases := []struct {
		name              string
		appliesToEveryone bool
		except, subjects  []map[string]string
		wantError         string
	}{
		{name: "everyone", appliesToEveryone: true},
		{name: "everyone with no exception", appliesToEveryone: true, except: []map[string]string{}},
		{name: "no subject", subjects: []map[string]string{}, wantError: "at least 1"},
		{name: "everyone except a user and Cousteau", appliesToEveryone: true, except: []map[string]string{user, cousteau}},
		{name: "only a user", subjects: []map[string]string{user}},
		{name: "nobody", wantError: "subjects is required"},
		{name: "subjects of everyone", appliesToEveryone: true, subjects: []map[string]string{user}, wantError: "subjects is only allowed"},
		{name: "except without everyone", except: []map[string]string{user}, subjects: []map[string]string{cousteau}, wantError: "except is only allowed"},
		{name: "two references", subjects: []map[string]string{{"user_id": "usr_1", "bot_slug": "cousteau"}}, wantError: "Invalid Attribute Combination"},
		{name: "no reference", subjects: []map[string]string{{}}, wantError: "Invalid Attribute Combination"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var messages []string
			for _, diagnostic := range validateAccessPolicyBindingConfig(t, tc.appliesToEveryone, tc.except, tc.subjects) {
				if diagnostic.Severity == tfprotov6.DiagnosticSeverityError {
					messages = append(messages, diagnostic.Summary+": "+diagnostic.Detail)
				}
			}
			joined := strings.Join(messages, "\n")
			if tc.wantError == "" && len(messages) > 0 {
				t.Errorf("unexpected errors:\n%s", joined)
			}
			if tc.wantError != "" && !strings.Contains(joined, tc.wantError) {
				t.Errorf("want an error containing %q, got:\n%s", tc.wantError, joined)
			}
		})
	}
}

func TestApplyAccessPolicyBindingKeepsAnEmptyExcept(t *testing.T) {
	policyBinding := &client.AccessPolicyBinding{AccessPolicyID: "ap_1", AppliesToEveryone: true}

	written := accessPolicyBindingResourceModel{Except: []accessPolicySubjectModel{}}
	applyAccessPolicyBinding(&written, policyBinding)
	if written.Except == nil || len(written.Except) != 0 {
		t.Errorf("except = [] must read back as an empty set, got %#v", written.Except)
	}

	omitted := accessPolicyBindingResourceModel{}
	applyAccessPolicyBinding(&omitted, policyBinding)
	if omitted.Except != nil {
		t.Errorf("an omitted except must read back as null, got %#v", omitted.Except)
	}
}
