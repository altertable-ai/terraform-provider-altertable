package client

import "encoding/json"

// ---- Whoami ----

type Principal struct {
	ID    string `json:"id"`
	Type  string `json:"type"` // "User" or "ServiceAccount"
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	Slug  string `json:"slug,omitempty"`
}

type Organization struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type WhoamiResponse struct {
	Principal    Principal    `json:"principal"`
	Organization Organization `json:"organization"`
}

// ---- Environment ----

type Environment struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Slug                string `json:"slug"`
	CloudProvider       string `json:"cloud_provider"`
	CloudProviderRegion string `json:"cloud_provider_region"`
	AIProvider          string `json:"ai_provider"`
	// AIProviderAWSBedrockRegion is only set when AIProvider is "aws_bedrock".
	AIProviderAWSBedrockRegion string `json:"ai_provider_aws_bedrock_region"`
	StorageProvider            string `json:"storage_provider"`
	// StorageRegion is the S3 region for "s3" storage and the R2 location hint for "r2" storage.
	StorageRegion string `json:"storage_region"`
	// StorageR2Jurisdiction is only set when StorageProvider is "r2".
	StorageR2Jurisdiction string `json:"storage_r2_jurisdiction"`
	CreatedAt             string `json:"created_at"`
	UpdatedAt             string `json:"updated_at"`
}

type CreateEnvironmentRequest struct {
	Name                       string `json:"name"`
	CloudProvider              string `json:"cloud_provider"`
	CloudProviderHetznerRegion string `json:"cloud_provider_hetzner_region,omitempty"`
	CloudProviderAWSRegion     string `json:"cloud_provider_aws_region,omitempty"`
	AIProvider                 string `json:"ai_provider"`
	AIProviderAWSBedrockRegion string `json:"ai_provider_aws_bedrock_region,omitempty"`
	StorageProvider            string `json:"storage_provider"`
	StorageS3Region            string `json:"storage_s3_region,omitempty"`
	StorageR2LocationHint      string `json:"storage_r2_location_hint,omitempty"`
	StorageR2Jurisdiction      string `json:"storage_r2_jurisdiction,omitempty"`
}

type EnvironmentResponse struct {
	Environment Environment `json:"environment"`
}

// ---- Service Account ----

type ServiceAccount struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Slug  string `json:"slug"`
}

type CreateServiceAccountRequest struct {
	Label string `json:"label"`
}

type UpdateServiceAccountRequest struct {
	Label string `json:"label"`
}

type ServiceAccountResponse struct {
	ServiceAccount ServiceAccount `json:"service_account"`
}

// ---- Connection ----

type Connection struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Slug          string   `json:"slug"`
	Engine        string   `json:"engine"`
	ReadOnly      bool     `json:"read_only"`
	Description   string   `json:"description"`
	Tags          []string `json:"tags"`
	Catalog       string   `json:"catalog"`
	EnvironmentID string   `json:"environment_id"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
}

type ConnectionSshTunnel struct {
	BastionHost     string `json:"bastion_host,omitempty"`
	BastionPort     int    `json:"bastion_port,omitempty"`
	BastionUsername string `json:"bastion_username,omitempty"`
}

type ConnectionMysqlConfig struct {
	Host      string               `json:"host,omitempty"`
	Port      int                  `json:"port,omitempty"`
	Database  string               `json:"database,omitempty"`
	Username  string               `json:"username,omitempty"`
	Password  string               `json:"password,omitempty"`
	Schema    string               `json:"schema,omitempty"`
	SshTunnel *ConnectionSshTunnel `json:"ssh_tunnel,omitempty"`
}

type ConnectionPostgresConfig struct {
	Host      string               `json:"host,omitempty"`
	Port      int                  `json:"port,omitempty"`
	Database  string               `json:"database,omitempty"`
	Username  string               `json:"username,omitempty"`
	Password  string               `json:"password,omitempty"`
	Schema    string               `json:"schema,omitempty"`
	SshTunnel *ConnectionSshTunnel `json:"ssh_tunnel,omitempty"`
	SSLMode   string               `json:"sslmode,omitempty"`
}

type ConnectionBigQueryConfig struct {
	Dataset           string `json:"dataset,omitempty"`
	ProjectIDOverride string `json:"project_id_override,omitempty"`
}

type ConnectionSnowflakeConfig struct {
	AccountURL string `json:"account_url,omitempty"`
	Warehouse  string `json:"warehouse,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	Database   string `json:"database,omitempty"`
}

