package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                     = (*TaskResource)(nil)
	_ resource.ResourceWithConfigure        = (*TaskResource)(nil)
	_ resource.ResourceWithImportState      = (*TaskResource)(nil)
	_ resource.ResourceWithIdentity         = (*TaskResource)(nil)
	_ resource.ResourceWithConfigValidators = (*TaskResource)(nil)
	_ resource.ResourceWithValidateConfig   = (*TaskResource)(nil)
	_ resource.ResourceWithModifyPlan       = (*TaskResource)(nil)
)

var taskTypePaths = []path.Expression{
	path.MatchRoot(taskTypeAskAI),
	path.MatchRoot(taskTypeSandboxedScript),
	path.MatchRoot(taskTypeDbtRun),
	path.MatchRoot(taskTypeDltRun),
}

func NewTaskResource() resource.Resource { return &TaskResource{} }

type TaskResource struct{ client *client.Client }

type taskResourceModel struct {
	ID               types.String              `tfsdk:"id"`
	EnvironmentID    types.String              `tfsdk:"environment_id"`
	Slug             types.String              `tfsdk:"slug"`
	URL              types.String              `tfsdk:"url"`
	Title            types.String              `tfsdk:"title"`
	Active           types.Bool                `tfsdk:"active"`
	LabelIDs         types.Set                 `tfsdk:"label_ids"`
	Schedules        types.Set                 `tfsdk:"schedules"`
	RunAs            *taskRunAsModel           `tfsdk:"run_as"`
	AskAI            *askAITaskModel           `tfsdk:"ask_ai"`
	SandboxedScript  *sandboxedScriptTaskModel `tfsdk:"sandboxed_script"`
	DbtRun           *dbtRunTaskModel          `tfsdk:"dbt_run"`
	DltRun           *dltRunTaskModel          `tfsdk:"dlt_run"`
	SecretsWO        types.Map                 `tfsdk:"secrets_wo"`
	SecretsWOVersion types.Int64               `tfsdk:"secrets_wo_version"`
	SecretNames      types.Set                 `tfsdk:"secret_names"`
	CreatedAt        types.String              `tfsdk:"created_at"`
	UpdatedAt        types.String              `tfsdk:"updated_at"`
}

type taskIdentityModel struct {
	EnvironmentID types.String `tfsdk:"environment_id"`
	ID            types.String `tfsdk:"id"`
}

func taskIdentity(m *taskResourceModel) taskIdentityModel {
	return taskIdentityModel{EnvironmentID: m.EnvironmentID, ID: m.ID}
}

func (r *TaskResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"environment_id": identityschema.StringAttribute{RequiredForImport: true},
			"id":             identityschema.StringAttribute{RequiredForImport: true},
		},
	}
}

func (r *TaskResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_task"
}

func taskRepositoryAttribute(required bool) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Git repository cloned before the run, through the organization's GitHub or GitLab integration.",
		Required:            required,
		Optional:            !required,
		Attributes: map[string]schema.Attribute{
			"provider": schema.StringAttribute{
				MarkdownDescription: "Git hosting provider: `github` or `gitlab`.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf("github", "gitlab")},
			},
			"repo_full_name": schema.StringAttribute{
				MarkdownDescription: "Repository path, e.g. `acme/data-pipelines`.",
				Required:            true,
			},
			"git_ref": schema.StringAttribute{
				MarkdownDescription: "Branch, tag or commit to check out; the default branch when unset.",
				Optional:            true,
			},
		},
	}
}

func scriptRuntimeAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "Interpreter for `script`: `python` (when unset) or `bash`.",
		Optional:            true,
		Validators:          []validator.String{stringvalidator.OneOf("python", "bash")},
	}
}

func timeoutSecondsAttribute() schema.Int64Attribute {
	return schema.Int64Attribute{MarkdownDescription: "Run timeout in seconds; the task type's default when unset.", Optional: true}
}

