package provider

import (
	"context"
	"fmt"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*AccessPolicyResource)(nil)
	_ resource.ResourceWithConfigure   = (*AccessPolicyResource)(nil)
	_ resource.ResourceWithImportState = (*AccessPolicyResource)(nil)
	_ resource.ResourceWithIdentity    = (*AccessPolicyResource)(nil)
)

func NewAccessPolicyResource() resource.Resource { return &AccessPolicyResource{} }

type AccessPolicyResource struct{ client *client.Client }

type accessPolicyIdentityModel struct {
	EnvironmentID types.String `tfsdk:"environment_id"`
	ID            types.String `tfsdk:"id"`
}

func accessPolicyIdentity(m *accessPolicyResourceModel) accessPolicyIdentityModel {
	return accessPolicyIdentityModel{EnvironmentID: m.EnvironmentID, ID: m.ID}
}

func (r *AccessPolicyResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"environment_id": identityschema.StringAttribute{RequiredForImport: true},
			"id":             identityschema.StringAttribute{RequiredForImport: true},
		},
	}
}

func (r *AccessPolicyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_access_policy"
}

func (r *AccessPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	computedStr := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	tablePatternsHelp := "Relative to the policy's scope: in an environment-wide policy a pattern starts with the catalog (`shipments.*`, `lake.hr.employees`), " +
		"in a catalog policy with the schema (`hr.*`, `hr.employees`). `*` is every table of the scope."
	nonEmptyStrings := []validator.List{listvalidator.SizeAtLeast(1), listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1))}
	maskTagsValidators := []validator.List{
		listvalidator.SizeAtLeast(1),
		listvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
		listvalidator.ExactlyOneOf(path.MatchRelative().AtParent().AtName("columns")),
	}
	tablePatternsTarget := func(description string) schema.SingleNestedAttribute {
		return schema.SingleNestedAttribute{
			MarkdownDescription: description,
			Required:            true,
			Attributes: map[string]schema.Attribute{
				"table_patterns": schema.ListAttribute{
					MarkdownDescription: description + " " + tablePatternsHelp,
					ElementType:         types.StringType,
					Required:            true,
					Validators:          nonEmptyStrings,
				},
			},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "An access policy: what principals read of an environment's catalogs. " +
			"Row filters hide rows, masks replace column values, and visibility allow-lists hide every table of the scope they do not list. A policy only restricts, and makes the principals it applies to read-only on what it covers. " +
			"It applies to nobody until an `altertable_access_policy_binding` says who it applies to. " +
			"The policy is saved only once its statements compile on a worker, and its expressions are DuckDB SQL. " +
			"Needs the access policies feature on the organization.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Access policy identifier.",
				Computed:            true,
				PlanModifiers:       computedStr,
			},
			"environment_id": schema.StringAttribute{
				MarkdownDescription: "Environment the policy belongs to. Changing this forces a new policy.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"catalog_id": schema.StringAttribute{
				MarkdownDescription: "Catalog (an `altertable_catalog` id) the policy covers. Without it, the policy covers every catalog of the environment. " +
					"Table patterns are relative to this scope, so a change of scope usually comes with new patterns. " +
					"Changing this updates the policy in place and keeps its binding.",
				Optional:   true,
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Policy name, unique in the environment.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"slug": schema.StringAttribute{
				MarkdownDescription: "Policy slug (server-assigned from the name).",
				Computed:            true,
				PlanModifiers:       computedStr,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Free-form description.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the policy is enforced. Defaults to `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"created_at": schema.StringAttribute{MarkdownDescription: "Creation timestamp.", Computed: true, PlanModifiers: computedStr},
			"updated_at": schema.StringAttribute{MarkdownDescription: "Last update timestamp.", Computed: true},
		},
		Blocks: map[string]schema.Block{
			"row_filter": schema.ListNestedBlock{
				MarkdownDescription: "Keeps only the rows of the target tables the filter holds for. Filters on the same table combine with AND.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"target": tablePatternsTarget("The tables filtered."),
						"filter": accessPolicyExpressionAttribute("A boolean DuckDB expression over the table's columns, such as `site_id = 12`.", true),
					},
				},
			},
			"mask": schema.ListNestedBlock{
				MarkdownDescription: "Replaces the values of the columns its target selects, by tag or by name.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"target": schema.SingleNestedAttribute{
							MarkdownDescription: "The columns masked: exactly one of `tags` or `columns`, optionally narrowed to some tables.",
							Required:            true,
							Attributes: map[string]schema.Attribute{
								"tags": schema.ListAttribute{
									MarkdownDescription: "Columns carrying any of these tags. Tags exist on DuckLake catalogs only.",
									ElementType:         types.StringType,
									Optional:            true,
									Validators:          maskTagsValidators,
								},
								"columns": schema.ListAttribute{
									MarkdownDescription: "Columns with these bare names, such as `email`.",
									ElementType:         types.StringType,
									Optional:            true,
									Validators:          nonEmptyStrings,
								},
								"table_patterns": schema.ListAttribute{
									MarkdownDescription: "Narrows the mask to these tables; every table of the scope when unset. " + tablePatternsHelp,
									ElementType:         types.StringType,
									Optional:            true,
									Validators:          nonEmptyStrings,
								},
							},
						},
						"replacement": schema.SingleNestedAttribute{
							MarkdownDescription: "What masked values become: the expression of their type, else `default`, else `NULL`.",
							Required:            true,
							Attributes: map[string]schema.Attribute{
								"by_type": schema.MapNestedAttribute{
									MarkdownDescription: "Replacements by DuckDB type, such as `VARCHAR` or `DECIMAL`. Each is an expression over the value `val`.",
									Optional:            true,
									Validators:          []validator.Map{mapvalidator.SizeAtLeast(1)},
									NestedObject: schema.NestedAttributeObject{
										Attributes: map[string]schema.Attribute{
											"sql": accessPolicySQLAttribute("A DuckDB expression over `val`, such as `left(val, 2) || '***'`."),
										},
									},
								},
								"default": accessPolicyExpressionAttribute("Replacement of values of any other type, such as `NULL`.", false),
							},
						},
					},
				},
			},
			"visibility_allowlist": schema.ListNestedBlock{
				MarkdownDescription: "Lists tables the principals see. Once a policy has one, the principals see only the union of what its allow-lists list: " +
					"every other table of the policy's scope is hidden.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"target": tablePatternsTarget("The tables visible."),
						"authorize_views": schema.BoolAttribute{
							MarkdownDescription: "Whether the views listed read, on behalf of the principals, tables they do not see. Defaults to `false`.",
							Optional:            true,
							Computed:            true,
							Default:             booldefault.StaticBool(false),
						},
					},
				},
			},
		},
	}
}

func accessPolicyExpressionAttribute(description string, required bool) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: description,
		Required:            required,
		Optional:            !required,
		Attributes: map[string]schema.Attribute{
			"sql": accessPolicySQLAttribute("A single DuckDB SQL expression."),
		},
	}
}

func accessPolicySQLAttribute(description string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description,
		Required:            true,
		Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
	}
}

func (r *AccessPolicyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *AccessPolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan accessPolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	scopeType, scopeID := plan.scope()
	policy, err := r.client.CreateAccessPolicy(ctx, plan.EnvironmentID.ValueString(), client.CreateAccessPolicyRequest{
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		Enabled:     plan.Enabled.ValueBool(),
		ScopeType:   scopeType,
		ScopeID:     scopeID,
		Definition:  plan.definition(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error creating access policy", err.Error())
		return
	}
	applyAccessPolicy(&plan, policy)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, accessPolicyIdentity(&plan))...)
}

func (r *AccessPolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state accessPolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	policy, err := r.client.GetAccessPolicy(ctx, state.EnvironmentID.ValueString(), state.ID.ValueString())
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading access policy", err.Error())
		return
	}
	applyAccessPolicy(&state, policy)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, accessPolicyIdentity(&state))...)
}

func (r *AccessPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan accessPolicyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	scopeType, scopeID := plan.scope()
	policy, err := r.client.UpdateAccessPolicy(ctx, plan.EnvironmentID.ValueString(), plan.ID.ValueString(), client.UpdateAccessPolicyRequest{
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		Enabled:     plan.Enabled.ValueBool(),
		ScopeType:   scopeType,
		ScopeID:     scopeID,
		Definition:  plan.definition(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Error updating access policy", err.Error())
		return
	}
	applyAccessPolicy(&plan, policy)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, accessPolicyIdentity(&plan))...)
}

func (r *AccessPolicyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state accessPolicyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteAccessPolicy(ctx, state.EnvironmentID.ValueString(), state.ID.ValueString())
	if err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Error deleting access policy", err.Error())
	}
}

func (r *AccessPolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != "" {
		env, id, ok := parseEnvScopedImportID(req.ID)
		if !ok {
			resp.Diagnostics.AddError("Invalid import ID", "expected \"environment_id:id\"")
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_id"), env)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
		return
	}
	var ident accessPolicyIdentityModel
	resp.Diagnostics.Append(req.Identity.Get(ctx, &ident)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_id"), ident.EnvironmentID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), ident.ID)...)
}