type ConnectionBucketTablesConfig struct {
	BucketID        string                           `json:"bucket_id,omitempty"`
	AssumeImmutable bool                             `json:"assume_immutable,omitempty"`
	Tables          map[string]ConnectionBucketTable `json:"tables"`
}

type ConnectionBucketTable struct {
	Path       string `json:"path"`
	FileFormat string `json:"file_format"`
}

type ConnectionIcebergTablesConfig struct {
	BucketID string          `json:"bucket_id,omitempty"`
	Tables   json.RawMessage `json:"tables,omitempty"`
}

type ConnectionDuckDBConfig struct {
	BucketID string `json:"bucket_id,omitempty"`
	Path     string `json:"path,omitempty"`
}

type ConnectionR2CatalogConfig struct {
	Warehouse string `json:"warehouse,omitempty"`
	Endpoint  string `json:"endpoint,omitempty"`
	Token     string `json:"token,omitempty"`
}

type ConnectionS3TablesConfig struct {
	Warehouse          string `json:"warehouse,omitempty"`
	DefaultRegion      string `json:"default_region,omitempty"`
	AWSAccessKeyID     string `json:"aws_access_key_id,omitempty"`
	AWSSecretAccessKey string `json:"aws_secret_access_key,omitempty"`
}

type ConnectionGlueConfig struct {
	Warehouse     string `json:"warehouse,omitempty"`
	DefaultRegion string `json:"default_region,omitempty"`
	RoleARN       string `json:"role_arn,omitempty"`
	DefaultSchema string `json:"default_schema,omitempty"`
}

type CreateConnectionRequest struct {
	Name                string                         `json:"name"`
	Engine              string                         `json:"engine"`
	ReadOnly            bool                           `json:"read_only,omitempty"`
	Tags                []string                       `json:"tags,omitempty"`
	Description         string                         `json:"description,omitempty"`
	MysqlConfig         *ConnectionMysqlConfig         `json:"mysql_config,omitempty"`
	PostgresConfig      *ConnectionPostgresConfig      `json:"postgres_config,omitempty"`
	BigQueryConfig      *ConnectionBigQueryConfig      `json:"bigquery_config,omitempty"`
	SnowflakeConfig     *ConnectionSnowflakeConfig     `json:"snowflake_config,omitempty"`
	BucketTablesConfig  *ConnectionBucketTablesConfig  `json:"bucket_tables_config,omitempty"`
	IcebergTablesConfig *ConnectionIcebergTablesConfig `json:"iceberg_tables_config,omitempty"`
	DuckDBConfig        *ConnectionDuckDBConfig        `json:"duckdb_config,omitempty"`
	R2CatalogConfig     *ConnectionR2CatalogConfig     `json:"r2_catalog_config,omitempty"`
	S3TablesConfig      *ConnectionS3TablesConfig      `json:"s3_tables_config,omitempty"`
	GlueConfig          *ConnectionGlueConfig          `json:"glue_config,omitempty"`
}

type UpdateConnectionRequest struct {
	Name                string                         `json:"name,omitempty"`
	ReadOnly            *bool                          `json:"read_only,omitempty"`
	Tags                []string                       `json:"tags,omitempty"`
	Description         *string                        `json:"description,omitempty"`
	MysqlConfig         *ConnectionMysqlConfig         `json:"mysql_config,omitempty"`
	PostgresConfig      *ConnectionPostgresConfig      `json:"postgres_config,omitempty"`
	BigQueryConfig      *ConnectionBigQueryConfig      `json:"bigquery_config,omitempty"`
	SnowflakeConfig     *ConnectionSnowflakeConfig     `json:"snowflake_config,omitempty"`
	BucketTablesConfig  *ConnectionBucketTablesConfig  `json:"bucket_tables_config,omitempty"`
	IcebergTablesConfig *ConnectionIcebergTablesConfig `json:"iceberg_tables_config,omitempty"`
	DuckDBConfig        *ConnectionDuckDBConfig        `json:"duckdb_config,omitempty"`
	R2CatalogConfig     *ConnectionR2CatalogConfig     `json:"r2_catalog_config,omitempty"`
	S3TablesConfig      *ConnectionS3TablesConfig      `json:"s3_tables_config,omitempty"`
	GlueConfig          *ConnectionGlueConfig          `json:"glue_config,omitempty"`
}

type ConnectionResponse struct {
	Connection Connection `json:"connection"`
}

type ConnectionsListResponse struct {
	Connections []Connection `json:"connections"`
}

// ---- Database ----

