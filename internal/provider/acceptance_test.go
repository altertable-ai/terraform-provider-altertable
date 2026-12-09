package provider

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/altertable-ai/terraform-provider-altertable/internal/client"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// These acceptance tests run only when TF_ACC is set; resource.Test skips them otherwise.

func testAccClient() *client.Client {
	return client.NewClient(os.Getenv("ALTERTABLE_API_URL"), os.Getenv("ALTERTABLE_API_KEY"), "test")
}

// testAccEnvironmentConfig renders an altertable_environment block.
func testAccEnvironmentConfig(resourceName, name string) string {
	return fmt.Sprintf(`resource "altertable_environment" "%s" {
  name                  = "%s"
  cloud_provider        = "hetzner"
  cloud_provider_region = "fsn1"
  storage_provider      = "r2"
}
`, resourceName, name)
}

// checkDestroyed asserts every resource of resourceType is gone from the API after destroy.
// Deletes are synchronous, so one GET suffices: a hit means the resource leaked.
func checkDestroyed(resourceType string, probe func(attrs map[string]string) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for name, rs := range s.RootModule().Resources {
			if rs.Type != resourceType {
				continue
			}
			switch err := probe(rs.Primary.Attributes); {
			case err == nil:
				return fmt.Errorf("%s still exists on the API after destroy", name)
			case !isNotFound(err):
				return fmt.Errorf("%s: unexpected error verifying destroy: %w", name, err)
			}
		}
		return nil
	}
}

func catalogCheckDestroy() resource.TestCheckFunc {
	return checkDestroyed("altertable_catalog", func(a map[string]string) error {
		c := testAccClient()
		if isDatabaseEngine(a["engine"]) {
			_, err := c.GetDatabase(context.Background(), a["environment_id"], a["id"])
			return err
		}
		_, err := c.GetConnection(context.Background(), a["environment_id"], a["id"])
		return err
	})
}

