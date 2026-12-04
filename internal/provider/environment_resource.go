package provider

import (
	"context"
	"fmt"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = (*EnvironmentResource)(nil)
	_ resource.ResourceWithConfigure   = (*EnvironmentResource)(nil)
	_ resource.ResourceWithIdentity    = (*EnvironmentResource)(nil)
	_ resource.ResourceWithImportState = (*EnvironmentResource)(nil)
)

func NewEnvironmentResource() resource.Resource { return &EnvironmentResource{} }

type EnvironmentResource struct{ client *client.Client }

type environmentResourceModel struct {
	ID                         types.String `tfsdk:"id"`
	Name                       types.String `tfsdk:"name"`
	CloudProvider              types.String `tfsdk:"cloud_provider"`
	CloudProviderRegion        types.String `tfsdk:"cloud_provider_region"`
	AIProvider                 types.String `tfsdk:"ai_provider"`
	AIProviderAWSBedrockRegion types.String `tfsdk:"ai_provider_aws_bedrock_region"`
	StorageProvider            types.String `tfsdk:"storage_provider"`
	StorageRegion              types.String `tfsdk:"storage_region"`
	StorageR2Jurisdiction      types.String `tfsdk:"storage_r2_jurisdiction"`
	Slug                       types.String `tfsdk:"slug"`
	CreatedAt                  types.String `tfsdk:"created_at"`
	UpdatedAt                  types.String `tfsdk:"updated_at"`
}

func (r *EnvironmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment"
}

func (r *EnvironmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	forceNewStr := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	computedStr := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	// Optional attributes the server fills in when omitted: keep the known value across plans, and
	// replace the environment when the configured value changes.
	forceNewComputedStr := []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "An Altertable environment. Environments are immutable: every attribute change forces a new environment.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Environment identifier.",
				Computed:            true,
				PlanModifiers:       computedStr,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Human-readable environment name. Changing this forces a new environment.",
				Required:            true,
				PlanModifiers:       forceNewStr,
			},
			"cloud_provider": schema.StringAttribute{
				MarkdownDescription: "Cloud provider: `hetzner` or `aws`. Changing this forces a new environment.",
				Required:            true,
				PlanModifiers:       forceNewStr,
			},
			"cloud_provider_region": schema.StringAttribute{
				MarkdownDescription: "Region within the cloud provider (e.g. `fsn1` for hetzner, `eu-west-1` for aws). Changing this forces a new environment.",
				Required:            true,
				PlanModifiers:       forceNewStr,
			},
			"ai_provider": schema.StringAttribute{
				MarkdownDescription: "AI provider: `default`, `aws_bedrock` or `mistral`. Defaults to `default`. Changing this forces a new environment.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("default"),
				Validators:          []validator.String{stringvalidator.OneOf("default", "aws_bedrock", "mistral")},
				PlanModifiers:       forceNewStr,
			},
			"ai_provider_aws_bedrock_region": schema.StringAttribute{
				MarkdownDescription: "AWS Bedrock region (e.g. `eu`). Required when `ai_provider` is `aws_bedrock`, and not allowed otherwise. Changing this forces a new environment.",
				Optional:            true,
				PlanModifiers:       forceNewStr,
			},
			"storage_provider": schema.StringAttribute{
				MarkdownDescription: "Storage provider of the environment's built-in bucket: `r2` or `s3`. Changing this forces a new environment.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf("r2", "s3")},
				PlanModifiers:       forceNewStr,
			},
			"storage_region": schema.StringAttribute{
				MarkdownDescription: "Where the built-in bucket lives: the S3 region for `s3` (e.g. `eu-west-1`, required), or the R2 location hint for `r2` (e.g. `weur`, server-assigned when omitted). Changing this forces a new environment.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       forceNewComputedStr,
			},
			"storage_r2_jurisdiction": schema.StringAttribute{
				MarkdownDescription: "R2 jurisdiction: `default` or `eu`. Only allowed when `storage_provider` is `r2`, where it is server-assigned when omitted. Changing this forces a new environment.",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{stringvalidator.OneOf("default", "eu")},
				PlanModifiers:       forceNewComputedStr,
			},
			"slug": schema.StringAttribute{
				MarkdownDescription: "URL-safe environment slug (server-assigned).",
				Computed:            true,
				PlanModifiers:       computedStr,
			},
			"created_at": schema.StringAttribute{MarkdownDescription: "Creation timestamp.", Computed: true, PlanModifiers: computedStr},
			"updated_at": schema.StringAttribute{MarkdownDescription: "Last update timestamp.", Computed: true, PlanModifiers: computedStr},
		},
	}
}

