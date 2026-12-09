package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                     = (*RoleSetResource)(nil)
	_ resource.ResourceWithConfigure        = (*RoleSetResource)(nil)
	_ resource.ResourceWithConfigValidators = (*RoleSetResource)(nil)
	_ resource.ResourceWithIdentity         = (*RoleSetResource)(nil)
	_ resource.ResourceWithImportState      = (*RoleSetResource)(nil)
)

func NewRoleSetResource() resource.Resource {
	return &RoleSetResource{}
}

type RoleSetResource struct {
	client *client.Client
}

type roleSetResourceModel struct {
	ID               types.String     `tfsdk:"id"`
	UserID           types.String     `tfsdk:"user_id"`
	ServiceAccountID types.String     `tfsdk:"service_account_id"`
	Roles            []roleGrantModel `tfsdk:"roles"`
}

type roleGrantModel struct {
	Role       types.String `tfsdk:"role"`
	ResourceID types.String `tfsdk:"resource_id"`
}

func (m roleSetResourceModel) principalRef() client.PrincipalRef {
	return client.PrincipalRef{
		UserID:           m.UserID.ValueString(),
		ServiceAccountID: m.ServiceAccountID.ValueString(),
	}
}

// A role set has no identifier of its own: it is keyed by its principal, and the principal's
// kind selects the API route. The identity therefore carries the same pair as the config —
// exactly one of user_id or service_account_id — and the other stays null.
type roleSetIdentityModel struct {
	UserID           types.String `tfsdk:"user_id"`
	ServiceAccountID types.String `tfsdk:"service_account_id"`
}

func roleSetIdentity(m *roleSetResourceModel) roleSetIdentityModel {
	return roleSetIdentityModel{UserID: m.UserID, ServiceAccountID: m.ServiceAccountID}
}

func (r *RoleSetResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"user_id":            identityschema.StringAttribute{OptionalForImport: true},
			"service_account_id": identityschema.StringAttribute{OptionalForImport: true},
		},
	}
}

const (
	roleSetImportUserPrefix           = "user"
	roleSetImportServiceAccountPrefix = "service_account"
)

// parseRoleSetImportID splits the "user:<id>" / "service_account:<id>" import string. The
// prefix is required because a bare principal id does not say which API route to read from.
func parseRoleSetImportID(importID string) (client.PrincipalRef, bool) {
	kind, id, found := strings.Cut(importID, ":")
	if !found || id == "" {
		return client.PrincipalRef{}, false
	}
	switch kind {
	case roleSetImportUserPrefix:
		return client.PrincipalRef{UserID: id}, true
	case roleSetImportServiceAccountPrefix:
		return client.PrincipalRef{ServiceAccountID: id}, true
	default:
		return client.PrincipalRef{}, false
	}
}

// principalRefFromIdentity requires exactly one of user_id or service_account_id.
func principalRefFromIdentity(ident roleSetIdentityModel) (client.PrincipalRef, error) {
	ref := client.PrincipalRef{
		UserID:           ident.UserID.ValueString(),
		ServiceAccountID: ident.ServiceAccountID.ValueString(),
	}
	switch {
	case ref.UserID != "" && ref.ServiceAccountID != "":
		return client.PrincipalRef{}, fmt.Errorf("set only one of user_id or service_account_id, not both")
	case ref.UserID == "" && ref.ServiceAccountID == "":
		return client.PrincipalRef{}, fmt.Errorf("set one of user_id or service_account_id")
	}
	return ref, nil
}

func toClientGrants(in []roleGrantModel) []client.RoleGrant {
	out := make([]client.RoleGrant, 0, len(in))
	for _, g := range in {
		out = append(out, client.RoleGrant{
			Role:       g.Role.ValueString(),
			ResourceID: g.ResourceID.ValueString(),
		})
	}
	return out
}

func fromClientGrants(in []client.RoleGrant) []roleGrantModel {
	out := make([]roleGrantModel, 0, len(in))
	for _, g := range in {
		m := roleGrantModel{Role: types.StringValue(g.Role)}
		if g.ResourceID == "" {
			m.ResourceID = types.StringNull()
		} else {
			m.ResourceID = types.StringValue(g.ResourceID)
		}
		out = append(out, m)
	}
	return out
}

