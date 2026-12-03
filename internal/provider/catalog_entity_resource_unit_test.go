package provider_test

import (
	"fmt"
	"reflect"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func catalogEntityWithStaticAnalysis(url, staticAnalysis string) string {
	return catalogUnitConfig(url, `
resource "cortex_catalog_entity" "test" {
  name = "Unit Test Entity"
  tag  = "unit-test-entity"

  static_analysis = `+staticAnalysis+`
}`)
}

// The provider omits an empty static analysis block on write, so these blocks are absent on read.
func TestUnitCatalogEntity_EmptyStaticAnalysis(t *testing.T) {
	for name, staticAnalysis := range map[string]string{
		"no integrations": `{}`,
		"empty mend":      `{ mend = {} }`,
		"empty mend ids":  `{ mend = { application_ids = [], project_ids = [] } }`,
	} {
		t.Run(name, func(t *testing.T) {
			fake, url := newFakeCatalogApi(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config: catalogEntityWithStaticAnalysis(url, staticAnalysis),
						Check:  checkStoredInfoAbsent(fake, "unit-test-entity", "x-cortex-static-analysis"),
					},
				},
			})
		})
	}
}

func TestUnitCatalogEntity_MendWithOneIdList(t *testing.T) {
	_, url := newFakeCatalogApi(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: catalogEntityWithStaticAnalysis(url, `{ mend = { application_ids = ["123"] } }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cortex_catalog_entity.test", "static_analysis.mend.application_ids.0", "123"),
					resource.TestCheckNoResourceAttr("cortex_catalog_entity.test", "static_analysis.mend.project_ids"),
				),
			},
			{
				ResourceName:                         "cortex_catalog_entity.test",
				ImportState:                          true,
				ImportStateId:                        "unit-test-entity",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "tag",
			},
		},
	})
}

func TestUnitCatalogEntity_MendWithBothIdLists(t *testing.T) {
	_, url := newFakeCatalogApi(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: catalogEntityWithStaticAnalysis(url, `{ mend = { application_ids = ["123"], project_ids = ["456"] } }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cortex_catalog_entity.test", "static_analysis.mend.application_ids.0", "123"),
					resource.TestCheckResourceAttr("cortex_catalog_entity.test", "static_analysis.mend.project_ids.0", "456"),
				),
			},
		},
	})
}

func checkStoredInfoAbsent(f *fakeCatalogApi, tag, key string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		descriptor, ok := f.descriptors[tag]
		if !ok {
			return fmt.Errorf("entity %q does not exist", tag)
		}
		info, _ := descriptor["info"].(map[string]any)
		if _, ok := info[key]; ok {
			return fmt.Errorf("entity %q stores %s: %v", tag, key, info[key])
		}
		return nil
	}
}

// checkStoredInfo checks one info key of the stored unit-test-entity descriptor.
func checkStoredInfo(f *fakeCatalogApi, key string, want any) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		descriptor, ok := f.descriptors["unit-test-entity"]
		if !ok {
			return fmt.Errorf("entity %q does not exist", "unit-test-entity")
		}
		info, _ := descriptor["info"].(map[string]any)
		if !reflect.DeepEqual(info[key], want) {
			return fmt.Errorf("entity %q stores %s: %v, want %v", "unit-test-entity", key, info[key], want)
		}
		return nil
	}
}

// Each integration reads as null when the descriptor has none, so a block with one integration imports cleanly.
func TestUnitCatalogEntity_StaticAnalysisWithOneIntegration(t *testing.T) {
	for name, staticAnalysis := range map[string]string{
		"sonar qube only":          `{ sonar_qube = { project = "p" } }`,
		"veracode names only":      `{ veracode = { application_names = ["app"] } }`,
		"veracode sandboxes only":  `{ veracode = { sandboxes = [{ application_name = "app", sandbox_name = "staging" }] } }`,
		"mend with an empty list":  `{ mend = { application_ids = ["1"], project_ids = [] } }`,
		"veracode empty sandboxes": `{ veracode = { application_names = ["app"], sandboxes = [] } }`,
		"veracode empty name":      `{ veracode = { application_names = ["app", ""] } }`,
	} {
		t.Run(name, func(t *testing.T) {
			_, url := newFakeCatalogApi(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{Config: catalogEntityWithStaticAnalysis(url, staticAnalysis)},
					{
						ResourceName:                         "cortex_catalog_entity.test",
						ImportState:                          true,
						ImportStateId:                        "unit-test-entity",
						ImportStateVerify:                    true,
						ImportStateVerifyIdentifierAttribute: "tag",
					},
				},
			})
		})
	}
}

