package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	taskTypeAskAI           = "ask_ai"
	taskTypeSandboxedScript = "sandboxed_script"
	taskTypeDbtRun          = "dbt_run"
	taskTypeDltRun          = "dlt_run"

	runAsModeCreator             = "creator"
	runAsModeSpecificPermissions = "specific_permissions"
	runAsModeServiceAccount      = "service_account"

	triggerKindSchedule = "schedule"
)

type taskRunAsModel struct {
	Mode             types.String    `tfsdk:"mode"`
	Roles            []taskRoleModel `tfsdk:"roles"`
	ServiceAccountID types.String    `tfsdk:"service_account_id"`
}

type taskRoleModel struct {
	Role       types.String `tfsdk:"role"`
	ResourceID types.String `tfsdk:"resource_id"`
}

type taskRepositoryModel struct {
	Provider     types.String `tfsdk:"provider"`
	RepoFullName types.String `tfsdk:"repo_full_name"`
	GitRef       types.String `tfsdk:"git_ref"`
}

type askAITaskModel struct {
	Instructions types.String `tfsdk:"instructions"`
}

type sandboxedScriptTaskModel struct {
	Repository           *taskRepositoryModel `tfsdk:"repository"`
	WorkingDirectory     types.String         `tfsdk:"working_directory"`
	Script               types.String         `tfsdk:"script"`
	ScriptRuntime        types.String         `tfsdk:"script_runtime"`
	TimeoutSeconds       types.Int64          `tfsdk:"timeout_seconds"`
	AllowOverlappingRuns types.Bool           `tfsdk:"allow_overlapping_runs"`
}

type dbtRunTaskModel struct {
	Repository       *taskRepositoryModel `tfsdk:"repository"`
	TargetDatabaseID types.String         `tfsdk:"target_database_id"`
	TargetSchema     types.String         `tfsdk:"target_schema"`
	DbtSelect        types.String         `tfsdk:"dbt_select"`
	DbtVars          types.String         `tfsdk:"dbt_vars"`
	ProjectDir       types.String         `tfsdk:"project_dir"`
	DbtCommand       types.String         `tfsdk:"dbt_command"`
	DbtTarget        types.String         `tfsdk:"dbt_target"`
	TimeoutSeconds   types.Int64          `tfsdk:"timeout_seconds"`
	Threads          types.Int64          `tfsdk:"threads"`
}

type dltRunTaskModel struct {
	Repository       *taskRepositoryModel `tfsdk:"repository"`
	WorkingDirectory types.String         `tfsdk:"working_directory"`
	Script           types.String         `tfsdk:"script"`
	ScriptRuntime    types.String         `tfsdk:"script_runtime"`
	Instructions     types.String         `tfsdk:"instructions"`
	TargetDatabaseID types.String         `tfsdk:"target_database_id"`
	TargetSchema     types.String         `tfsdk:"target_schema"`
	TimeoutSeconds   types.Int64          `tfsdk:"timeout_seconds"`
}

// taskFields holds what the resource and the data source both read back from the API.
type taskFields struct {
	ID              types.String
	EnvironmentID   types.String
	Slug            types.String
	Type            string
	URL             types.String
	Title           types.String
	Active          types.Bool
	LabelIDs        types.Set
	Schedules       types.Set
	RunAs           *taskRunAsModel
	AskAI           *askAITaskModel
	SandboxedScript *sandboxedScriptTaskModel
	DbtRun          *dbtRunTaskModel
	DltRun          *dltRunTaskModel
	SecretNames     types.Set
	CreatedAt       types.String
	UpdatedAt       types.String
}