func (r *RoleSetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role_set"
}

func (r *RoleSetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The complete set of role grants for a single principal (user or service account).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Identifier of the principal these roles belong to.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"user_id": schema.StringAttribute{
				MarkdownDescription: "User this role set applies to. Exactly one of `user_id` or `service_account_id` must be set. Changing this forces a new role set.",
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"service_account_id": schema.StringAttribute{
				MarkdownDescription: "Service account this role set applies to. Exactly one of `user_id` or `service_account_id` must be set. Changing this forces a new role set.",
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"roles": schema.SetNestedAttribute{
				MarkdownDescription: "The full set of role grants for the principal.",
				Required:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"role": schema.StringAttribute{
							MarkdownDescription: "Role identifier, e.g. `organization:member` or `environment:writer`.",
							Required:            true,
						},
						"resource_id": schema.StringAttribute{
							MarkdownDescription: "Resource the role is scoped to. Omit for organization-wide roles.",
							Optional:            true,
						},
					},
				},
			},
		},
	}
}

func (r *RoleSetResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			path.MatchRoot("user_id"),
			path.MatchRoot("service_account_id"),
		),
	}
}

func (r *RoleSetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *client.Client, got %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *RoleSetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan roleSetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	set, err := r.client.PutRoleSet(ctx, plan.principalRef(), toClientGrants(plan.Roles))
	if err != nil {
		resp.Diagnostics.AddError("Error creating role set", err.Error())
		return
	}
	plan.ID = types.StringValue(set.PrincipalID)
	plan.Roles = fromClientGrants(set.Grants)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, roleSetIdentity(&plan))...)
}

func (r *RoleSetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state roleSetResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	set, err := r.client.GetRoleSet(ctx, state.principalRef())
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading role set", err.Error())
		return
	}
	state.Roles = fromClientGrants(set.Grants)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, roleSetIdentity(&state))...)
}

func (r *RoleSetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan roleSetResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	set, err := r.client.PutRoleSet(ctx, plan.principalRef(), toClientGrants(plan.Roles))
	if err != nil {
		resp.Diagnostics.AddError("Error updating role set", err.Error())
		return
	}
	plan.ID = types.StringValue(set.PrincipalID)
	plan.Roles = fromClientGrants(set.Grants)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, roleSetIdentity(&plan))...)
}

// Delete resets the principal's role assignments to the baseline organization:member. A
// principal in the organization always keeps its membership — there is no "no roles" state —
// so removing a managed role set clears the extra grants rather than erasing the principal.
func (r *RoleSetResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state roleSetResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteRoleSet(ctx, state.principalRef()); err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Error deleting role set", err.Error())
	}
}

func (r *RoleSetResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var ref client.PrincipalRef
	if req.ID != "" {
		parsed, ok := parseRoleSetImportID(req.ID)
		if !ok {
			resp.Diagnostics.AddError("Invalid import ID", "expected \"user:<user_id>\" or \"service_account:<service_account_id>\"")
			return
		}
		ref = parsed
	} else {
		var ident roleSetIdentityModel
		resp.Diagnostics.Append(req.Identity.Get(ctx, &ident)...)
		if resp.Diagnostics.HasError() {
			return
		}
		parsed, err := principalRefFromIdentity(ident)
		if err != nil {
			resp.Diagnostics.AddError("Invalid role set import identity", err.Error())
			return
		}
		ref = parsed
	}
	// Only the principal is set here; the post-import Read fills in the roles.
	state := roleSetResourceModel{
		ID:               types.StringValue(ref.UserID + ref.ServiceAccountID),
		UserID:           optString(ref.UserID),
		ServiceAccountID: optString(ref.ServiceAccountID),
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), state.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_id"), state.UserID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("service_account_id"), state.ServiceAccountID)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, roleSetIdentity(&state))...)
}