// Switching a task to another type replaces it: the API cannot change the type of a task.
func taskTypePlanModifiers() []planmodifier.Object {
	return []planmodifier.Object{objectplanmodifier.RequiresReplaceIf(
		func(_ context.Context, req planmodifier.ObjectRequest, resp *objectplanmodifier.RequiresReplaceIfFuncResponse) {
			resp.RequiresReplace = req.StateValue.IsNull() != req.PlanValue.IsNull()
		},
		"Changing the type of a task forces a new task.",
		"Changing the type of a task forces a new task.",
	)}
}

func (r *TaskResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keepState := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A task run on a schedule in an Altertable environment: an `ask_ai` agent run, a `sandboxed_script`, " +
			"a `dbt_run` or a `dlt_run` pipeline. Exactly one of the four type attributes must be set; changing it forces a new task. " +
			"Requires Terraform 1.11 or later for `secrets_wo`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{MarkdownDescription: "Task identifier.", Computed: true, PlanModifiers: keepState},
			"environment_id": schema.StringAttribute{
				MarkdownDescription: "Environment the task runs in. Changing this forces a new task.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"slug":       schema.StringAttribute{MarkdownDescription: "Task slug, e.g. `TSK-12`.", Computed: true, PlanModifiers: keepState},
			"url":        schema.StringAttribute{MarkdownDescription: "Link to the task in the Altertable app.", Computed: true, PlanModifiers: keepState},
			"created_at": schema.StringAttribute{MarkdownDescription: "Creation timestamp.", Computed: true, PlanModifiers: keepState},
			"updated_at": schema.StringAttribute{MarkdownDescription: "Last update timestamp.", Computed: true},
			"title": schema.StringAttribute{
				MarkdownDescription: "Task title. Generated from the task when unset.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       keepState,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"active": schema.BoolAttribute{
				MarkdownDescription: "Whether the schedules run the task. Defaults to `true`, except for `dlt_run` tasks, created paused.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"label_ids": schema.SetAttribute{
				MarkdownDescription: "Labels attached to the task.",
				ElementType:         types.StringType,
				Optional:            true,
				Validators:          []validator.Set{setvalidator.SizeAtLeast(1)},
			},
			"schedules": schema.SetAttribute{
				MarkdownDescription: "Cron expressions the task runs on, e.g. `0 6 * * *` (UTC). They are the task's only triggers: updating the task removes the other triggers added in the app.",
				ElementType:         types.StringType,
				Optional:            true,
				Validators:          []validator.Set{setvalidator.SizeAtLeast(1)},
			},
			"run_as": schema.SingleNestedAttribute{
				MarkdownDescription: "Identity the task runs as.",
				Required:            true,
				Attributes: map[string]schema.Attribute{
					"mode": schema.StringAttribute{
						MarkdownDescription: "`specific_permissions` runs as a service account dedicated to the task, granted `roles`; " +
							"`service_account` runs as `service_account_id`. Tasks running as their creator, set up in the app, must switch to one of these.",
						Required:   true,
						Validators: []validator.String{stringvalidator.OneOf(runAsModeSpecificPermissions, runAsModeServiceAccount)},
					},
					"roles": schema.SetNestedAttribute{
						MarkdownDescription: "Roles granted to the dedicated service account. Required for `specific_permissions` only, " +
							"which needs an organization role (e.g. `organization:member`) besides the environment one.",
						Optional:   true,
						Validators: []validator.Set{setvalidator.SizeAtLeast(1)},
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"role": schema.StringAttribute{
									MarkdownDescription: "Role identifier, e.g. `environment:reader`.",
									Required:            true,
								},
								"resource_id": schema.StringAttribute{
									MarkdownDescription: "Organization, environment or catalog the role applies to.",
									Required:            true,
								},
							},
						},
					},
					"service_account_id": schema.StringAttribute{
						MarkdownDescription: "Service account the task runs as. Required for `service_account`; for `specific_permissions`, " +
							"the dedicated service account the API creates (read-only).",
						Optional: true,
						Computed: true,
					},
				},
			},
			taskTypeAskAI: schema.SingleNestedAttribute{
				MarkdownDescription: "An agent run on the environment's data.",
				Optional:            true,
				PlanModifiers:       taskTypePlanModifiers(),
				Attributes: map[string]schema.Attribute{
					"instructions": schema.StringAttribute{
						MarkdownDescription: "What the agent is asked to do on every run.",
						Required:            true,
						Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
					},
				},
			},
			taskTypeSandboxedScript: schema.SingleNestedAttribute{
				MarkdownDescription: "A Python or Bash script run in an isolated sandbox.",
				Optional:            true,
				PlanModifiers:       taskTypePlanModifiers(),
				Attributes: map[string]schema.Attribute{
					"repository":        taskRepositoryAttribute(false),
					"working_directory": schema.StringAttribute{MarkdownDescription: "Directory, relative to the repository root, the script runs in.", Optional: true},
					"script": schema.StringAttribute{
						MarkdownDescription: "The script, or with a `repository` the entry point run inside the checkout (e.g. `./sync.sh`).",
						Required:            true,
						Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
					},
					"script_runtime":  scriptRuntimeAttribute(),
					"timeout_seconds": timeoutSecondsAttribute(),
					"allow_overlapping_runs": schema.BoolAttribute{
						MarkdownDescription: "Start a run while the previous one is still running. Defaults to `false`.",
						Optional:            true,
						Computed:            true,
						Default:             booldefault.StaticBool(false),
					},
				},
			},
			taskTypeDbtRun: schema.SingleNestedAttribute{
				MarkdownDescription: "A dbt project from a repository, run against a lakehouse database.",
				Optional:            true,
				PlanModifiers:       taskTypePlanModifiers(),
				Attributes: map[string]schema.Attribute{
					"repository":         taskRepositoryAttribute(true),
					"target_database_id": schema.StringAttribute{MarkdownDescription: "Database the project builds into.", Required: true},
					"target_schema":      schema.StringAttribute{MarkdownDescription: "Schema the project builds into.", Required: true},
					"dbt_select":         schema.StringAttribute{MarkdownDescription: "dbt resource selector, e.g. `tag:nightly`.", Required: true},
					"dbt_vars": schema.StringAttribute{
						MarkdownDescription: "dbt variables as a JSON object; use `jsonencode`.",
						Optional:            true,
					},
					"project_dir": schema.StringAttribute{MarkdownDescription: "Directory of the dbt project in the repository.", Optional: true},
					"dbt_command": schema.StringAttribute{
						MarkdownDescription: "`build` (default), `run` or `source_freshness`.",
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString("build"),
						Validators:          []validator.String{stringvalidator.OneOf("build", "run", "source_freshness")},
					},
					"dbt_target":      schema.StringAttribute{MarkdownDescription: "dbt target name exposed to the project as `target.name`.", Optional: true},
					"timeout_seconds": timeoutSecondsAttribute(),
					"threads": schema.Int64Attribute{
						MarkdownDescription: "dbt threads, from 1 to 16.",
						Optional:            true,
						Validators:          []validator.Int64{int64validator.Between(1, 16)},
					},
				},
			},
			taskTypeDltRun: schema.SingleNestedAttribute{
				MarkdownDescription: "A dlt pipeline run in a sandbox, loading into a lakehouse schema.",
				Optional:            true,
				PlanModifiers:       taskTypePlanModifiers(),
				Attributes: map[string]schema.Attribute{
					"repository":        taskRepositoryAttribute(false),
					"working_directory": schema.StringAttribute{MarkdownDescription: "Directory, relative to the repository root, the script runs in.", Optional: true},
					"script":            schema.StringAttribute{MarkdownDescription: "The pipeline script, or with a `repository` the entry point run inside the checkout.", Optional: true},
					"script_runtime":    scriptRuntimeAttribute(),
					"instructions": schema.StringAttribute{
						MarkdownDescription: "What the pipeline loads, kept to write it again. Removing it keeps the saved value.",
						Optional:            true,
						Computed:            true,
						PlanModifiers:       keepState,
						Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
					},
					"target_database_id": schema.StringAttribute{MarkdownDescription: "Database the pipeline loads into.", Required: true},
					"target_schema":      schema.StringAttribute{MarkdownDescription: "Schema the pipeline loads into.", Required: true},
					"timeout_seconds":    timeoutSecondsAttribute(),
				},
			},
			"secrets_wo": schema.MapAttribute{
				MarkdownDescription: "Secrets the script reads, by name (`SECRET_` followed by upper snake case). Write-only: values never reach " +
					"the state nor come back from the API. Only for `sandboxed_script` and `dlt_run`. The API replaces the whole set: a name " +
					"removed from the map deletes that secret, `{}` deletes them all, and leaving the attribute out leaves the secrets alone. " +
					"Values are sent when the names change; bump `secrets_wo_version` to send rotated values.",
				ElementType: types.StringType,
				Optional:    true,
				Sensitive:   true,
				WriteOnly:   true,
			},
			"secrets_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Change it to send the values of `secrets_wo` again, e.g. after rotating one. Unlike the catalogs' " +
					"write-only credentials, resent on every update, secret values are only sent when this or the secret names change.",
				Optional:   true,
				Validators: []validator.Int64{int64validator.AlsoRequires(path.MatchRoot("secrets_wo"))},
			},
			"secret_names": schema.SetAttribute{
				MarkdownDescription: "Names of the task's secrets, as the API reports them.",
				ElementType:         types.StringType,
				Computed:            true,
			},
		},
	}
}