func (r *EnvironmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *EnvironmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan environmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := client.CreateEnvironmentRequest{
		Name:                       plan.Name.ValueString(),
		CloudProvider:              plan.CloudProvider.ValueString(),
		AIProvider:                 plan.AIProvider.ValueString(),
		AIProviderAWSBedrockRegion: plan.AIProviderAWSBedrockRegion.ValueString(),
		StorageProvider:            plan.StorageProvider.ValueString(),
		StorageR2Jurisdiction:      plan.StorageR2Jurisdiction.ValueString(),
	}
	// storage_region is the S3 region or the R2 location hint, mirroring what the API returns.
	switch plan.StorageProvider.ValueString() {
	case "s3":
		in.StorageS3Region = plan.StorageRegion.ValueString()
	case "r2":
		in.StorageR2LocationHint = plan.StorageRegion.ValueString()
	}
	switch plan.CloudProvider.ValueString() {
	case "hetzner":
		in.CloudProviderHetznerRegion = plan.CloudProviderRegion.ValueString()
	case "aws":
		in.CloudProviderAWSRegion = plan.CloudProviderRegion.ValueString()
	}
	env, err := r.client.CreateEnvironment(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Error creating environment", err.Error())
		return
	}
	r.apply(&plan, env)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	resp.Diagnostics.Append(resp.Identity.SetAttribute(ctx, path.Root("id"), plan.ID)...)
}

func (r *EnvironmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state environmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	env, err := r.client.GetEnvironment(ctx, state.ID.ValueString())
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading environment", err.Error())
		return
	}
	r.apply(&state, env)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	resp.Diagnostics.Append(resp.Identity.SetAttribute(ctx, path.Root("id"), state.ID)...)
}

// Update is unreachable: every attribute is RequiresReplace, so Terraform never plans an
// in-place update. It hard-errors as a defensive backstop and to satisfy the interface.
func (r *EnvironmentResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"Environments are immutable",
		"The Altertable API has no environment update endpoint. Change an environment by recreating it.",
	)
}

func (r *EnvironmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state environmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteEnvironment(ctx, state.ID.ValueString()); err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Error deleting environment", err.Error())
	}
}

func (r *EnvironmentResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"id": identityschema.StringAttribute{RequiredForImport: true},
		},
	}
}

func (r *EnvironmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

func (r *EnvironmentResource) apply(m *environmentResourceModel, env *client.Environment) {
	m.ID = types.StringValue(env.ID)
	m.Name = types.StringValue(env.Name)
	m.CloudProvider = types.StringValue(env.CloudProvider)
	m.CloudProviderRegion = types.StringValue(env.CloudProviderRegion)
	m.AIProvider = types.StringValue(env.AIProvider)
	m.AIProviderAWSBedrockRegion = optString(env.AIProviderAWSBedrockRegion)
	m.StorageProvider = types.StringValue(env.StorageProvider)
	m.StorageRegion = types.StringValue(env.StorageRegion)
	m.StorageR2Jurisdiction = optString(env.StorageR2Jurisdiction)
	m.Slug = types.StringValue(env.Slug)
	m.CreatedAt = types.StringValue(env.CreatedAt)
	m.UpdatedAt = types.StringValue(env.UpdatedAt)
}