func taskFieldsFromAPI(ctx context.Context, t *client.Task) (taskFields, diag.Diagnostics) {
	var diags diag.Diagnostics
	fields := taskFields{
		ID:              types.StringValue(t.ID),
		EnvironmentID:   types.StringValue(t.EnvironmentID),
		Slug:            types.StringValue(t.Slug),
		Type:            t.Type,
		URL:             types.StringValue(t.URL),
		Title:           optString(t.Title),
		Active:          types.BoolValue(t.Active),
		RunAs:           runAsFromAPI(t.RunAs),
		AskAI:           askAIFromAPI(t.AskAI),
		SandboxedScript: sandboxedScriptFromAPI(t.SandboxedScript),
		DbtRun:          dbtRunFromAPI(t.DbtRun),
		DltRun:          dltRunFromAPI(t.DltRun),
		CreatedAt:       types.StringValue(t.CreatedAt),
		UpdatedAt:       types.StringValue(t.UpdatedAt),
	}
	fields.LabelIDs = stringSetOrNull(ctx, t.LabelIDs, &diags)
	fields.Schedules = stringSetOrNull(ctx, scheduleCronExpressions(t.Triggers), &diags)
	fields.SecretNames = stringSet(ctx, t.SecretNames, &diags)
	return fields, diags
}

func (f taskFields) managedByTerraform() bool {
	return f.AskAI != nil || f.SandboxedScript != nil || f.DbtRun != nil || f.DltRun != nil
}

func scheduleCronExpressions(triggers []client.TaskTrigger) []string {
	cronExpressions := []string{}
	for _, trigger := range triggers {
		if trigger.Kind == triggerKindSchedule {
			cronExpressions = append(cronExpressions, trigger.CronExpression)
		}
	}
	return cronExpressions
}

func runAsFromAPI(runAs client.TaskRunAs) *taskRunAsModel {
	m := &taskRunAsModel{Mode: types.StringValue(runAs.Mode), ServiceAccountID: optString(runAs.ServiceAccountID)}
	if runAs.Mode == runAsModeSpecificPermissions {
		m.Roles = make([]taskRoleModel, 0, len(runAs.Roles))
		for _, grant := range runAs.Roles {
			m.Roles = append(m.Roles, taskRoleModel{Role: types.StringValue(grant.Role), ResourceID: types.StringValue(grant.ResourceID)})
		}
	}
	return m
}

func repositoryFromAPI(repository *client.TaskRepository) *taskRepositoryModel {
	if repository == nil {
		return nil
	}
	return &taskRepositoryModel{
		Provider:     types.StringValue(repository.Provider),
		RepoFullName: types.StringValue(repository.RepoFullName),
		GitRef:       optString(repository.GitRef),
	}
}

func askAIFromAPI(config *client.AskAITaskConfig) *askAITaskModel {
	if config == nil {
		return nil
	}
	return &askAITaskModel{Instructions: types.StringValue(config.Instructions)}
}

func sandboxedScriptFromAPI(config *client.SandboxedScriptTaskConfig) *sandboxedScriptTaskModel {
	if config == nil {
		return nil
	}
	return &sandboxedScriptTaskModel{
		Repository:           repositoryFromAPI(config.Repository),
		WorkingDirectory:     optString(config.WorkingDirectory),
		Script:               optString(config.Script),
		ScriptRuntime:        optString(config.ScriptRuntime),
		TimeoutSeconds:       optInt64(config.TimeoutSeconds),
		AllowOverlappingRuns: types.BoolValue(config.AllowOverlappingRuns != nil && *config.AllowOverlappingRuns),
	}
}

func dbtRunFromAPI(config *client.DbtRunTaskConfig) *dbtRunTaskModel {
	if config == nil {
		return nil
	}
	repository := config.Repository
	return &dbtRunTaskModel{
		Repository:       repositoryFromAPI(&repository),
		TargetDatabaseID: types.StringValue(config.TargetDatabaseID),
		TargetSchema:     types.StringValue(config.TargetSchema),
		DbtSelect:        types.StringValue(config.DbtSelect),
		DbtVars:          normalizedJSONOrNull(config.DbtVars),
		ProjectDir:       optString(config.ProjectDir),
		DbtCommand:       optString(config.DbtCommand),
		DbtTarget:        optString(config.DbtTarget),
		TimeoutSeconds:   optInt64(config.TimeoutSeconds),
		Threads:          optInt64(config.Threads),
	}
}