func (r *TaskResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{resourcevalidator.ExactlyOneOf(taskTypePaths...)}
}

func (r *TaskResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	resp.Diagnostics.Append(validateTaskRunAs(ctx, req)...)
	resp.Diagnostics.Append(validateTaskSecretsType(ctx, req)...)
	resp.Diagnostics.Append(validateDbtVars(ctx, req)...)
}

func validateTaskRunAs(ctx context.Context, req resource.ValidateConfigRequest) diag.Diagnostics {
	var diags diag.Diagnostics
	runAsPath := path.Root("run_as")
	var mode, serviceAccountID types.String
	var roles types.Set
	diags.Append(req.Config.GetAttribute(ctx, runAsPath.AtName("mode"), &mode)...)
	diags.Append(req.Config.GetAttribute(ctx, runAsPath.AtName("roles"), &roles)...)
	diags.Append(req.Config.GetAttribute(ctx, runAsPath.AtName("service_account_id"), &serviceAccountID)...)
	if diags.HasError() || mode.IsNull() || mode.IsUnknown() {
		return diags
	}

	rolesSet := !roles.IsNull()
	serviceAccountSet := !serviceAccountID.IsNull()
	switch mode.ValueString() {
	case runAsModeSpecificPermissions:
		if !rolesSet {
			diags.AddAttributeError(runAsPath.AtName("roles"), "Missing roles", "The specific_permissions mode needs the roles granted to the task's dedicated service account.")
		}
		if serviceAccountSet {
			diags.AddAttributeError(runAsPath.AtName("service_account_id"), "Unexpected service account",
				"With specific_permissions, the API creates a service account dedicated to the task: service_account_id is read-only.")
		}
	case runAsModeServiceAccount:
		if !serviceAccountSet {
			diags.AddAttributeError(runAsPath.AtName("service_account_id"), "Missing service account", "The service_account mode needs service_account_id.")
		}
		if rolesSet {
			diags.AddAttributeError(runAsPath.AtName("roles"), "Unexpected roles", "roles are only for the specific_permissions mode.")
		}
	}
	return diags
}

