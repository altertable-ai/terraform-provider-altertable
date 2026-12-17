package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

const accessPolicyJSON = `{"access_policy":{"id":"ap_1","slug":"pii","name":"PII","description":null,"enabled":true,"scope_type":"environment","scope_id":"env_1","environment_id":"env_1","definition":{"row_filters":[],"masks":[{"target":{"table_patterns":[],"tags":["pii"],"columns":[]},"replacement":{"by_type":[{"type":"VARCHAR","expression":{"sql":"'***'"}}]}}]}}}`

const accessPolicyBindingJSON = `{"access_policy_binding":{"access_policy_id":"ap_1","applies_to_everyone":true,"except":[{"bot_slug":"cousteau"}],"subjects":[]}}`

func TestAccessPolicyCRUDPaths(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/environments/env_1/access_policies/ap_1/binding":
			_, _ = io.WriteString(w, accessPolicyBindingJSON)
		default:
			_, _ = io.WriteString(w, accessPolicyJSON)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "k", "test")
	ctx := context.Background()
	policy, err := c.CreateAccessPolicy(ctx, "env_1", CreateAccessPolicyRequest{Name: "PII", Enabled: true})
	if err != nil {
		t.Fatalf("create: %s", err)
	}
	if policy.Definition.Masks[0].Replacement.ByType[0].Type != "VARCHAR" || policy.ScopeID != "env_1" {
		t.Errorf("unexpected policy %+v", policy)
	}
	if _, err := c.GetAccessPolicy(ctx, "env_1", "pii"); err != nil {
		t.Fatalf("get: %s", err)
	}
	if _, err := c.UpdateAccessPolicy(ctx, "env_1", "ap_1", UpdateAccessPolicyRequest{Name: "PII"}); err != nil {
		t.Fatalf("update: %s", err)
	}
	policyBinding, err := c.GetAccessPolicyBinding(ctx, "env_1", "ap_1")
	if err != nil {
		t.Fatalf("get binding: %s", err)
	}
	if !policyBinding.AppliesToEveryone || policyBinding.Except[0].BotSlug != "cousteau" {
		t.Errorf("unexpected binding %+v", policyBinding)
	}
	if _, err := c.ReplaceAccessPolicyBinding(ctx, "env_1", "ap_1", ReplaceAccessPolicyBindingRequest{AppliesToEveryone: true}); err != nil {
		t.Fatalf("replace binding: %s", err)
	}
	if err := c.ResetAccessPolicyBinding(ctx, "env_1", "ap_1"); err != nil {
		t.Fatalf("reset binding: %s", err)
	}
	if err := c.DeleteAccessPolicy(ctx, "env_1", "ap_1"); err != nil {
		t.Fatalf("delete: %s", err)
	}
	want := []string{
		"POST /environments/env_1/access_policies",
		"GET /environments/env_1/access_policies/pii",
		"PATCH /environments/env_1/access_policies/ap_1",
		"GET /environments/env_1/access_policies/ap_1/binding",
		"PUT /environments/env_1/access_policies/ap_1/binding",
		"DELETE /environments/env_1/access_policies/ap_1/binding",
		"DELETE /environments/env_1/access_policies/ap_1",
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Errorf("paths[%d] = %q, want %q", i, paths[i], want[i])
		}
	}
}

func TestReplaceAccessPolicyBindingSendsOnlyTheListOfItsMode(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = io.WriteString(w, accessPolicyBindingJSON)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "k", "test")
	_, err := c.ReplaceAccessPolicyBinding(context.Background(), "env_1", "ap_1", ReplaceAccessPolicyBindingRequest{
		AppliesToEveryone: true,
		Except:            []AccessPolicySubject{{UserID: "usr_1"}, {BotSlug: "cousteau"}},
	})
	if err != nil {
		t.Fatalf("replace binding: %s", err)
	}
	if _, ok := body["subjects"]; ok {
		t.Errorf("subjects sent for a binding that applies to everyone: %v", body)
	}
	except, _ := json.Marshal(body["except"])
	if string(except) != `[{"user_id":"usr_1"},{"bot_slug":"cousteau"}]` {
		t.Errorf("except = %s", except)
	}
}
