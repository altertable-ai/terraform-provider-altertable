package provider

import (
	"context"
	"fmt"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                     = (*AccessPolicyBindingResource)(nil)
	_ resource.ResourceWithConfigure        = (*AccessPolicyBindingResource)(nil)
	_ resource.ResourceWithConfigValidators = (*AccessPolicyBindingResource)(nil)
	_ resource.ResourceWithImportState      = (*AccessPolicyBindingResource)(nil)
	_ resource.ResourceWithIdentity         = (*AccessPolicyBindingResource)(nil)
)

func NewAccessPolicyBindingResource() resource.Resource { return &AccessPolicyBindingResource{} }

type AccessPolicyBindingResource struct{ client *client.Client }

type accessPolicyBindingResourceModel struct {
	ID                types.String               `tfsdk:"id"`
	EnvironmentID     types.String               `tfsdk:"environment_id"`
	AccessPolicyID    types.String               `tfsdk:"access_policy_id"`
	AppliesToEveryone types.Bool                 `tfsdk:"applies_to_everyone"`
	Except            []accessPolicySubjectModel `tfsdk:"except"`
	Subjects          []accessPolicySubjectModel `tfsdk:"subjects"`
}

type accessPolicySubjectModel struct {
	UserID           types.String `tfsdk:"user_id"`
	ServiceAccountID types.String `tfsdk:"service_account_id"`
	BotSlug          types.String `tfsdk:"bot_slug"`
}

type accessPolicyBindingIdentityModel struct {
	EnvironmentID  types.String `tfsdk:"environment_id"`
	AccessPolicyID types.String `tfsdk:"access_policy_id"`
}

func accessPolicyBindingIdentity(m *accessPolicyBindingResourceModel) accessPolicyBindingIdentityModel {
	return accessPolicyBindingIdentityModel{EnvironmentID: m.EnvironmentID, AccessPolicyID: m.AccessPolicyID}
}

func (r *AccessPolicyBindingResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"environment_id":   identityschema.StringAttribute{RequiredForImport: true},
			"access_policy_id": identityschema.StringAttribute{RequiredForImport: true},
		},
	}
}

func (r *AccessPolicyBindingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_access_policy_binding"
}

func (r *AccessPolicyBindingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Who an `altertable_access_policy` applies to: everyone but the `except` principals, or only the `subjects`. " +
			"\"Everyone\" covers every user, service account and bot opening a session in the environment, including those created later. " +
			"A policy has one binding; destroying it makes the policy apply to nobody.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Identifier of the binding: the id of its access policy.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"environment_id": schema.StringAttribute{
				MarkdownDescription: "Environment of the access policy. Changing this forces a new binding.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"access_policy_id": schema.StringAttribute{
				MarkdownDescription: "Access policy this binding targets. Changing this forces a new binding.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"applies_to_everyone": schema.BoolAttribute{
				MarkdownDescription: "`true`: the policy applies to everyone but the `except` principals. `false`: only to the `subjects`.",
				Required:            true,
			},
			"except": accessPolicySubjectsAttribute(
				"Principals the policy does not apply to. Only with `applies_to_everyone = true`; an empty set excepts nobody.",
				nil,
			),
			"subjects": accessPolicySubjectsAttribute(
				"The only principals the policy applies to. Required, and not empty, with `applies_to_everyone = false`.",
				[]validator.Set{setvalidator.SizeAtLeast(1)},
			),
		},
	}
}

func accessPolicySubjectsAttribute(description string, setValidators []validator.Set) schema.SetNestedAttribute {
	reference := []validator.String{stringvalidator.LengthAtLeast(1)}
	return schema.SetNestedAttribute{
		MarkdownDescription: description + " Each principal sets exactly one of `user_id`, `service_account_id` or `bot_slug`.",
		Optional:            true,
		Validators:          setValidators,
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"user_id": schema.StringAttribute{
					MarkdownDescription: "A user id, such as `data.altertable_user.x.id`.",
					Optional:            true,
					Validators: append([]validator.String{stringvalidator.ExactlyOneOf(
						path.MatchRelative().AtParent().AtName("service_account_id"),
						path.MatchRelative().AtParent().AtName("bot_slug"),
					)}, reference...),
				},
				"service_account_id": schema.StringAttribute{
					MarkdownDescription: "A service account id, such as `altertable_service_account.x.id`.",
					Optional:            true,
					Validators:          reference,
				},
				"bot_slug": schema.StringAttribute{
					MarkdownDescription: "The slug of a bot of the environment, such as `cousteau`.",
					Optional:            true,
					Validators:          reference,
				},
			},
		},
	}
}

func (r *AccessPolicyBindingResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{accessPolicyBindingModeValidator{}}
}

// accessPolicyBindingModeValidator allows except only for a binding that applies to everyone, and
// requires subjects for one that does not, as the API does.
type accessPolicyBindingModeValidator struct{}

func (v accessPolicyBindingModeValidator) Description(_ context.Context) string {
	return "except needs applies_to_everyone = true; subjects needs applies_to_everyone = false"
}