func validateTaskSecretsType(ctx context.Context, req resource.ValidateConfigRequest) diag.Diagnostics {
	var diags diag.Diagnostics
	var askAI, dbtRun types.Object
	var secretsWO types.Map
	diags.Append(req.Config.GetAttribute(ctx, path.Root("secrets_wo"), &secretsWO)...)
	diags.Append(req.Config.GetAttribute(ctx, path.Root(taskTypeAskAI), &askAI)...)
	diags.Append(req.Config.GetAttribute(ctx, path.Root(taskTypeDbtRun), &dbtRun)...)
	if diags.HasError() || secretsWO.IsNull() {
		return diags
	}
	if !askAI.IsNull() || !dbtRun.IsNull() {
		diags.AddAttributeError(path.Root("secrets_wo"), "Secrets not supported by this task type",
			"Only sandboxed_script and dlt_run tasks hold secrets.")
	}
	return diags
}

func validateDbtVars(ctx context.Context, req resource.ValidateConfigRequest) diag.Diagnostics {
	var diags diag.Diagnostics
	dbtVarsPath := path.Root(taskTypeDbtRun).AtName("dbt_vars")
	var dbtRun types.Object
	diags.Append(req.Config.GetAttribute(ctx, path.Root(taskTypeDbtRun), &dbtRun)...)
	if diags.HasError() || dbtRun.IsNull() || dbtRun.IsUnknown() {
		return diags
	}
	var dbtVars types.String
	diags.Append(req.Config.GetAttribute(ctx, dbtVarsPath, &dbtVars)...)
	if diags.HasError() || dbtVars.IsNull() || dbtVars.IsUnknown() {
		return diags
	}
	var decoded map[string]any
	// A JSON null decodes into a nil map without an error.
	if err := json.Unmarshal([]byte(dbtVars.ValueString()), &decoded); err != nil || decoded == nil {
		diags.AddAttributeError(dbtVarsPath, "Invalid dbt_vars", "dbt_vars must be a JSON object, e.g. jsonencode({ start_date = \"2024-01-01\" }).")
	}
	return diags
}