type Database struct {
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	Slug                  string   `json:"slug"`
	ReadOnly              bool     `json:"read_only"`
	BuiltIn               bool     `json:"built_in"`
	Description           string   `json:"description"`
	Tags                  []string `json:"tags"`
	Catalog               string   `json:"catalog"`
	BucketID              string   `json:"bucket_id"`
	SnapshotRetentionDays int      `json:"snapshot_retention_days"`
	EnvironmentID         string   `json:"environment_id"`
	CreatedAt             string   `json:"created_at"`
	UpdatedAt             string   `json:"updated_at"`
}

type CreateDatabaseRequest struct {
	Name                  string   `json:"name"`
	BucketID              string   `json:"bucket_id,omitempty"`
	ReadOnly              bool     `json:"read_only,omitempty"`
	Tags                  []string `json:"tags,omitempty"`
	SnapshotRetentionDays *int     `json:"snapshot_retention_days,omitempty"`
	Description           string   `json:"description,omitempty"`
}

type UpdateDatabaseRequest struct {
	Name                  string   `json:"name,omitempty"`
	ReadOnly              *bool    `json:"read_only,omitempty"`
	Tags                  []string `json:"tags,omitempty"`
	SnapshotRetentionDays *int     `json:"snapshot_retention_days,omitempty"`
	Description           *string  `json:"description,omitempty"`
}

type DatabaseResponse struct {
	Database Database `json:"database"`
}

type DatabasesListResponse struct {
	Databases []Database `json:"databases"`
}

// ---- Bucket ----

type Bucket struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	Region        string `json:"region"`
	Endpoint      string `json:"endpoint"`
	RoleARN       string `json:"role_arn"`
	Provider      string `json:"provider"` // derived server-side from endpoint: s3, r2, gcs or custom
	BuiltIn       bool   `json:"built_in"`
	EnvironmentID string `json:"environment_id"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

// Exactly one auth method: an access key pair or a role ARN.
type CreateBucketRequest struct {
	Name            string `json:"name"`
	AccessKeyID     string `json:"access_key_id,omitempty"`
	SecretAccessKey string `json:"secret_access_key,omitempty"`
	RoleARN         string `json:"role_arn,omitempty"`
	Region          string `json:"region,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
}

// The API applies only non-blank fields; a field cannot be cleared in place, except
// that sending only one auth method (access keys or role ARN) clears the other.
type UpdateBucketRequest struct {
	Name            string `json:"name,omitempty"`
	AccessKeyID     string `json:"access_key_id,omitempty"`
	SecretAccessKey string `json:"secret_access_key,omitempty"`
	RoleARN         string `json:"role_arn,omitempty"`
	Region          string `json:"region,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
}

type BucketResponse struct {
	Bucket Bucket `json:"bucket"`
}

type BucketsListResponse struct {
	Buckets []Bucket `json:"buckets"`
}

// ---- Credential ----

type Credential struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	Username      string `json:"username"`
	Default       bool   `json:"default"`
	Active        bool   `json:"active"`
	EnvironmentID string `json:"environment_id"`
	CreatedAt     string `json:"created_at"`
	ExpiresAt     string `json:"expires_at"`
	RevokedAt     string `json:"revoked_at"`
	LastRotatedAt string `json:"last_rotated_at"`
}

type CreateCredentialRequest struct {
	Label string `json:"label,omitempty"`
}

type CreateCredentialResponse struct {
	Credential Credential `json:"credential"`
	Password   string     `json:"password"`
}

type CredentialResponse struct {
	Credential Credential `json:"credential"`
}

// ---- User ----

// User is an organization membership or a pending invitation. IacID is the stable Terraform
// identity: it stays constant across the invitation → acceptance transition. ID (the user
// UUID) is empty until the invitation is accepted, and InvitationID (the invitation UUID) is
// empty once it has been. The API sends JSON null for those absent fields, which decodes to
// the empty string here.
type User struct {
	ID           string `json:"id"`
	InvitationID string `json:"invitation_id"`
	IacID        string `json:"iac_id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
}

type CreateUserRequest struct {
	Email string `json:"email"`
}

type UserResponse struct {
	User User `json:"user"`
}

// ---- Role set ----

type RoleGrant struct {
	Role       string `json:"role"`
	ResourceID string `json:"resource_id,omitempty"`
}

// Exactly one of UserID or ServiceAccountID is set.
type PrincipalRef struct {
	UserID           string `json:"user_id,omitempty"`
	ServiceAccountID string `json:"service_account_id,omitempty"`
}

type RoleSet struct {
	PrincipalID string      `json:"principal_id"`
	Grants      []RoleGrant `json:"grants"`
}

// ---- Task ----

type TaskRepository struct {
	Provider     string `json:"provider"`
	RepoFullName string `json:"repo_full_name"`
	GitRef       string `json:"git_ref,omitempty"`
}