func dltRunFromAPI(config *client.DltRunTaskConfig) *dltRunTaskModel {
	if config == nil {
		return nil
	}
	return &dltRunTaskModel{
		Repository:       repositoryFromAPI(config.Repository),
		WorkingDirectory: optString(config.WorkingDirectory),
		Script:           optString(config.Script),
		ScriptRuntime:    optString(config.ScriptRuntime),
		Instructions:     optString(config.Instructions),
		TargetDatabaseID: types.StringValue(config.TargetDatabaseID),
		TargetSchema:     types.StringValue(config.TargetSchema),
		TimeoutSeconds:   optInt64(config.TimeoutSeconds),
	}
}

func optInt64(value *int64) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}
	return types.Int64Value(*value)
}

func stringSet(ctx context.Context, values []string, diags *diag.Diagnostics) types.Set {
	if values == nil {
		values = []string{}
	}
	set, d := types.SetValueFrom(ctx, types.StringType, values)
	diags.Append(d...)
	return set
}

// An empty list reads back as null, so leaving the attribute out of the configuration means "none".
func stringSetOrNull(ctx context.Context, values []string, diags *diag.Diagnostics) types.Set {
	if len(values) == 0 {
		return types.SetNull(types.StringType)
	}
	return stringSet(ctx, values, diags)
}

func normalizedJSONOrNull(raw json.RawMessage) types.String {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return types.StringNull()
	}
	normalized, err := normalizeJSON(string(raw))
	if err != nil {
		return types.StringValue(string(raw))
	}
	return types.StringValue(normalized)
}