func (r *TaskResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	resp.Diagnostics.Append(planTaskSecretNames(ctx, req, resp)...)
	resp.Diagnostics.Append(planRunAsServiceAccountID(ctx, req, resp)...)
}

// planTaskSecretNames plans secret_names from the keys of the write-only secrets_wo, read from the
// configuration (it is null in the plan). A difference with the names the API reports triggers the update
// that sends the values, which also restores secrets deleted outside Terraform.
func planTaskSecretNames(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) diag.Diagnostics {
	var diags diag.Diagnostics
	var secretsWO types.Map
	diags.Append(req.Config.GetAttribute(ctx, path.Root("secrets_wo"), &secretsWO)...)
	stateSecretNames := types.SetValueMust(types.StringType, nil)
	if !req.State.Raw.IsNull() {
		diags.Append(req.State.GetAttribute(ctx, path.Root("secret_names"), &stateSecretNames)...)
	}
	if diags.HasError() {
		return diags
	}

	var plannedSecretNames types.Set
	switch {
	case secretsWO.IsUnknown():
		plannedSecretNames = types.SetUnknown(types.StringType)
	case secretsWO.IsNull():
		plannedSecretNames = stateSecretNames
	default:
		names := make([]string, 0, len(secretsWO.Elements()))
		for name := range secretsWO.Elements() {
			names = append(names, name)
		}
		sort.Strings(names)
		plannedSecretNames = stringSet(ctx, names, &diags)
	}
	diags.Append(resp.Plan.SetAttribute(ctx, path.Root("secret_names"), plannedSecretNames)...)
	// The framework marks computed attributes unknown before ModifyPlan: when the secret names are the
	// only change, updated_at would stay pinned to its saved value while the update may move it.
	if !req.State.Raw.IsNull() && !plannedSecretNames.Equal(stateSecretNames) {
		diags.Append(resp.Plan.SetAttribute(ctx, path.Root("updated_at"), types.StringUnknown())...)
	}
	return diags
}