type AskAITaskConfig struct {
	Instructions string `json:"instructions"`
}

type SandboxedScriptTaskConfig struct {
	Script               string          `json:"script,omitempty"`
	ScriptRuntime        string          `json:"script_runtime,omitempty"`
	TimeoutSeconds       *int64          `json:"timeout_seconds,omitempty"`
	AllowOverlappingRuns *bool           `json:"allow_overlapping_runs,omitempty"`
	Repository           *TaskRepository `json:"repository,omitempty"`
	WorkingDirectory     string          `json:"working_directory,omitempty"`
}

type DbtRunTaskConfig struct {
	Repository       TaskRepository  `json:"repository"`
	TargetDatabaseID string          `json:"target_database_id"`
	TargetSchema     string          `json:"target_schema"`
	DbtSelect        string          `json:"dbt_select"`
	DbtVars          json.RawMessage `json:"dbt_vars,omitempty"`
	ProjectDir       string          `json:"project_dir,omitempty"`
	DbtCommand       string          `json:"dbt_command,omitempty"`
	DbtTarget        string          `json:"dbt_target,omitempty"`
	TimeoutSeconds   *int64          `json:"timeout_seconds,omitempty"`
	Threads          *int64          `json:"threads,omitempty"`
}

type DltRunTaskConfig struct {
	Script           string          `json:"script,omitempty"`
	Instructions     string          `json:"instructions,omitempty"`
	TargetDatabaseID string          `json:"target_database_id"`
	TargetSchema     string          `json:"target_schema"`
	TimeoutSeconds   *int64          `json:"timeout_seconds,omitempty"`
	ScriptRuntime    string          `json:"script_runtime,omitempty"`
	Repository       *TaskRepository `json:"repository,omitempty"`
	WorkingDirectory string          `json:"working_directory,omitempty"`
}

type TaskRunAs struct {
	Mode             string      `json:"mode"`
	ServiceAccountID string      `json:"service_account_id,omitempty"`
	Roles            []RoleGrant `json:"roles,omitempty"`
}

type TaskTrigger struct {
	ID             string `json:"id,omitempty"`
	Kind           string `json:"kind"`
	Enabled        *bool  `json:"enabled,omitempty"`
	CronExpression string `json:"cron_expression,omitempty"`
	EventKind      string `json:"event_kind,omitempty"`
}

type Task struct {
	ID              string                     `json:"id"`
	Slug            string                     `json:"slug"`
	Type            string                     `json:"type"`
	Title           string                     `json:"title"`
	Active          bool                       `json:"active"`
	LabelIDs        []string                   `json:"label_ids"`
	Triggers        []TaskTrigger              `json:"triggers"`
	RunAs           TaskRunAs                  `json:"run_as"`
	AskAI           *AskAITaskConfig           `json:"ask_ai,omitempty"`
	SandboxedScript *SandboxedScriptTaskConfig `json:"sandboxed_script,omitempty"`
	DbtRun          *DbtRunTaskConfig          `json:"dbt_run,omitempty"`
	DltRun          *DltRunTaskConfig          `json:"dlt_run,omitempty"`
	SecretNames     []string                   `json:"secret_names"`
	URL             string                     `json:"url"`
	EnvironmentID   string                     `json:"environment_id"`
	CreatedAt       string                     `json:"created_at"`
	UpdatedAt       string                     `json:"updated_at"`
}

type CreateTaskRequest struct {
	Title           string                     `json:"title,omitempty"`
	Active          *bool                      `json:"active,omitempty"`
	LabelIDs        []string                   `json:"label_ids,omitempty"`
	Triggers        []TaskTrigger              `json:"triggers,omitempty"`
	RunAs           *TaskRunAs                 `json:"run_as,omitempty"`
	AskAI           *AskAITaskConfig           `json:"ask_ai,omitempty"`
	SandboxedScript *SandboxedScriptTaskConfig `json:"sandboxed_script,omitempty"`
	DbtRun          *DbtRunTaskConfig          `json:"dbt_run,omitempty"`
	DltRun          *DltRunTaskConfig          `json:"dlt_run,omitempty"`
}

// LabelIDs and Triggers are pointers so an empty list is still sent, clearing them.
type UpdateTaskRequest struct {
	Title           string                     `json:"title,omitempty"`
	Active          *bool                      `json:"active,omitempty"`
	LabelIDs        *[]string                  `json:"label_ids,omitempty"`
	Triggers        *[]TaskTrigger             `json:"triggers,omitempty"`
	RunAs           *TaskRunAs                 `json:"run_as,omitempty"`
	AskAI           *AskAITaskConfig           `json:"ask_ai,omitempty"`
	SandboxedScript *SandboxedScriptTaskConfig `json:"sandboxed_script,omitempty"`
	DbtRun          *DbtRunTaskConfig          `json:"dbt_run,omitempty"`
	DltRun          *DltRunTaskConfig          `json:"dlt_run,omitempty"`
}