func (v accessPolicyBindingModeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v accessPolicyBindingModeValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var appliesToEveryone types.Bool
	var except, subjects types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("applies_to_everyone"), &appliesToEveryone)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("except"), &except)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("subjects"), &subjects)...)
	if resp.Diagnostics.HasError() || appliesToEveryone.IsNull() || appliesToEveryone.IsUnknown() {
		return
	}
	if appliesToEveryone.ValueBool() {
		if !subjects.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("subjects"), "Invalid access policy binding",
				"subjects is only allowed with applies_to_everyone = false; list the principals excepted in except.")
		}
		return
	}
	if !except.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("except"), "Invalid access policy binding",
			"except is only allowed with applies_to_everyone = true.")
	}
	if subjects.IsNull() {
		resp.Diagnostics.AddAttributeError(path.Root("subjects"), "Invalid access policy binding",
			"subjects is required with applies_to_everyone = false: name the principals the policy applies to.")
	}
}

func (r *AccessPolicyBindingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// Create and Update keep the planned principals in state as written: the API accepted them, and
// it would return a user named by an iac_id under its user id.
func (r *AccessPolicyBindingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan accessPolicyBindingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.replaceBinding(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Error creating access policy binding", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, accessPolicyBindingIdentity(&plan))...)
}

func (r *AccessPolicyBindingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan accessPolicyBindingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.replaceBinding(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Error updating access policy binding", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, accessPolicyBindingIdentity(&plan))...)
}

func (r *AccessPolicyBindingResource) replaceBinding(ctx context.Context, plan *accessPolicyBindingResourceModel) error {
	_, err := r.client.ReplaceAccessPolicyBinding(ctx, plan.EnvironmentID.ValueString(), plan.AccessPolicyID.ValueString(),
		client.ReplaceAccessPolicyBindingRequest{
			AppliesToEveryone: plan.AppliesToEveryone.ValueBool(),
			Except:            clientSubjects(plan.Except),
			Subjects:          clientSubjects(plan.Subjects),
		})
	if err != nil {
		return err
	}
	plan.ID = plan.AccessPolicyID
	return nil
}

func (r *AccessPolicyBindingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state accessPolicyBindingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	policyBinding, err := r.client.GetAccessPolicyBinding(ctx, state.EnvironmentID.ValueString(), state.AccessPolicyID.ValueString())
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading access policy binding", err.Error())
		return
	}
	applyAccessPolicyBinding(&state, policyBinding)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, accessPolicyBindingIdentity(&state))...)
}

// Delete makes the policy apply to nobody: a policy always has a binding.
func (r *AccessPolicyBindingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state accessPolicyBindingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.ResetAccessPolicyBinding(ctx, state.EnvironmentID.ValueString(), state.AccessPolicyID.ValueString())
	if err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Error deleting access policy binding", err.Error())
	}
}

func (r *AccessPolicyBindingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	var env, accessPolicyID string
	if req.ID != "" {
		parsedEnv, parsedID, ok := parseEnvScopedImportID(req.ID)
		if !ok {
			resp.Diagnostics.AddError("Invalid import ID", "expected \"environment_id:access_policy_id\"")
			return
		}
		env, accessPolicyID = parsedEnv, parsedID
	} else {
		var ident accessPolicyBindingIdentityModel
		resp.Diagnostics.Append(req.Identity.Get(ctx, &ident)...)
		if resp.Diagnostics.HasError() {
			return
		}
		env, accessPolicyID = ident.EnvironmentID.ValueString(), ident.AccessPolicyID.ValueString()
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_id"), env)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("access_policy_id"), accessPolicyID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), accessPolicyID)...)
}

func clientSubjects(subjects []accessPolicySubjectModel) []client.AccessPolicySubject {
	if len(subjects) == 0 {
		return nil
	}
	out := make([]client.AccessPolicySubject, 0, len(subjects))
	for _, subject := range subjects {
		out = append(out, client.AccessPolicySubject{
			UserID:           subject.UserID.ValueString(),
			ServiceAccountID: subject.ServiceAccountID.ValueString(),
			BotSlug:          subject.BotSlug.ValueString(),
		})
	}
	return out
}

func applyAccessPolicyBinding(m *accessPolicyBindingResourceModel, policyBinding *client.AccessPolicyBinding) {
	m.ID = types.StringValue(policyBinding.AccessPolicyID)
	m.AccessPolicyID = types.StringValue(policyBinding.AccessPolicyID)
	m.AppliesToEveryone = types.BoolValue(policyBinding.AppliesToEveryone)
	m.Except = exceptModels(m.Except, policyBinding.Except)
	m.Subjects = subjectModels(policyBinding.Subjects)
}

// exceptModels reads no exception back as the prior state wrote it: an empty set and an omitted
// except both mean the policy excepts nobody, and the API answers both with [].
func exceptModels(prior []accessPolicySubjectModel, excepted []client.AccessPolicySubject) []accessPolicySubjectModel {
	if len(excepted) == 0 && prior != nil {
		return []accessPolicySubjectModel{}
	}
	return subjectModels(excepted)
}

// subjectModels maps no principal to a null set, as a config that leaves the list out.
func subjectModels(subjects []client.AccessPolicySubject) []accessPolicySubjectModel {
	if len(subjects) == 0 {
		return nil
	}
	out := make([]accessPolicySubjectModel, 0, len(subjects))
	for _, subject := range subjects {
		out = append(out, accessPolicySubjectModel{
			UserID:           optString(subject.UserID),
			ServiceAccountID: optString(subject.ServiceAccountID),
			BotSlug:          optString(subject.BotSlug),
		})
	}
	return out
}