// planRunAsServiceAccountID keeps the dedicated service account across updates while the task stays in the
// specific_permissions mode, and plans it away when the mode changes.
func planRunAsServiceAccountID(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) diag.Diagnostics {
	var diags diag.Diagnostics
	runAsPath := path.Root("run_as")
	var plannedMode, configuredServiceAccountID types.String
	diags.Append(req.Plan.GetAttribute(ctx, runAsPath.AtName("mode"), &plannedMode)...)
	diags.Append(req.Config.GetAttribute(ctx, runAsPath.AtName("service_account_id"), &configuredServiceAccountID)...)
	stateMode, stateServiceAccountID := types.StringNull(), types.StringNull()
	if !req.State.Raw.IsNull() {
		diags.Append(req.State.GetAttribute(ctx, runAsPath.AtName("mode"), &stateMode)...)
		diags.Append(req.State.GetAttribute(ctx, runAsPath.AtName("service_account_id"), &stateServiceAccountID)...)
	}
	if diags.HasError() {
		return diags
	}

	plannedServiceAccountID := types.StringUnknown()
	switch {
	case plannedMode.IsUnknown():
	case plannedMode.ValueString() == runAsModeServiceAccount:
		plannedServiceAccountID = configuredServiceAccountID
	case stateMode.Equal(plannedMode) && !stateServiceAccountID.IsNull():
		plannedServiceAccountID = stateServiceAccountID
	}
	diags.Append(resp.Plan.SetAttribute(ctx, runAsPath.AtName("service_account_id"), plannedServiceAccountID)...)
	return diags
}

func (r *TaskResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *TaskResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config taskResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	taskRequest := client.CreateTaskRequest{Active: boolPointer(plan.Active), RunAs: runAsToAPI(plan.RunAs)}
	if !plan.Title.IsUnknown() {
		taskRequest.Title = plan.Title.ValueString()
	}
	if !plan.LabelIDs.IsNull() {
		taskRequest.LabelIDs = setStrings(ctx, plan.LabelIDs, &resp.Diagnostics)
	}
	if !plan.Schedules.IsNull() {
		taskRequest.Triggers = scheduleTriggersToAPI(setStrings(ctx, plan.Schedules, &resp.Diagnostics))
	}
	typeConfigToAPI(ctx, &plan, &taskRequest, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	task, err := r.client.CreateTask(ctx, plan.EnvironmentID.ValueString(), taskRequest)
	if err != nil {
		resp.Diagnostics.AddError("Error creating task", err.Error())
		return
	}
	resp.Diagnostics.Append(applyTask(ctx, &plan, task)...)
	// Saved before the secrets, so a task whose secrets fail is tainted and replaced rather than leaked.
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, taskIdentity(&plan))...)
	if resp.Diagnostics.HasError() || config.SecretsWO.IsNull() {
		return
	}

	r.replaceSecrets(ctx, &plan, config.SecretsWO, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *TaskResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state taskResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	task, err := r.client.GetTask(ctx, state.EnvironmentID.ValueString(), state.ID.ValueString())
	if err != nil {
		if isNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading task", err.Error())
		return
	}
	resp.Diagnostics.Append(applyTask(ctx, &state, task)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, taskIdentity(&state))...)
}