// normalizeJSON re-encodes a document with sorted keys and no whitespace, like Terraform's jsonencode.
func normalizeJSON(document string) (string, error) {
	var decoded any
	if err := json.Unmarshal([]byte(document), &decoded); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(decoded)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// ---- Terraform model -> API request ----

func setStrings(ctx context.Context, set types.Set, diags *diag.Diagnostics) []string {
	values := []string{}
	if set.IsNull() || set.IsUnknown() {
		return values
	}
	diags.Append(set.ElementsAs(ctx, &values, false)...)
	sort.Strings(values)
	return values
}

func mapStrings(ctx context.Context, m types.Map, diags *diag.Diagnostics) map[string]string {
	values := map[string]string{}
	if m.IsNull() || m.IsUnknown() {
		return values
	}
	diags.Append(m.ElementsAs(ctx, &values, false)...)
	return values
}

func int64Pointer(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	v := value.ValueInt64()
	return &v
}

func boolPointer(value types.Bool) *bool {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	v := value.ValueBool()
	return &v
}

func repositoryToAPI(m *taskRepositoryModel) *client.TaskRepository {
	if m == nil {
		return nil
	}
	return &client.TaskRepository{
		Provider:     m.Provider.ValueString(),
		RepoFullName: m.RepoFullName.ValueString(),
		GitRef:       m.GitRef.ValueString(),
	}
}

func runAsToAPI(m *taskRunAsModel) *client.TaskRunAs {
	runAs := &client.TaskRunAs{Mode: m.Mode.ValueString()}
	switch runAs.Mode {
	case runAsModeSpecificPermissions:
		for _, role := range m.Roles {
			runAs.Roles = append(runAs.Roles, client.RoleGrant{Role: role.Role.ValueString(), ResourceID: role.ResourceID.ValueString()})
		}
	case runAsModeServiceAccount:
		runAs.ServiceAccountID = m.ServiceAccountID.ValueString()
	}
	return runAs
}

// typeConfigToAPI fills the one type config the model holds. Settings-backed types replace their
// settings on every update, so the full config is always sent.
func typeConfigToAPI(ctx context.Context, m *taskResourceModel, req *client.CreateTaskRequest, diags *diag.Diagnostics) {
	switch {
	case m.AskAI != nil:
		req.AskAI = &client.AskAITaskConfig{Instructions: m.AskAI.Instructions.ValueString()}
	case m.SandboxedScript != nil:
		config := m.SandboxedScript
		req.SandboxedScript = &client.SandboxedScriptTaskConfig{
			Script:               config.Script.ValueString(),
			ScriptRuntime:        config.ScriptRuntime.ValueString(),
			TimeoutSeconds:       int64Pointer(config.TimeoutSeconds),
			AllowOverlappingRuns: boolPointer(config.AllowOverlappingRuns),
			Repository:           repositoryToAPI(config.Repository),
			WorkingDirectory:     config.WorkingDirectory.ValueString(),
		}
	case m.DbtRun != nil:
		config := m.DbtRun
		req.DbtRun = &client.DbtRunTaskConfig{
			Repository:       *repositoryToAPI(config.Repository),
			TargetDatabaseID: config.TargetDatabaseID.ValueString(),
			TargetSchema:     config.TargetSchema.ValueString(),
			DbtSelect:        config.DbtSelect.ValueString(),
			ProjectDir:       config.ProjectDir.ValueString(),
			DbtCommand:       config.DbtCommand.ValueString(),
			DbtTarget:        config.DbtTarget.ValueString(),
			TimeoutSeconds:   int64Pointer(config.TimeoutSeconds),
			Threads:          int64Pointer(config.Threads),
		}
		if !config.DbtVars.IsNull() && !config.DbtVars.IsUnknown() {
			req.DbtRun.DbtVars = json.RawMessage(config.DbtVars.ValueString())
		}
	case m.DltRun != nil:
		config := m.DltRun
		req.DltRun = &client.DltRunTaskConfig{
			Script:           config.Script.ValueString(),
			Instructions:     config.Instructions.ValueString(),
			TargetDatabaseID: config.TargetDatabaseID.ValueString(),
			TargetSchema:     config.TargetSchema.ValueString(),
			TimeoutSeconds:   int64Pointer(config.TimeoutSeconds),
			ScriptRuntime:    config.ScriptRuntime.ValueString(),
			Repository:       repositoryToAPI(config.Repository),
			WorkingDirectory: config.WorkingDirectory.ValueString(),
		}
	}
}

func setUpdateTypeConfig(in *client.UpdateTaskRequest, c client.CreateTaskRequest) {
	in.AskAI, in.SandboxedScript = c.AskAI, c.SandboxedScript
	in.DbtRun, in.DltRun = c.DbtRun, c.DltRun
}

func scheduleTriggersToAPI(cronExpressions []string) []client.TaskTrigger {
	triggers := make([]client.TaskTrigger, 0, len(cronExpressions))
	for _, cronExpression := range cronExpressions {
		triggers = append(triggers, client.TaskTrigger{Kind: triggerKindSchedule, CronExpression: cronExpression})
	}
	return triggers
}

func secretsToAPI(ctx context.Context, secretsWO types.Map, diags *diag.Diagnostics) []client.TaskSecret {
	valuesByName := mapStrings(ctx, secretsWO, diags)
	names := make([]string, 0, len(valuesByName))
	for name := range valuesByName {
		names = append(names, name)
	}
	sort.Strings(names)
	secrets := make([]client.TaskSecret, 0, len(names))
	for _, name := range names {
		secrets = append(secrets, client.TaskSecret{Name: name, Value: valuesByName[name]})
	}
	return secrets
}

func unsupportedTaskTypeError(taskType string) string {
	return fmt.Sprintf("Tasks of type %q cannot be managed by Terraform yet; only ask_ai, sandboxed_script, dbt_run and dlt_run tasks can.", taskType)
}
