package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccPluginResourceGlobal(t *testing.T) {
	tag := "test-plugin-global"
	resourceName := "cortex_plugin." + tag

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccPluginResourceGlobalConfig(tag, "Global Plugin", "<html><body>v1</body></html>"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "tag", tag),
					resource.TestCheckResourceAttr(resourceName, "name", "Global Plugin"),
					resource.TestCheckResourceAttr(resourceName, "blob", "<html><body>v1</body></html>"),
					resource.TestCheckResourceAttr(resourceName, "is_draft", "true"),
					resource.TestCheckResourceAttr(resourceName, "contexts.0.type", "GLOBAL"),
					resource.TestCheckResourceAttrSet(resourceName, "last_updated"),
				),
			},
			// ImportState testing
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Update and Read testing
			{
				Config: testAccPluginResourceGlobalConfig(tag, "Global Plugin Updated", "<html><body>v2</body></html>"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "Global Plugin Updated"),
					resource.TestCheckResourceAttr(resourceName, "blob", "<html><body>v2</body></html>"),
				),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

func testAccPluginResourceGlobalConfig(tag, name, blob string) string {
	return fmt.Sprintf(`
resource "cortex_plugin" %[1]q {
  tag                   = %[1]q
  name                  = %[2]q
  blob                  = %[3]q
  minimum_role_required = "VIEWER"
  is_draft              = true

  contexts = [
    { type = "GLOBAL" }
  ]
}
`, tag, name, blob)
}

func TestAccPluginResourceEntity(t *testing.T) {
	tag := "test-plugin-entity"
	resourceName := "cortex_plugin." + tag

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing with all optional attributes and every kind of filter attribute
			{
				Config: testAccPluginResourceEntityConfig(tag, "A plugin on entity pages."),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "tag", tag),
					resource.TestCheckResourceAttr(resourceName, "description", "A plugin on entity pages."),
					resource.TestCheckResourceAttr(resourceName, "version", "1.0.0"),
					resource.TestCheckResourceAttr(resourceName, "contexts.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "contexts.0.entity_filter.type", "CQL_FILTER"),
					resource.TestCheckResourceAttr(resourceName, "contexts.1.entity_filter.type", "COMPOUND_FILTER"),
					resource.TestCheckResourceAttr(resourceName, "contexts.1.entity_filter.cql_filter.cql_version", "2.0"),
				),
			},
			// ImportState testing
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Verify the plan is clean after the apply (no diff from defaults that Cortex fills in)
			{
				Config:   testAccPluginResourceEntityConfig(tag, "A plugin on entity pages."),
				PlanOnly: true,
			},
			// Update and Read testing
			{
				Config: testAccPluginResourceEntityConfig(tag, "Updated description."),
				Check:  resource.TestCheckResourceAttr(resourceName, "description", "Updated description."),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

func testAccPluginResourceEntityConfig(tag, description string) string {
	return fmt.Sprintf(`
resource "cortex_plugin" %[1]q {
  tag                   = %[1]q
  name                  = "Entity Plugin"
  description           = %[2]q
  blob                  = "<html><body>Entity plugin</body></html>"
  minimum_role_required = "USER"
  is_draft              = true
  version               = "1.0.0"

  contexts = [
    {
      type = "ENTITY"
      entity_filter = {
        type        = "CQL_FILTER"
        category    = "Service"
        query       = "ownership != null"
        cql_version = "2.0"
      }
    },
    {
      type = "ENTITY"
      entity_filter = {
        type = "COMPOUND_FILTER"
        cql_filter = {
          category    = "Resource"
          query       = "ownership != null"
          cql_version = "2.0"
        }
        type_filter = {
          include = true
          types   = ["service"]
        }
      }
    }
  ]
}
`, tag, description)
}