func (r *TaskResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config taskResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	labelIDs := setStrings(ctx, plan.LabelIDs, &resp.Diagnostics)
	triggers := scheduleTriggersToAPI(setStrings(ctx, plan.Schedules, &resp.Diagnostics))
	taskRequest := client.UpdateTaskRequest{
		Title:    plan.Title.ValueString(),
		Active:   boolPointer(plan.Active),
		LabelIDs: &labelIDs,
		Triggers: &triggers,
	}
	if runAsChanged(plan.RunAs, state.RunAs) {
		taskRequest.RunAs = runAsToAPI(plan.RunAs)
	}
	var typeConfig client.CreateTaskRequest
	typeConfigToAPI(ctx, &plan, &typeConfig, &resp.Diagnostics)
	setUpdateTypeConfig(&taskRequest, typeConfig)
	sendSecrets := !config.SecretsWO.IsNull() &&
		(!plan.SecretNames.Equal(state.SecretNames) || !plan.SecretsWOVersion.Equal(state.SecretsWOVersion))
	if resp.Diagnostics.HasError() {
		return
	}

	task, err := r.client.UpdateTask(ctx, plan.EnvironmentID.ValueString(), plan.ID.ValueString(), taskRequest)
	if err != nil {
		resp.Diagnostics.AddError("Error updating task", err.Error())
		return
	}
	resp.Diagnostics.Append(applyTask(ctx, &plan, task)...)
	if sendSecrets && !resp.Diagnostics.HasError() {
		r.replaceSecrets(ctx, &plan, config.SecretsWO, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			// Terraform saves the state returned with an error: keep the old version so the next apply resends the values.
			plan.SecretsWOVersion = state.SecretsWOVersion
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	resp.Diagnostics.Append(resp.Identity.Set(ctx, taskIdentity(&plan))...)
}

func (r *TaskResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state taskResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteTask(ctx, state.EnvironmentID.ValueString(), state.ID.ValueString())
	if err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Error deleting task", err.Error())
	}
}

func (r *TaskResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != "" {
		env, id, ok := parseEnvScopedImportID(req.ID)
		if !ok {
			resp.Diagnostics.AddError("Invalid import ID", "expected \"environment_id:id\", where id is the task ID or slug")
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_id"), env)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
		return
	}
	var ident taskIdentityModel
	resp.Diagnostics.Append(req.Identity.Get(ctx, &ident)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_id"), ident.EnvironmentID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), ident.ID)...)
}

func (r *TaskResource) replaceSecrets(ctx context.Context, m *taskResourceModel, secretsWO types.Map, diags *diag.Diagnostics) {
	secrets := secretsToAPI(ctx, secretsWO, diags)
	if diags.HasError() {
		return
	}
	task, err := r.client.ReplaceTaskSecrets(ctx, m.EnvironmentID.ValueString(), m.ID.ValueString(), secrets)
	if err != nil {
		diags.AddError("Error setting task secrets", err.Error())
		return
	}
	diags.Append(applyTask(ctx, m, task)...)
}

func runAsChanged(planned, saved *taskRunAsModel) bool {
	if saved == nil {
		return true
	}
	plannedRequest, savedRequest := runAsToAPI(planned), runAsToAPI(saved)
	sortGrants := func(grants []client.RoleGrant) {
		sort.Slice(grants, func(i, j int) bool {
			return grants[i].Role+"/"+grants[i].ResourceID < grants[j].Role+"/"+grants[j].ResourceID
		})
	}
	sortGrants(plannedRequest.Roles)
	sortGrants(savedRequest.Roles)
	return fmt.Sprint(*plannedRequest) != fmt.Sprint(*savedRequest)
}

// applyTask writes what the API returned onto the model. secrets_wo stays null (write-only) and
// secrets_wo_version keeps its configured value. A dbt_vars document equal to the API's keeps its
// configured formatting.
func applyTask(ctx context.Context, m *taskResourceModel, t *client.Task) diag.Diagnostics {
	fields, diags := taskFieldsFromAPI(ctx, t)
	if diags.HasError() {
		return diags
	}
	if !fields.managedByTerraform() {
		diags.AddError("Unsupported task type", unsupportedTaskTypeError(fields.Type))
		return diags
	}
	if fields.DbtRun != nil && m.DbtRun != nil {
		fields.DbtRun.DbtVars = preferConfiguredJSON(m.DbtRun.DbtVars, fields.DbtRun.DbtVars)
	}
	m.ID, m.EnvironmentID, m.Slug, m.URL = fields.ID, fields.EnvironmentID, fields.Slug, fields.URL
	m.Title, m.Active, m.LabelIDs, m.Schedules = fields.Title, fields.Active, fields.LabelIDs, fields.Schedules
	m.RunAs, m.AskAI, m.SandboxedScript, m.DbtRun, m.DltRun = fields.RunAs, fields.AskAI, fields.SandboxedScript, fields.DbtRun, fields.DltRun
	m.SecretNames, m.CreatedAt, m.UpdatedAt = fields.SecretNames, fields.CreatedAt, fields.UpdatedAt
	m.SecretsWO = types.MapNull(types.StringType)
	return diags
}

func preferConfiguredJSON(configured, fromAPI types.String) types.String {
	if configured.IsNull() || configured.IsUnknown() || fromAPI.IsNull() {
		return fromAPI
	}
	normalized, err := normalizeJSON(configured.ValueString())
	if err != nil || normalized != fromAPI.ValueString() {
		return fromAPI
	}
	return configured
}
