package provider

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The organization of ALTERTABLE_API_KEY needs the access_policies feature, and its workers the
// access_policies extension: the API compiles each policy on a worker before saving it.

func testAccAccessPolicyConfig(mask, binding string) string {
	return testAccEnvironmentConfig("test", "Terraform Acceptance Test") + `
resource "altertable_catalog" "test" {
  environment_id = altertable_environment.test.id
  engine         = "altertable"
  name           = "Terraform Acceptance Test Access Policy Catalog"
}

resource "altertable_service_account" "test" {
  label      = "Terraform Acceptance Test Service Account"
  depends_on = [altertable_environment.test]
}

resource "altertable_access_policy" "test" {
  environment_id = altertable_environment.test.id
  name           = "Terraform Acceptance Test Policy"
` + mask + `
}

resource "altertable_access_policy_binding" "test" {
  environment_id   = altertable_environment.test.id
  access_policy_id = altertable_access_policy.test.id
` + binding + `
}
`
}

const testAccPIIMask = `
  mask {
    target = { tags = ["pii"] }
    replacement = {
      by_type = { VARCHAR = { sql = "'***'" } }
      default = { sql = "NULL" }
    }
  }`

const testAccEmailMask = `
  catalog_id  = altertable_catalog.test.id
  description = "Masks emails"
  enabled     = false

  mask {
    target = { columns = ["email"] }
    replacement = {
      by_type = {
        VARCHAR = { sql = "left(val, 2) || '***'" }
        JSON    = { sql = "'\"***\"'" }
      }
    }
  }

  visibility_allowlist {
    target = { table_patterns = ["main.*"] }
  }

  visibility_allowlist {
    target          = { table_patterns = ["reporting.*"] }
    authorize_views = true
  }`

func envScopedImportID(resourceName, idAttribute string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("%s not found in state", resourceName)
		}
		return rs.Primary.Attributes["environment_id"] + ":" + rs.Primary.Attributes[idAttribute], nil
	}
}

func TestAccAccessPolicyResource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: checkDestroyed("altertable_access_policy", func(a map[string]string) error {
			_, err := testAccClient().GetAccessPolicy(context.Background(), a["environment_id"], a["id"])
			return err
		}),
		Steps: []resource.TestStep{
			{
				Config: testAccAccessPolicyConfig(testAccPIIMask, `
  applies_to_everyone = true
  except              = [{ service_account_id = altertable_service_account.test.id }]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("altertable_access_policy.test", "slug"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "enabled", "true"),
					resource.TestCheckNoResourceAttr("altertable_access_policy.test", "catalog_id"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "visibility_allowlist.#", "0"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "mask.0.target.tags.0", "pii"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "mask.0.replacement.default.sql", "NULL"),
					resource.TestCheckResourceAttrPair("altertable_access_policy_binding.test", "id", "altertable_access_policy.test", "id"),
					resource.TestCheckResourceAttr("altertable_access_policy_binding.test", "except.#", "1"),
				),
			},
			{
				Config: testAccAccessPolicyConfig(testAccEmailMask, `
  applies_to_everyone = false
  subjects            = [{ service_account_id = altertable_service_account.test.id }]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("altertable_access_policy.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("altertable_access_policy.test", "catalog_id", "altertable_catalog.test", "id"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "enabled", "false"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "description", "Masks emails"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "mask.0.target.columns.0", "email"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "mask.0.replacement.by_type.%", "2"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "visibility_allowlist.#", "2"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "visibility_allowlist.0.target.table_patterns.0", "main.*"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "visibility_allowlist.0.authorize_views", "false"),
					resource.TestCheckResourceAttr("altertable_access_policy.test", "visibility_allowlist.1.authorize_views", "true"),
					resource.TestCheckResourceAttr("altertable_access_policy_binding.test", "applies_to_everyone", "false"),
					resource.TestCheckNoResourceAttr("altertable_access_policy_binding.test", "except"),
					resource.TestCheckResourceAttr("altertable_access_policy_binding.test", "subjects.#", "1"),
				),
			},
			{
				ResourceName:      "altertable_access_policy.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: envScopedImportID("altertable_access_policy.test", "id"),
			},
			{
				ResourceName:      "altertable_access_policy_binding.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: envScopedImportID("altertable_access_policy_binding.test", "access_policy_id"),
			},
			{
				ResourceName:    "altertable_access_policy_binding.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}
