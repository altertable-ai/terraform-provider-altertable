package provider

import (
	"context"
	"fmt"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*EnvironmentDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*EnvironmentDataSource)(nil)
)

func NewEnvironmentDataSource() datasource.DataSource {
	return &EnvironmentDataSource{}
}

type EnvironmentDataSource struct {
	client *client.Client
}

type environmentDataSourceModel struct {
	ID                         types.String `tfsdk:"id"`
	Slug                       types.String `tfsdk:"slug"`
	Name                       types.String `tfsdk:"name"`
	CloudProvider              types.String `tfsdk:"cloud_provider"`
	CloudProviderRegion        types.String `tfsdk:"cloud_provider_region"`
	AIProvider                 types.String `tfsdk:"ai_provider"`
	AIProviderAWSBedrockRegion types.String `tfsdk:"ai_provider_aws_bedrock_region"`
	StorageProvider            types.String `tfsdk:"storage_provider"`
	StorageRegion              types.String `tfsdk:"storage_region"`
	StorageR2Jurisdiction      types.String `tfsdk:"storage_r2_jurisdiction"`
	CreatedAt                  types.String `tfsdk:"created_at"`
	UpdatedAt                  types.String `tfsdk:"updated_at"`
}

func (d *EnvironmentDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment"
}

func (d *EnvironmentDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up an Altertable environment by slug (or ID).",
		Attributes: map[string]schema.Attribute{
			"id":                             schema.StringAttribute{MarkdownDescription: "Environment identifier.", Computed: true},
			"slug":                           schema.StringAttribute{MarkdownDescription: "Environment slug (or UUID) to look up.", Required: true},
			"name":                           schema.StringAttribute{MarkdownDescription: "Human-readable environment name.", Computed: true},
			"cloud_provider":                 schema.StringAttribute{MarkdownDescription: "Cloud provider.", Computed: true},
			"cloud_provider_region":          schema.StringAttribute{MarkdownDescription: "Cloud provider region.", Computed: true},
			"ai_provider":                    schema.StringAttribute{MarkdownDescription: "AI provider.", Computed: true},
			"ai_provider_aws_bedrock_region": schema.StringAttribute{MarkdownDescription: "AWS Bedrock region (only set when `ai_provider` is `aws_bedrock`).", Computed: true},
			"storage_provider":               schema.StringAttribute{MarkdownDescription: "Storage provider of the built-in bucket.", Computed: true},
			"storage_region":                 schema.StringAttribute{MarkdownDescription: "S3 region or R2 location hint of the built-in bucket.", Computed: true},
			"storage_r2_jurisdiction":        schema.StringAttribute{MarkdownDescription: "R2 jurisdiction (only set when `storage_provider` is `r2`).", Computed: true},
			"created_at":                     schema.StringAttribute{MarkdownDescription: "Creation timestamp.", Computed: true},
			"updated_at":                     schema.StringAttribute{MarkdownDescription: "Last update timestamp.", Computed: true},
		},
	}
}

func (d *EnvironmentDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *client.Client, got %T", req.ProviderData))
		return
	}
	d.client = c
}

func (d *EnvironmentDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data environmentDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	env, err := d.client.GetEnvironment(ctx, data.Slug.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading environment", err.Error())
		return
	}
	data.ID = types.StringValue(env.ID)
	data.Slug = types.StringValue(env.Slug)
	data.Name = types.StringValue(env.Name)
	data.CloudProvider = types.StringValue(env.CloudProvider)
	data.CloudProviderRegion = types.StringValue(env.CloudProviderRegion)
	data.AIProvider = types.StringValue(env.AIProvider)
	data.AIProviderAWSBedrockRegion = optString(env.AIProviderAWSBedrockRegion)
	data.StorageProvider = types.StringValue(env.StorageProvider)
	data.StorageRegion = types.StringValue(env.StorageRegion)
	data.StorageR2Jurisdiction = optString(env.StorageR2Jurisdiction)
	data.CreatedAt = types.StringValue(env.CreatedAt)
	data.UpdatedAt = types.StringValue(env.UpdatedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}
