package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

const testAccSecretTag = "tf_provider_acc_secret"

// Checks that Cortex accepts a secret with an empty value, which cortex_secret creates and cortex_secret_value sets
// on destroy.
func TestAccSecretResource(t *testing.T) {
	tag := testAccSecretTag

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSecretResourceConfig("Terraform Acceptance Secret", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cortex_secret.test", "tag", tag),
					resource.TestCheckResourceAttr("cortex_secret.test", "name", "Terraform Acceptance Secret"),
					resource.TestCheckResourceAttrSet("cortex_secret.test", "id"),
				),
			},
			{
				ResourceName:      "cortex_secret.test",
				ImportState:       true,
				ImportStateId:     tag,
				ImportStateVerify: true,
			},
			{
				Config: testAccSecretResourceConfig("Terraform Acceptance Secret", `
resource "cortex_secret_value" "test" {
  secret_id        = cortex_secret.test.id
  value_wo         = "first-value"
  value_wo_version = 1
}
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("cortex_secret_value.test", "id", "cortex_secret.test", "id"),
					resource.TestCheckNoResourceAttr("cortex_secret_value.test", "value_wo"),
				),
			},
			{
				Config: testAccSecretResourceConfig("Terraform Acceptance Secret Renamed", `
resource "cortex_secret_value" "test" {
  secret_id        = cortex_secret.test.id
  value_wo         = "second-value"
  value_wo_version = 2
}
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cortex_secret.test", "name", "Terraform Acceptance Secret Renamed"),
					resource.TestCheckResourceAttr("cortex_secret_value.test", "value_wo_version", "2"),
				),
			},
			// Destroying the value sets an empty value.
			{
				Config: testAccSecretResourceConfig("Terraform Acceptance Secret Renamed", ""),
			},
		},
	})
}

func testAccSecretResourceConfig(name, extra string) string {
	return fmt.Sprintf(`
resource "cortex_secret" "test" {
  tag  = %q
  name = %q
}
%s`, testAccSecretTag, name, extra)
}
