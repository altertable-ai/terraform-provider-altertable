package provider

import (
	"testing"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestToFromClientGrantsRoundTrip(t *testing.T) {
	in := []roleGrantModel{
		{Role: types.StringValue("organization:member"), ResourceID: types.StringNull()},
		{Role: types.StringValue("environment:writer"), ResourceID: types.StringValue("env_1")},
	}
	got := fromClientGrants(toClientGrants(in))
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Role.ValueString() != "organization:member" || !got[0].ResourceID.IsNull() {
		t.Errorf("grant[0] = %+v, want org:member with null resource_id", got[0])
	}
	if got[1].Role.ValueString() != "environment:writer" || got[1].ResourceID.ValueString() != "env_1" {
		t.Errorf("grant[1] = %+v, want environment:writer/env_1", got[1])
	}
}

func TestPrincipalRefSelectsSetField(t *testing.T) {
	m := roleSetResourceModel{
		UserID:           types.StringNull(),
		ServiceAccountID: types.StringValue("sa_1"),
	}
	ref := m.principalRef()
	if ref.ServiceAccountID != "sa_1" || ref.UserID != "" {
		t.Fatalf("ref = %+v", ref)
	}
}

func TestParseRoleSetImportID(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		want   client.PrincipalRef
		wantOK bool
	}{
		{"user", "user:u_1", client.PrincipalRef{UserID: "u_1"}, true},
		{"service account", "service_account:sa_1", client.PrincipalRef{ServiceAccountID: "sa_1"}, true},
		{"colon in id is preserved", "user:u:1", client.PrincipalRef{UserID: "u:1"}, true},
		{"bare id", "sa_1", client.PrincipalRef{}, false},
		{"unknown kind", "group:g_1", client.PrincipalRef{}, false},
		{"empty id", "user:", client.PrincipalRef{}, false},
		{"empty", "", client.PrincipalRef{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseRoleSetImportID(tt.in)
			if ok != tt.wantOK || got != tt.want {
				t.Fatalf("parseRoleSetImportID(%q) = (%+v,%v), want (%+v,%v)", tt.in, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestPrincipalRefFromIdentity(t *testing.T) {
	tests := []struct {
		name    string
		in      roleSetIdentityModel
		want    client.PrincipalRef
		wantErr bool
	}{
		{"user", roleSetIdentityModel{UserID: types.StringValue("u_1"), ServiceAccountID: types.StringNull()}, client.PrincipalRef{UserID: "u_1"}, false},
		{"service account", roleSetIdentityModel{UserID: types.StringNull(), ServiceAccountID: types.StringValue("sa_1")}, client.PrincipalRef{ServiceAccountID: "sa_1"}, false},
		{"both", roleSetIdentityModel{UserID: types.StringValue("u_1"), ServiceAccountID: types.StringValue("sa_1")}, client.PrincipalRef{}, true},
		{"neither", roleSetIdentityModel{UserID: types.StringNull(), ServiceAccountID: types.StringNull()}, client.PrincipalRef{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := principalRefFromIdentity(tt.in)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("principalRefFromIdentity(%+v) = (%+v,%v), want (%+v, err=%v)", tt.in, got, err, tt.want, tt.wantErr)
			}
		})
	}
}
