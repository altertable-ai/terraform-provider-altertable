package provider

import (
	"context"
	"fmt"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*TaskDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*TaskDataSource)(nil)
)

func NewTaskDataSource() datasource.DataSource { return &TaskDataSource{} }

type TaskDataSource struct{ client *client.Client }

type taskDataSourceModel struct {
	ID              types.String              `tfsdk:"id"`
	EnvironmentID   types.String              `tfsdk:"environment_id"`
	Slug            types.String              `tfsdk:"slug"`
	Type            types.String              `tfsdk:"type"`
	URL             types.String              `tfsdk:"url"`
	Title           types.String              `tfsdk:"title"`
	Active          types.Bool                `tfsdk:"active"`
	LabelIDs        types.Set                 `tfsdk:"label_ids"`
	Schedules       types.Set                 `tfsdk:"schedules"`
	RunAs           *taskRunAsModel           `tfsdk:"run_as"`
	AskAI           *askAITaskModel           `tfsdk:"ask_ai"`
	SandboxedScript *sandboxedScriptTaskModel `tfsdk:"sandboxed_script"`
	DbtRun          *dbtRunTaskModel          `tfsdk:"dbt_run"`
	DltRun          *dltRunTaskModel          `tfsdk:"dlt_run"`
	SecretNames     types.Set                 `tfsdk:"secret_names"`
	CreatedAt       types.String              `tfsdk:"created_at"`
	UpdatedAt       types.String              `tfsdk:"updated_at"`
}

func (d *TaskDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_task"
}

func computedString(description string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: description, Computed: true}
}

func computedInt64(description string) schema.Int64Attribute {
	return schema.Int64Attribute{MarkdownDescription: description, Computed: true}
}

func computedTaskRepository() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Git repository cloned before the run.",
		Computed:            true,
		Attributes: map[string]schema.Attribute{
			"provider":       computedString("`github` or `gitlab`."),
			"repo_full_name": computedString("Repository path."),
			"git_ref":        computedString("Branch, tag or commit checked out."),
		},
	}
}

func (d *TaskDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up a task by environment and ID or slug. Tasks of types Terraform does not manage come with " +
			"`type` and no type attribute. Secret values are never returned.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Task ID to look up. Exactly one of `id` or `slug` must be set.",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{stringvalidator.ExactlyOneOf(path.MatchRoot("slug"))},
			},
			"slug": schema.StringAttribute{
				MarkdownDescription: "Task slug (e.g. `TSK-12`) to look up. Exactly one of `id` or `slug` must be set.",
				Optional:            true,
				Computed:            true,
			},
			"environment_id": schema.StringAttribute{MarkdownDescription: "Environment of the task.", Required: true},
			"type":           computedString("`ask_ai`, `sandboxed_script`, `dbt_run`, `dlt_run`, or another task type."),
			"url":            computedString("Link to the task in the Altertable app."),
			"title":          computedString("Task title."),
			"active":         schema.BoolAttribute{MarkdownDescription: "Whether the schedules run the task.", Computed: true},
			"label_ids":      schema.SetAttribute{MarkdownDescription: "Labels attached to the task.", ElementType: types.StringType, Computed: true},
			"schedules":      schema.SetAttribute{MarkdownDescription: "Cron expressions the task runs on.", ElementType: types.StringType, Computed: true},
			"run_as": schema.SingleNestedAttribute{
				MarkdownDescription: "Identity the task runs as.",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"mode": computedString("`creator`, `specific_permissions` or `service_account`."),
					"roles": schema.SetNestedAttribute{
						MarkdownDescription: "Roles of the dedicated service account, for `specific_permissions`.",
						Computed:            true,
						NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
							"role":        computedString("Role identifier."),
							"resource_id": computedString("Resource the role applies to."),
						}},
					},
					"service_account_id": computedString("Service account the task runs as."),
				},
			},
			taskTypeAskAI: schema.SingleNestedAttribute{
				MarkdownDescription: "Set for `ask_ai` tasks.",
				Computed:            true,
				Attributes:          map[string]schema.Attribute{"instructions": computedString("What the agent is asked to do.")},
			},
			taskTypeSandboxedScript: schema.SingleNestedAttribute{
				MarkdownDescription: "Set for `sandboxed_script` tasks.",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"repository":             computedTaskRepository(),
					"working_directory":      computedString("Directory the script runs in."),
					"script":                 computedString("The script or entry point."),
					"script_runtime":         computedString("`python` or `bash`; null means `python`."),
					"timeout_seconds":        computedInt64("Run timeout in seconds."),
					"allow_overlapping_runs": schema.BoolAttribute{MarkdownDescription: "Whether runs may overlap.", Computed: true},
				},
			},
			taskTypeDbtRun: schema.SingleNestedAttribute{
				MarkdownDescription: "Set for `dbt_run` tasks.",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"repository":         computedTaskRepository(),
					"target_database_id": computedString("Database the project builds into."),
					"target_schema":      computedString("Schema the project builds into."),
					"dbt_select":         computedString("dbt resource selector."),
					"dbt_vars":           computedString("dbt variables as a JSON object."),
					"project_dir":        computedString("Directory of the dbt project."),
					"dbt_command":        computedString("`build`, `run` or `source_freshness`."),
					"dbt_target":         computedString("dbt target name."),
					"timeout_seconds":    computedInt64("Run timeout in seconds."),
					"threads":            computedInt64("dbt threads."),
				},
			},
			taskTypeDltRun: schema.SingleNestedAttribute{
				MarkdownDescription: "Set for `dlt_run` tasks.",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					"repository":         computedTaskRepository(),
					"working_directory":  computedString("Directory the script runs in."),
					"script":             computedString("The pipeline script or entry point."),
					"script_runtime":     computedString("`python` or `bash`; null means `python`."),
					"instructions":       computedString("What the pipeline loads."),
					"target_database_id": computedString("Database the pipeline loads into."),
					"target_schema":      computedString("Schema the pipeline loads into."),
					"timeout_seconds":    computedInt64("Run timeout in seconds."),
				},
			},
			"secret_names": schema.SetAttribute{MarkdownDescription: "Names of the task's secrets.", ElementType: types.StringType, Computed: true},
			"created_at":   computedString("Creation timestamp."),
			"updated_at":   computedString("Last update timestamp."),
		},
	}
}

func (d *TaskDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *TaskDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data taskDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	lookup := data.ID.ValueString()
	if lookup == "" {
		lookup = data.Slug.ValueString()
	}
	task, err := d.client.GetTask(ctx, data.EnvironmentID.ValueString(), lookup)
	if err != nil {
		resp.Diagnostics.AddError("Error reading task", err.Error())
		return
	}
	fields, diags := taskFieldsFromAPI(ctx, task)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data = taskDataSourceModel{
		ID:              fields.ID,
		EnvironmentID:   fields.EnvironmentID,
		Slug:            fields.Slug,
		Type:            types.StringValue(fields.Type),
		URL:             fields.URL,
		Title:           fields.Title,
		Active:          fields.Active,
		LabelIDs:        fields.LabelIDs,
		Schedules:       fields.Schedules,
		RunAs:           fields.RunAs,
		AskAI:           fields.AskAI,
		SandboxedScript: fields.SandboxedScript,
		DbtRun:          fields.DbtRun,
		DltRun:          fields.DltRun,
		SecretNames:     fields.SecretNames,
		CreatedAt:       fields.CreatedAt,
		UpdatedAt:       fields.UpdatedAt,
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}