func TestAccEnvironmentResource_basic(t *testing.T) {
	config := testAccEnvironmentConfig("test", "Terraform Acceptance Test")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: checkDestroyed("altertable_environment", func(a map[string]string) error {
			_, err := testAccClient().GetEnvironment(context.Background(), a["id"])
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("altertable_environment.test", "id"),
					resource.TestCheckResourceAttr("altertable_environment.test", "name", "Terraform Acceptance Test"),
					resource.TestCheckResourceAttr("altertable_environment.test", "cloud_provider", "hetzner"),
					resource.TestCheckResourceAttr("altertable_environment.test", "cloud_provider_region", "fsn1"),
					resource.TestCheckResourceAttr("altertable_environment.test", "ai_provider", "default"),
					resource.TestCheckNoResourceAttr("altertable_environment.test", "ai_provider_aws_bedrock_region"),
					resource.TestCheckResourceAttr("altertable_environment.test", "storage_provider", "r2"),
					resource.TestCheckResourceAttrSet("altertable_environment.test", "storage_region"),
					resource.TestCheckResourceAttrSet("altertable_environment.test", "storage_r2_jurisdiction"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentityValueMatchesState("altertable_environment.test", tfjsonpath.New("id")),
				},
			},
			{
				ResourceName:    "altertable_environment.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

func TestAccCatalogResource_basic(t *testing.T) {
	configFmt := testAccEnvironmentConfig("test", "Terraform Acceptance Test") + `
resource "altertable_catalog" "test" {
  environment_id = altertable_environment.test.id
  engine         = "altertable"
  name           = "%s"
}`
	config := fmt.Sprintf(configFmt, "Terraform Acceptance Test Catalog")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             catalogCheckDestroy(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("altertable_catalog.test", "id"),
					resource.TestCheckResourceAttrPair("altertable_catalog.test", "environment_id", "altertable_environment.test", "id"),
					resource.TestCheckResourceAttr("altertable_catalog.test", "engine", "altertable"),
					resource.TestCheckResourceAttr("altertable_catalog.test", "name", "Terraform Acceptance Test Catalog"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentityValueMatchesState("altertable_catalog.test", tfjsonpath.New("environment_id")),
					statecheck.ExpectIdentityValueMatchesState("altertable_catalog.test", tfjsonpath.New("id")),
				},
			},
			{
				// Rename = in-place update; regression for updated_at pinned via UseStateForUnknown.
				Config: fmt.Sprintf(configFmt, "Terraform Acceptance Test Catalog Renamed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("altertable_catalog.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("altertable_catalog.test", "name", "Terraform Acceptance Test Catalog Renamed"),
			},
			{
				// Back-compat import via the "environment_id:id" colon string.
				ResourceName:      "altertable_catalog.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["altertable_catalog.test"]
					return rs.Primary.Attributes["environment_id"] + ":" + rs.Primary.Attributes["id"], nil
				},
			},
			{
				// Import via the typed identity block (Terraform 1.12+).
				ResourceName:    "altertable_catalog.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

// Every connection engine must create, read back and plan clean. Hosts must be public and resolvable
// (the backend refuses private or unresolvable ones); credentials are fake, as the backend does not
// test connectivity on create.
func TestAccCatalogResource_connections(t *testing.T) {
	postgresConfig := `postgres_config = {
    host     = "example.com"
    port     = 5432
    database = "acc_test"
    username = "acc_test"
    password = "not-a-real-password"
  }`
	mysqlConfig := `mysql_config = {
    host     = "example.com"
    port     = 3306
    database = "acc_test"
    username = "acc_test"
    password = "not-a-real-password"
  }`
	connectionConfigByEngine := map[string]string{
		"postgres": postgresConfig,
		"redshift": postgresConfig,
		"supabase": postgresConfig,
		"mysql":    mysqlConfig,
		"mariadb":  mysqlConfig,
		"snowflake": `snowflake_config = {
    account_url = "https://example.snowflakecomputing.com"
    warehouse   = "ACC_TEST"
    username    = "acc_test"
    password    = "not-a-real-password"
  }`,
		"bucket_tables": `bucket_tables_config = {
    bucket_id = altertable_bucket.test.id
    tables = {
      events = { path = "events/**/*.parquet", file_format = "parquet" }
    }
  }`,
		"iceberg_tables": `iceberg_tables_config = {
    bucket_id = altertable_bucket.test.id
    tables    = jsonencode({ events = "warehouse/events" })
  }`,
		"duckdb": `duckdb_config = {
    bucket_id = altertable_bucket.test.id
    path      = "acc_test.duckdb"
  }`,
		"r2_catalog": `r2_catalog_config = {
    warehouse = "acc_test"
    endpoint  = "https://example.com"
    token     = "not-a-real-token"
  }`,
		"s3_tables": `s3_tables_config = {
    warehouse             = "arn:aws:s3tables:us-east-1:123456789012:bucket/acc-test"
    default_region        = "us-east-1"
    aws_access_key_id     = "EXAMPLE"
    aws_secret_access_key = "EXAMPLEKEY"
  }`,
		"glue": `glue_config = {
    warehouse      = "123456789012"
    default_region = "us-east-1"
    role_arn       = "arn:aws:iam::123456789012:role/acc-test"
    default_schema = "acc_test"
  }`,
	}

	for _, engine := range connectionEngines {
		t.Run(engine, func(t *testing.T) {
			if engine == "big_query" {
				t.Skip("big_query needs service-account credentials, which the REST API does not accept yet (see engineBlocks)")
			}
			connectionConfig, ok := connectionConfigByEngine[engine]
			if !ok {
				t.Fatalf("no acceptance config for engine %q", engine)
			}
			testAccConnectionCatalog(t, engine, connectionConfig)
		})
	}
}

func testAccConnectionCatalog(t *testing.T, engine, connectionConfig string) {
	config := testAccEnvironmentConfig("test", "Terraform Acceptance Test") + testAccBucketConfig(connectionConfig) + fmt.Sprintf(`
resource "altertable_catalog" "test" {
  environment_id = altertable_environment.test.id
  engine         = %q
  name           = "Terraform Acceptance Test %s"

  %s
}`, engine, engine, connectionConfig)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             catalogCheckDestroy(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("altertable_catalog.test", "id"),
					resource.TestCheckResourceAttr("altertable_catalog.test", "engine", engine),
					resource.TestCheckResourceAttrPair("altertable_catalog.test", "environment_id", "altertable_environment.test", "id"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentityValueMatchesState("altertable_catalog.test", tfjsonpath.New("environment_id")),
					statecheck.ExpectIdentityValueMatchesState("altertable_catalog.test", tfjsonpath.New("id")),
				},
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// testAccBucketConfig renders the bucket a bucket-backed connection config refers to, if any.
func testAccBucketConfig(connectionConfig string) string {
	if !strings.Contains(connectionConfig, "altertable_bucket.test.id") {
		return ""
	}
	return `
resource "altertable_bucket" "test" {
  environment_id    = altertable_environment.test.id
  name              = "terraform-acceptance-test-connection-bucket"
  access_key_id     = "EXAMPLE"
  secret_access_key = "EXAMPLEKEY"
  region            = "us-east-1"
}
`
}

func TestAccBucketResource_basic(t *testing.T) {
	// Access keys are intentionally fake: the backend persists them without testing
	// connectivity, so create succeeds. They are write-only (never returned by the
	// API), hence ImportStateVerifyIgnore below.
	configFmt := testAccEnvironmentConfig("test", "Terraform Acceptance Test") + `
resource "altertable_bucket" "test" {
  environment_id    = altertable_environment.test.id
  name              = "%s"
  access_key_id     = "EXAMPLE"
  secret_access_key = "EXAMPLEKEY"
  region            = "%s"
}`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: checkDestroyed("altertable_bucket", func(a map[string]string) error {
			_, err := testAccClient().GetBucket(context.Background(), a["environment_id"], a["id"])
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(configFmt, "terraform-acceptance-test-bucket", "us-east-1"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("altertable_bucket.test", "id"),
					resource.TestCheckResourceAttrSet("altertable_bucket.test", "slug"),
					resource.TestCheckResourceAttrPair("altertable_bucket.test", "environment_id", "altertable_environment.test", "id"),
					resource.TestCheckResourceAttr("altertable_bucket.test", "name", "terraform-acceptance-test-bucket"),
					resource.TestCheckResourceAttr("altertable_bucket.test", "region", "us-east-1"),
					resource.TestCheckResourceAttr("altertable_bucket.test", "storage_provider", "s3"),
					resource.TestCheckResourceAttr("altertable_bucket.test", "built_in", "false"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentityValueMatchesState("altertable_bucket.test", tfjsonpath.New("environment_id")),
					statecheck.ExpectIdentityValueMatchesState("altertable_bucket.test", tfjsonpath.New("id")),
				},
			},
			{
				// Renaming and changing the region are in-place updates, not replacements.
				Config: fmt.Sprintf(configFmt, "terraform-acceptance-test-bucket-renamed", "eu-west-1"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("altertable_bucket.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("altertable_bucket.test", "name", "terraform-acceptance-test-bucket-renamed"),
					resource.TestCheckResourceAttr("altertable_bucket.test", "region", "eu-west-1"),
				),
			},
			{
				// Back-compat import via the "environment_id:id" colon string.
				ResourceName:            "altertable_bucket.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"access_key_id", "secret_access_key"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					a := s.RootModule().Resources["altertable_bucket.test"].Primary.Attributes
					return a["environment_id"] + ":" + a["id"], nil
				},
			},
			{
				// Import via the typed identity block (Terraform 1.12+). The imported state
				// lacks the write-only access keys, so the follow-up plan re-sends them as an
				// in-place update — a no-op plan is impossible for this resource.
				ResourceName:       "altertable_bucket.test",
				ImportState:        true,
				ImportStateKind:    resource.ImportBlockWithResourceIdentity,
				ExpectNonEmptyPlan: true,
				ImportPlanChecks: resource.ImportPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("altertable_bucket.test", plancheck.ResourceActionUpdate),
					},
				},
			},
		},
	})
}

func TestAccBucketResource_roleArn(t *testing.T) {
	// The role ARN is fake: the backend only checks its format on save and assumes the
	// role lazily, so create succeeds without a real AWS role.
	const roleARN = "arn:aws:iam::123456789012:role/terraform-acceptance-test"
	envConfig := testAccEnvironmentConfig("test", "Terraform Acceptance Test Bucket Role")
	roleConfig := envConfig + fmt.Sprintf(`
resource "altertable_bucket" "test" {
  environment_id = altertable_environment.test.id
  name           = "terraform-acceptance-test-bucket-role"
  region         = "us-east-1"
  role_arn       = %q
}`, roleARN)
	keysConfig := envConfig + `
resource "altertable_bucket" "test" {
  environment_id    = altertable_environment.test.id
  name              = "terraform-acceptance-test-bucket-role"
  region            = "us-east-1"
  access_key_id     = "EXAMPLE"
  secret_access_key = "EXAMPLEKEY"
}`
	expectUpdate := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction("altertable_bucket.test", plancheck.ResourceActionUpdate),
		},
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: checkDestroyed("altertable_bucket", func(a map[string]string) error {
			_, err := testAccClient().GetBucket(context.Background(), a["environment_id"], a["id"])
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: roleConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("altertable_bucket.test", "id"),
					resource.TestCheckResourceAttr("altertable_bucket.test", "role_arn", roleARN),
					resource.TestCheckResourceAttr("altertable_bucket.test", "storage_provider", "s3"),
					resource.TestCheckNoResourceAttr("altertable_bucket.test", "access_key_id"),
				),
			},
			{
				// Switching to access keys is in place: the API clears the role.
				Config:           keysConfig,
				ConfigPlanChecks: expectUpdate,
				Check:            resource.TestCheckNoResourceAttr("altertable_bucket.test", "role_arn"),
			},
			{
				// Switching back to the role is in place too: the API clears the keys.
				Config:           roleConfig,
				ConfigPlanChecks: expectUpdate,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("altertable_bucket.test", "role_arn", roleARN),
					resource.TestCheckNoResourceAttr("altertable_bucket.test", "access_key_id"),
				),
			},
			{
				ResourceName:      "altertable_bucket.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					a := s.RootModule().Resources["altertable_bucket.test"].Primary.Attributes
					return a["environment_id"] + ":" + a["id"], nil
				},
			},
		},
	})
}