func TestUnitCatalogEntity_UpdateMendToEmptyAndBack(t *testing.T) {
	_, url := newFakeCatalogApi(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: catalogEntityWithStaticAnalysis(url, `{ mend = { application_ids = ["1"], project_ids = ["2"] } }`)},
			{
				Config: catalogEntityWithStaticAnalysis(url, `{ mend = {} }`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("cortex_catalog_entity.test", plancheck.ResourceActionUpdate),
					},
				},
			},
			{
				Config: catalogEntityWithStaticAnalysis(url, `{ mend = { project_ids = ["3"] } }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cortex_catalog_entity.test", "static_analysis.mend.project_ids.0", "3"),
					resource.TestCheckNoResourceAttr("cortex_catalog_entity.test", "static_analysis.mend.application_ids"),
				),
			},
		},
	})
}

// Keeping a configured empty block must not hide a change made outside Terraform.
func TestUnitCatalogEntity_EmptyStaticAnalysisShowsRemoteChange(t *testing.T) {
	fake, url := newFakeCatalogApi(t)
	config := catalogEntityWithStaticAnalysis(url, `{ mend = {} }`)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig: func() {
					fake.setInfo("unit-test-entity", "x-cortex-static-analysis", map[string]any{"mend": map[string]any{"applicationIds": []any{"remote"}}})
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				Check:              resource.TestCheckResourceAttr("cortex_catalog_entity.test", "static_analysis.mend.application_ids.0", "remote"),
			},
		},
	})
}

// ImportStateVerify treats an empty list as absent, so plan after the import to catch an empty list in state.
func TestUnitCatalogEntity_ImportThenPlanIsEmpty(t *testing.T) {
	for name, tc := range map[string]struct{ descriptor, staticAnalysis string }{
		"mend one id list":        {`mend: {applicationIds: ["123"]}`, `{ mend = { application_ids = ["123"] } }`},
		"sonar qube only":         {`sonarqube: {project: p}`, `{ sonar_qube = { project = "p" } }`},
		"veracode names only":     {`veracode: {applicationNames: [app]}`, `{ veracode = { application_names = ["app"] } }`},
		"veracode sandboxes only": {`veracode: {sandboxes: [{applicationName: app, sandboxName: staging}]}`, `{ veracode = { sandboxes = [{ application_name = "app", sandbox_name = "staging" }] } }`},
	} {
		t.Run(name, func(t *testing.T) {
			fake, url := newFakeCatalogApi(t)
			fake.seed(t, `
info:
  title: Unit Test Entity
  x-cortex-tag: unit-test-entity
  x-cortex-type: service
  x-cortex-static-analysis: {`+tc.descriptor+`}
`)
			config := catalogEntityWithStaticAnalysis(url, tc.staticAnalysis)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config:             config,
						ResourceName:       "cortex_catalog_entity.test",
						ImportState:        true,
						ImportStateId:      "unit-test-entity",
						ImportStatePersist: true,
					},
					{Config: config, PlanOnly: true},
				},
			})
		})
	}
}

func minimalCatalogEntity(url string) string {
	return catalogUnitConfig(url, `
resource "cortex_catalog_entity" "test" {
  name = "Unit Test Entity"
  tag  = "unit-test-entity"
}`)
}

func checkStored(f *fakeCatalogApi, tag string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if !f.stored(tag) {
			return fmt.Errorf("fake does not store entity %q", tag)
		}
		return nil
	}
}

func TestUnitCatalogEntity_DeletedOutsideTerraform(t *testing.T) {
	fake, url := newFakeCatalogApi(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: minimalCatalogEntity(url)},
			{
				PreConfig: func() { fake.deleteEntity("unit-test-entity") },
				Config:    minimalCatalogEntity(url),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("cortex_catalog_entity.test", plancheck.ResourceActionCreate),
					},
				},
				Check: checkStored(fake, "unit-test-entity"),
			},
		},
	})
}

// Destroy refreshes first, so an entity deleted outside Terraform leaves state without a delete call.
func TestUnitCatalogEntity_DestroyAfterDeletedOutsideTerraform(t *testing.T) {
	fake, url := newFakeCatalogApi(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: minimalCatalogEntity(url)},
			{
				PreConfig: func() { fake.deleteEntity("unit-test-entity") },
				Config:    minimalCatalogEntity(url),
				Destroy:   true,
				Check: func(*terraform.State) error {
					if n := fake.deleteCount(); n != 0 {
						return fmt.Errorf("destroy sent %d delete requests, want 0", n)
					}
					return nil
				},
			},
		},
	})
}

func TestUnitCatalogEntity_ImportMissingEntity(t *testing.T) {
	_, url := newFakeCatalogApi(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:        minimalCatalogEntity(url),
				ResourceName:  "cortex_catalog_entity.test",
				ImportState:   true,
				ImportStateId: "unit-test-entity",
				ExpectError:   regexp.MustCompile(`Cannot import non-existent remote object`),
			},
		},
	})
}

// Only a 404 means the entity is gone. Any other read error must fail the plan and keep the entity in state.
func TestUnitCatalogEntity_ReadErrorKeepsState(t *testing.T) {
	fake, url := newFakeCatalogApi(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: minimalCatalogEntity(url)},
			{
				PreConfig:   func() { fake.setReadFails(true) },
				Config:      minimalCatalogEntity(url),
				ExpectError: regexp.MustCompile(`Unable to read catalog entity unit-test-entity`),
			},
			{
				PreConfig: func() { fake.setReadFails(false) },
				Config:    minimalCatalogEntity(url),
				PlanOnly:  true,
			},
		},
	})
}

// Update POSTs the whole descriptor, which replaces the stored one, so a Slack channel or link field that the provider
// does not read is deleted when any other attribute changes. ignore_changes keeps the value from state, so it does not
// help unless the read keeps the field.
func TestUnitCatalogEntity_UpdateKeepsSlackChannelAndLinkFields(t *testing.T) {
	fake, url := newFakeCatalogApi(t)
	config := func(name string) string {
		return catalogUnitConfig(url, fmt.Sprintf(`
resource "cortex_catalog_entity" "test" {
  name = %q
  tag  = "unit-test-entity"

  lifecycle {
    ignore_changes = [slack, links]
  }
}`, name))
	}
	slack := map[string]any{"channels": []any{
		map[string]any{"id": "C0123456789", "description": "Team channel", "notificationsEnabled": true},
	}}
	links := []any{
		map[string]any{"name": "Runbook", "type": "runbook", "url": "https://example.com/runbook", "description": "On-call runbook"},
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config("Unit Test Entity")},
			{
				PreConfig: func() {
					fake.setInfo("unit-test-entity", "x-cortex-slack", slack)
					fake.setInfo("unit-test-entity", "x-cortex-link", links)
				},
				Config: config("Renamed Unit Test Entity"),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkStoredInfo(fake, "x-cortex-slack", slack),
					checkStoredInfo(fake, "x-cortex-link", links),
				),
			},
		},
	})
}

func TestUnitCatalogEntity_SlackChannelByIdAndLinkDescription(t *testing.T) {
	fake, url := newFakeCatalogApi(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: catalogUnitConfig(url, `
resource "cortex_catalog_entity" "test" {
  name = "Unit Test Entity"
  tag  = "unit-test-entity"

  links = [
    {
      name        = "Runbook"
      type        = "runbook"
      url         = "https://example.com/runbook"
      description = "On-call runbook"
    }
  ]

  slack = {
    channels = [
      {
        id                    = "C0123456789"
        description           = "Team channel"
        notifications_enabled = true
      }
    ]
  }
}`),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkStoredInfo(fake, "x-cortex-slack", map[string]any{"channels": []any{
						map[string]any{"id": "C0123456789", "description": "Team channel", "notificationsEnabled": true},
					}}),
					checkStoredInfo(fake, "x-cortex-link", []any{
						map[string]any{"name": "Runbook", "type": "runbook", "url": "https://example.com/runbook", "description": "On-call runbook"},
					}),
					resource.TestCheckNoResourceAttr("cortex_catalog_entity.test", "slack.channels.0.name"),
				),
			},
			{
				ResourceName:                         "cortex_catalog_entity.test",
				ImportState:                          true,
				ImportStateId:                        "unit-test-entity",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "tag",
			},
		},
	})
}

// The provider omits an empty string on write, so it would read back as null and fail the apply.
func TestUnitCatalogEntity_InvalidSlackChannelsAndLinks(t *testing.T) {
	for name, tc := range map[string]struct{ attribute, err string }{
		"channel without id or name": {`slack = { channels = [{ description = "Team channel" }] }`, `At least one attribute out of`},
		"empty channel id":           {`slack = { channels = [{ id = "" }] }`, `string length must be at least 1`},
		"empty channel name":         {`slack = { channels = [{ name = "" }] }`, `string length must be at least 1`},
		"empty channel description":  {`slack = { channels = [{ id = "C0123456789", description = "" }] }`, `string length must be at least 1`},
		"empty link description":     {`links = [{ name = "Runbook", type = "runbook", url = "https://example.com/runbook", description = "" }]`, `string length must be at least 1`},
	} {
		t.Run(name, func(t *testing.T) {
			_, url := newFakeCatalogApi(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config: catalogUnitConfig(url, `
resource "cortex_catalog_entity" "test" {
  name = "Unit Test Entity"
  tag  = "unit-test-entity"

  `+tc.attribute+`
}`),
						ExpectError: regexp.MustCompile(tc.err),
					},
				},
			})
		})
	}
}

func TestUnitCatalogEntity_SlackChannelWithoutNotificationsEnabled(t *testing.T) {
	fake, url := newFakeCatalogApi(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: catalogUnitConfig(url, `
resource "cortex_catalog_entity" "test" {
  name = "Unit Test Entity"
  tag  = "unit-test-entity"

  slack = {
    channels = [{ id = "C0123456789" }]
  }
}`),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkStoredInfo(fake, "x-cortex-slack", map[string]any{"channels": []any{map[string]any{"id": "C0123456789"}}}),
					resource.TestCheckResourceAttr("cortex_catalog_entity.test", "slack.channels.0.notifications_enabled", "false"),
				),
			},
		},
	})
}