type TaskResponse struct {
	Task Task `json:"task"`
}

type TaskSecret struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
}

type replaceTaskSecretsRequest struct {
	Secrets []TaskSecret `json:"secrets"`
}

// A policy covers every catalog of its environment (scope_id is the environment id) or one
// catalog (scope_id is the catalog id).
const (
	AccessPolicyScopeEnvironment = "environment"
	AccessPolicyScopeCatalog     = "catalog"
)

type AccessPolicy struct {
	ID            string                 `json:"id"`
	Slug          string                 `json:"slug"`
	Name          string                 `json:"name"`
	Description   string                 `json:"description"`
	Enabled       bool                   `json:"enabled"`
	ScopeType     string                 `json:"scope_type"`
	ScopeID       string                 `json:"scope_id"`
	Definition    AccessPolicyDefinition `json:"definition"`
	EnvironmentID string                 `json:"environment_id"`
	CreatedAt     string                 `json:"created_at"`
	UpdatedAt     string                 `json:"updated_at"`
}

type AccessPolicyDefinition struct {
	RowFilters           []AccessPolicyRowFilter  `json:"row_filters"`
	Masks                []AccessPolicyMask       `json:"masks"`
	VisibilityAllowlists []AccessPolicyVisibility `json:"visibility_allowlists"`
}

type AccessPolicyRowFilter struct {
	Target AccessPolicyTarget     `json:"target"`
	Filter AccessPolicyExpression `json:"filter"`
}

type AccessPolicyMask struct {
	Target      AccessPolicyTarget      `json:"target"`
	Replacement AccessPolicyReplacement `json:"replacement"`
}

type AccessPolicyVisibility struct {
	Target         AccessPolicyTarget `json:"target"`
	AuthorizeViews bool               `json:"authorize_views"`
}

type AccessPolicyTarget struct {
	TablePatterns []string `json:"table_patterns,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	Columns       []string `json:"columns,omitempty"`
}

type AccessPolicyReplacement struct {
	ByType  []AccessPolicyTypeReplacement `json:"by_type,omitempty"`
	Default *AccessPolicyExpression       `json:"default,omitempty"`
}

type AccessPolicyTypeReplacement struct {
	Type       string                 `json:"type"`
	Expression AccessPolicyExpression `json:"expression"`
}

type AccessPolicyExpression struct {
	SQL string `json:"sql"`
}

type AccessPolicyResponse struct {
	AccessPolicy AccessPolicy `json:"access_policy"`
}

type CreateAccessPolicyRequest struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	Enabled     bool                   `json:"enabled"`
	ScopeType   string                 `json:"scope_type"`
	ScopeID     string                 `json:"scope_id"`
	Definition  AccessPolicyDefinition `json:"definition"`
}

// UpdateAccessPolicyRequest sends every field: an empty description clears it.
type UpdateAccessPolicyRequest struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Enabled     bool                   `json:"enabled"`
	ScopeType   string                 `json:"scope_type"`
	ScopeID     string                 `json:"scope_id"`
	Definition  AccessPolicyDefinition `json:"definition"`
}

// AccessPolicySubject names one principal by exactly one reference. A bot is named by its slug in
// the policy's environment, such as "cousteau".
type AccessPolicySubject struct {
	UserID           string `json:"user_id,omitempty"`
	ServiceAccountID string `json:"service_account_id,omitempty"`
	BotSlug          string `json:"bot_slug,omitempty"`
}

type AccessPolicyBinding struct {
	AccessPolicyID    string                `json:"access_policy_id"`
	AppliesToEveryone bool                  `json:"applies_to_everyone"`
	Except            []AccessPolicySubject `json:"except"`
	Subjects          []AccessPolicySubject `json:"subjects"`
}

type AccessPolicyBindingResponse struct {
	AccessPolicyBinding AccessPolicyBinding `json:"access_policy_binding"`
}

// ReplaceAccessPolicyBindingRequest sends except only for a binding that applies to everyone, and
// subjects only for one that does not: the API refuses the other list.
type ReplaceAccessPolicyBindingRequest struct {
	AppliesToEveryone bool                  `json:"applies_to_everyone"`
	Except            []AccessPolicySubject `json:"except,omitempty"`
	Subjects          []AccessPolicySubject `json:"subjects,omitempty"`
}