func TestAccServiceAccountResource_basic(t *testing.T) {
	const config = `resource "altertable_service_account" "test" {
  label = "Terraform Acceptance Test Service Account"
}`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: checkDestroyed("altertable_service_account", func(a map[string]string) error {
			_, err := testAccClient().GetServiceAccount(context.Background(), a["id"])
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("altertable_service_account.test", "id"),
					resource.TestCheckResourceAttr("altertable_service_account.test", "label", "Terraform Acceptance Test Service Account"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentityValueMatchesState("altertable_service_account.test", tfjsonpath.New("id")),
				},
			},
			{
				ResourceName:    "altertable_service_account.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

func TestAccUserResource_basic(t *testing.T) {
	const config = `resource "altertable_user" "test" {
  email = "terraform-acceptance-test@example.com"
}`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: checkDestroyed("altertable_user", func(a map[string]string) error {
			_, err := testAccClient().GetUser(context.Background(), a["id"])
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("altertable_user.test", "id"),
					resource.TestCheckResourceAttr("altertable_user.test", "email", "terraform-acceptance-test@example.com"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentityValueMatchesState("altertable_user.test", tfjsonpath.New("id")),
				},
			},
			{
				// Import via the typed identity block (Terraform 1.12+). The iac_id is the stable
				// identity, so it round-trips whether the user is still pending or already a member.
				ResourceName:    "altertable_user.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

func TestAccRoleSetResource_basic(t *testing.T) {
	const withRoleSet = `resource "altertable_service_account" "test" {
  label = "Terraform Acceptance Test Service Account"
}

data "altertable_whoami" "current" {}

resource "altertable_role_set" "test" {
  service_account_id = altertable_service_account.test.id

  roles = [
    { role = "organization:member", resource_id = data.altertable_whoami.current.organization_id },
  ]
}`

	// Auto-destroy exercises role_set.Delete: it resets the principal's grants to the baseline
	// organization:member, then the service account is destroyed — no orphaned assignments.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: checkDestroyed("altertable_service_account", func(a map[string]string) error {
			_, err := testAccClient().GetServiceAccount(context.Background(), a["id"])
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: withRoleSet,
				Check:  resource.TestCheckResourceAttrSet("altertable_role_set.test", "id"),
			},
			{
				// String import: the prefix names the principal kind.
				ResourceName:      "altertable_role_set.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["altertable_role_set.test"]
					return "service_account:" + rs.Primary.Attributes["service_account_id"], nil
				},
			},
			{
				// Import via the typed identity block (Terraform 1.12+).
				ResourceName:    "altertable_role_set.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

func TestAccCredentialResource_basic(t *testing.T) {
	config := testAccEnvironmentConfig("test", "Terraform Acceptance Test") + `
resource "altertable_service_account" "test" {
  label = "Terraform Acceptance Test Service Account"

  # Force the environment to be created before this service account. Creating an environment
  # back-fills a default (unrevokable) credential onto every service account that already exists,
  # and that credential blocks the SA's deletion. Ordering the env first — while this SA does not
  # yet exist — avoids it. Without this, env and SA are created concurrently (no dependency edge).
  depends_on = [altertable_environment.test]
}

resource "altertable_credential" "test" {
  principal_type = "service_account"
  principal_id   = altertable_service_account.test.id
  environment_id = altertable_environment.test.id
  label          = "Terraform Acceptance Test Credential"
}`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: checkDestroyed("altertable_credential", func(a map[string]string) error {
			_, err := testAccClient().GetCredential(context.Background(),
				a["principal_type"], a["principal_id"], a["environment_id"], a["id"])
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("altertable_credential.test", "id"),
					resource.TestCheckResourceAttrSet("altertable_credential.test", "password"),
					resource.TestCheckResourceAttr("altertable_credential.test", "label", "Terraform Acceptance Test Credential"),
					resource.TestCheckResourceAttr("altertable_credential.test", "principal_type", "service_account"),
					resource.TestCheckResourceAttrPair("altertable_credential.test", "principal_id", "altertable_service_account.test", "id"),
					resource.TestCheckResourceAttrPair("altertable_credential.test", "environment_id", "altertable_environment.test", "id"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentityValueMatchesState("altertable_credential.test", tfjsonpath.New("principal_type")),
					statecheck.ExpectIdentityValueMatchesState("altertable_credential.test", tfjsonpath.New("principal_id")),
					statecheck.ExpectIdentityValueMatchesState("altertable_credential.test", tfjsonpath.New("environment_id")),
					statecheck.ExpectIdentityValueMatchesState("altertable_credential.test", tfjsonpath.New("id")),
				},
			},
			{
				ResourceName:            "altertable_credential.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					a := s.RootModule().Resources["altertable_credential.test"].Primary.Attributes
					return a["principal_type"] + ":" + a["principal_id"] + ":" + a["environment_id"] + ":" + a["id"], nil
				},
			},
			{
				ResourceName:    "altertable_credential.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

func TestAccWhoamiDataSource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `data "altertable_whoami" "current" {}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("data.altertable_whoami.current", "organization_id"),
				resource.TestCheckResourceAttrSet("data.altertable_whoami.current", "principal_id"),
				resource.TestCheckResourceAttrSet("data.altertable_whoami.current", "principal_type"),
			),
		}},
	})
}

func TestAccEnvironmentDataSource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: testAccEnvironmentConfig("seed", "Terraform Acceptance Test Environment Data Source") + `
data "altertable_environment" "test" {
  slug = altertable_environment.seed.slug
}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPair(
					"data.altertable_environment.test", "id",
					"altertable_environment.seed", "id"),
				resource.TestCheckResourceAttrPair(
					"data.altertable_environment.test", "storage_provider",
					"altertable_environment.seed", "storage_provider"),
				resource.TestCheckResourceAttrPair(
					"data.altertable_environment.test", "storage_region",
					"altertable_environment.seed", "storage_region"),
				resource.TestCheckResourceAttrPair(
					"data.altertable_environment.test", "ai_provider",
					"altertable_environment.seed", "ai_provider"),
			),
		}},
	})
}

func TestAccBucketDataSource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: testAccEnvironmentConfig("seed", "Terraform Acceptance Test Bucket Data Source") + `
resource "altertable_bucket" "seed" {
  environment_id    = altertable_environment.seed.id
  name              = "terraform-acceptance-test-bucket-ds"
  access_key_id     = "EXAMPLE"
  secret_access_key = "EXAMPLEKEY"
}

data "altertable_bucket" "by_id" {
  environment_id = altertable_environment.seed.id
  id             = altertable_bucket.seed.id
}

data "altertable_bucket" "by_slug" {
  environment_id = altertable_environment.seed.id
  slug           = altertable_bucket.seed.slug
}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPair(
					"data.altertable_bucket.by_id", "slug",
					"altertable_bucket.seed", "slug"),
				resource.TestCheckResourceAttrPair(
					"data.altertable_bucket.by_slug", "id",
					"altertable_bucket.seed", "id"),
				resource.TestCheckResourceAttr("data.altertable_bucket.by_slug", "name", "terraform-acceptance-test-bucket-ds"),
				resource.TestCheckResourceAttr("data.altertable_bucket.by_slug", "storage_provider", "s3"),
				resource.TestCheckNoResourceAttr("data.altertable_bucket.by_slug", "role_arn"),
			),
		}},
	})
}

func TestAccServiceAccountDataSource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `resource "altertable_service_account" "seed" {
  label = "Terraform Acceptance Test Service Account Data Source"
}

data "altertable_service_account" "test" {
  id = altertable_service_account.seed.id
}`,
			Check: resource.TestCheckResourceAttrSet("data.altertable_service_account.test", "label"),
		}},
	})
}

func taskCheckDestroy() resource.TestCheckFunc {
	return checkDestroyed("altertable_task", func(a map[string]string) error {
		_, err := testAccClient().GetTask(context.Background(), a["environment_id"], a["id"])
		return err
	})
}

func TestAccTaskResource_askAI(t *testing.T) {
	configFmt := testAccEnvironmentConfig("test", "Terraform Acceptance Test") + `
data "altertable_whoami" "current" {}

resource "altertable_task" "test" {
  environment_id = altertable_environment.test.id
  title          = "%s"
  schedules      = [%s]
  run_as = {
    mode = "specific_permissions"
    roles = [
      { role = "organization:member", resource_id = data.altertable_whoami.current.organization_id },
      { role = "environment:reader", resource_id = altertable_environment.test.id },
    ]
  }
  ask_ai         = { instructions = "Summarize yesterday's signups." }
}

data "altertable_task" "test" {
  environment_id = altertable_environment.test.id
  slug           = altertable_task.test.slug
}`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             taskCheckDestroy(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(configFmt, "Terraform Acceptance Test Task", `"0 6 * * *"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("altertable_task.test", "id"),
					resource.TestCheckResourceAttrSet("altertable_task.test", "slug"),
					resource.TestCheckResourceAttr("altertable_task.test", "active", "true"),
					resource.TestCheckResourceAttr("altertable_task.test", "schedules.#", "1"),
					resource.TestCheckResourceAttr("altertable_task.test", "run_as.mode", "specific_permissions"),
					resource.TestCheckResourceAttrSet("altertable_task.test", "run_as.service_account_id"),
					resource.TestCheckResourceAttr("data.altertable_task.test", "type", "ask_ai"),
					resource.TestCheckResourceAttr("data.altertable_task.test", "ask_ai.instructions", "Summarize yesterday's signups."),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentityValueMatchesState("altertable_task.test", tfjsonpath.New("environment_id")),
					statecheck.ExpectIdentityValueMatchesState("altertable_task.test", tfjsonpath.New("id")),
				},
			},
			{
				Config: fmt.Sprintf(configFmt, "Terraform Acceptance Test Task renamed", `"0 6 * * *", "0 18 * * *"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("altertable_task.test", plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("altertable_task.test", "title", "Terraform Acceptance Test Task renamed"),
					resource.TestCheckResourceAttr("altertable_task.test", "schedules.#", "2"),
				),
			},
			{
				ResourceName:      "altertable_task.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					a := s.RootModule().Resources["altertable_task.test"].Primary.Attributes
					return a["environment_id"] + ":" + a["id"], nil
				},
			},
			{
				ResourceName:    "altertable_task.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

func TestAccTaskResource_sandboxedScriptSecrets(t *testing.T) {
	configFmt := testAccEnvironmentConfig("test", "Terraform Acceptance Test") + `
data "altertable_whoami" "current" {}

resource "altertable_task" "test" {
  environment_id = altertable_environment.test.id
  title          = "Terraform Acceptance Test Script"
  run_as = {
    mode = "specific_permissions"
    roles = [
      { role = "organization:member", resource_id = data.altertable_whoami.current.organization_id },
      { role = "environment:reader", resource_id = altertable_environment.test.id },
    ]
  }
  sandboxed_script = {
    repository              = { provider = "github", repo_full_name = "acme/pipelines", git_ref = "main" }
    script_runtime          = "bash"
    script                  = "./sync.sh"
  }
  secrets_wo         = %s
  secrets_wo_version = %d
}`
	secretNames := func(names ...string) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{resource.TestCheckResourceAttr("altertable_task.test", "secret_names.#", fmt.Sprint(len(names)))}
		for _, name := range names {
			checks = append(checks, resource.TestCheckTypeSetElemAttr("altertable_task.test", "secret_names.*", name))
		}
		return resource.ComposeAggregateTestCheckFunc(checks...)
	}
	expectUpdate := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("altertable_task.test", plancheck.ResourceActionUpdate)},
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             taskCheckDestroy(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(configFmt, `{ SECRET_A = "a1" }`, 1),
				Check: resource.ComposeAggregateTestCheckFunc(
					secretNames("SECRET_A"),
					resource.TestCheckNoResourceAttr("altertable_task.test", "secrets_wo"),
				),
			},
			{
				// A changed value alone is not sent: nothing to plan until the version is bumped.
				Config:   fmt.Sprintf(configFmt, `{ SECRET_A = "a2" }`, 1),
				PlanOnly: true,
			},
			{
				Config:           fmt.Sprintf(configFmt, `{ SECRET_A = "a2", SECRET_B = "b1" }`, 1),
				ConfigPlanChecks: expectUpdate,
				Check:            secretNames("SECRET_A", "SECRET_B"),
			},
			{
				Config:           fmt.Sprintf(configFmt, `{ SECRET_A = "a3", SECRET_B = "b1" }`, 2),
				ConfigPlanChecks: expectUpdate,
				Check:            secretNames("SECRET_A", "SECRET_B"),
			},
			{
				Config:           fmt.Sprintf(configFmt, `{ SECRET_B = "b1" }`, 2),
				ConfigPlanChecks: expectUpdate,
				Check:            secretNames("SECRET_B"),
			},
			{
				ResourceName:            "altertable_task.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secrets_wo_version"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					a := s.RootModule().Resources["altertable_task.test"].Primary.Attributes
					return a["environment_id"] + ":" + a["id"], nil
				},
			},
		},
	})
}
