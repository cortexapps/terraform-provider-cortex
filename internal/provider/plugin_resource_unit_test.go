package provider_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/cortexapps/terraform-provider-cortex/internal/cortex"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	pluginBlobV1Sha256 = "7cb4d775425584ab6046f908ad2cf49c7a2fe54d1b8a337f094d885a278b5c05"
	pluginBlobV2Sha256 = "641035447f18af40db250daebd7a1609248dfdcca363e7d158f920bb93b348d4"
)

// fakePluginApi stores plugins like the backend does. Like the real API, it returns the blob only when it is asked for
// with includeBlob=true. It also fills in a CQL version that the request left out, as Cortex may do.
type fakePluginApi struct {
	mu      sync.Mutex
	plugins map[string]cortex.Plugin
	clock   int
	// sent is the contexts of the last create or update request, before the fake changes them.
	sent []cortex.PluginContext
}

func newFakePluginApi(t *testing.T) (*fakePluginApi, string) {
	f := &fakePluginApi{plugins: map[string]cortex.Plugin{}}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	return f, server.URL
}

func (f *fakePluginApi) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	tag, ok := strings.CutPrefix(r.URL.Path, "/api/v1/plugins/")
	if !ok {
		fakeCatalogFail(w, http.StatusInternalServerError, "unexpected request "+r.Method+" "+r.URL.Path)
		return
	}

	switch {
	case r.Method == http.MethodPost && tag == "":
		var body cortex.CreatePluginRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			fakeCatalogFail(w, http.StatusBadRequest, "bad body")
			return
		}
		if _, exists := f.plugins[body.Tag]; exists {
			fakeCatalogFail(w, http.StatusConflict, "plugin exists")
			return
		}
		f.store(cortex.Plugin{
			Tag: body.Tag, Name: body.Name, Description: body.Description, Blob: body.Blob, Contexts: body.Contexts,
			IsDraft: body.IsDraft, MinimumRoleRequired: body.MinimumRoleRequired, IconTag: body.IconTag,
			ProxyTag: body.ProxyTag, Version: body.Version,
		})
		writePlugin(w, f.plugins[body.Tag], false)
	case r.Method == http.MethodPut:
		if _, exists := f.plugins[tag]; !exists {
			fakeCatalogFail(w, http.StatusNotFound, "plugin not found")
			return
		}
		var body cortex.UpdatePluginRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			fakeCatalogFail(w, http.StatusBadRequest, "bad body")
			return
		}
		f.store(cortex.Plugin{
			Tag: tag, Name: body.Name, Description: deref(body.Description), Blob: body.Blob, Contexts: body.Contexts,
			IsDraft: body.IsDraft, MinimumRoleRequired: body.MinimumRoleRequired, IconTag: deref(body.IconTag),
			ProxyTag: deref(body.ProxyTag), Version: deref(body.Version),
		})
		writePlugin(w, f.plugins[tag], false)
	case r.Method == http.MethodGet:
		plugin, exists := f.plugins[tag]
		if !exists {
			fakeCatalogFail(w, http.StatusNotFound, "plugin not found")
			return
		}
		writePlugin(w, plugin, r.URL.Query().Get("includeBlob") == "true")
	case r.Method == http.MethodDelete:
		if _, exists := f.plugins[tag]; !exists {
			fakeCatalogFail(w, http.StatusNotFound, "plugin not found")
			return
		}
		delete(f.plugins, tag)
		w.WriteHeader(http.StatusNoContent)
	default:
		fakeCatalogFail(w, http.StatusInternalServerError, "unexpected request "+r.Method+" "+r.URL.Path)
	}
}

func (f *fakePluginApi) store(plugin cortex.Plugin) {
	sent, _ := json.Marshal(plugin.Contexts)
	_ = json.Unmarshal(sent, &f.sent)
	for i, c := range plugin.Contexts {
		defaultCqlVersion(c.EntityFilter)
		if c.EntityFilter != nil {
			defaultCqlVersion(c.EntityFilter.CqlFilter)
		}
		plugin.Contexts[i].EntityFilter = compoundFromCqlFilter(c.EntityFilter)
	}
	f.clock++
	plugin.LastUpdated = fmt.Sprintf("2026-12-07T10:00:%02dZ", f.clock)
	f.plugins[plugin.Tag] = plugin
}

// compoundFromCqlFilter changes a CQL_FILTER for one entity type into a COMPOUND_FILTER, as Cortex does.
func compoundFromCqlFilter(filter *cortex.PluginEntityFilter) *cortex.PluginEntityFilter {
	entityTypes := map[string]string{"Service": "service", "Domain": "domain", "Team": "team"}
	if filter == nil || filter.Type != "CQL_FILTER" || entityTypes[filter.Category] == "" {
		return filter
	}
	return &cortex.PluginEntityFilter{
		Type:       "COMPOUND_FILTER",
		TypeFilter: &cortex.PluginTypeFilter{Include: true, Types: []string{entityTypes[filter.Category]}, Providers: []string{}},
		CqlFilter:  &cortex.PluginEntityFilter{Type: "CQL_FILTER", Category: "Generic", Query: filter.Query, CqlVersion: filter.CqlVersion},
	}
}

func defaultCqlVersion(filter *cortex.PluginEntityFilter) {
	if filter != nil && filter.Type == "CQL_FILTER" && filter.CqlVersion == "" {
		filter.CqlVersion = "2.0"
	}
}

func (f *fakePluginApi) setBlob(tag, blob string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	plugin := f.plugins[tag]
	plugin.Blob = blob
	f.plugins[tag] = plugin
}

func (f *fakePluginApi) remove(tag string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.plugins, tag)
}

func (f *fakePluginApi) get(tag string) (cortex.Plugin, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	plugin, ok := f.plugins[tag]
	return plugin, ok
}

func writePlugin(w http.ResponseWriter, plugin cortex.Plugin, includeBlob bool) {
	if !includeBlob {
		plugin.Blob = ""
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(plugin)
}

func pluginUnitConfig(url, body string) string {
	return catalogUnitConfig(url, body)
}

const pluginGlobalConfig = `
resource "cortex_plugin" "test" {
  tag                   = "my-plugin"
  name                  = "My Plugin"
  blob                  = "<html><body>v1</body></html>"
  minimum_role_required = "VIEWER"

  contexts = [
    { type = "GLOBAL" }
  ]
}
`

const pluginEntityConfig = `
resource "cortex_plugin" "test" {
  tag                   = "my-plugin"
  name                  = "My Plugin"
  description           = "Shows on services."
  blob                  = "<html><body>v2</body></html>"
  minimum_role_required = "USER"
  is_draft              = true
  version               = "1.0.0"

  contexts = [
    {
      type = "ENTITY"
      entity_filter = {
        type     = "CQL_FILTER"
        category = "Service"
        query    = "tag = \"x\""
      }
    },
    {
      type = "ENTITY"
      entity_filter = {
        type = "COMPOUND_FILTER"
        cql_filter = {
          category    = "Resource"
          query       = "tag = \"y\""
          cql_version = "1.0"
        }
        entity_group_filter = {
          entity_groups = ["platform"]
        }
        type_filter = {
          include   = true
          types     = ["s3-bucket"]
          providers = ["AWS"]
        }
      }
    }
  ]
}
`

func checkFakePlugin(f *fakePluginApi, check func(cortex.Plugin) error) resource.TestCheckFunc {
	return func(*terraform.State) error {
		plugin, ok := f.get("my-plugin")
		if !ok {
			return fmt.Errorf("plugin my-plugin does not exist in the fake API")
		}
		return check(plugin)
	}
}

func TestPluginResource_Lifecycle(t *testing.T) {
	fake, url := newFakePluginApi(t)
	name := "cortex_plugin.test"

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create a GLOBAL plugin. The create response has no blob, so state keeps the configured one.
			// The plan already has the blob's hash.
			{
				Config: pluginUnitConfig(url, pluginGlobalConfig),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(name, tfjsonpath.New("blob_sha256"), knownvalue.StringExact(pluginBlobV1Sha256)),
						plancheck.ExpectSensitiveValue(name, tfjsonpath.New("blob")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", "my-plugin"),
					resource.TestCheckResourceAttr(name, "blob", "<html><body>v1</body></html>"),
					resource.TestCheckResourceAttr(name, "blob_sha256", pluginBlobV1Sha256),
					resource.TestCheckResourceAttr(name, "is_draft", "false"),
					resource.TestCheckResourceAttr(name, "contexts.#", "1"),
					resource.TestCheckResourceAttr(name, "contexts.0.type", "GLOBAL"),
					resource.TestCheckNoResourceAttr(name, "contexts.0.entity_filter"),
					resource.TestCheckNoResourceAttr(name, "description"),
					resource.TestCheckResourceAttrSet(name, "last_updated"),
				),
			},
			// Switch to ENTITY contexts with filters. The API fills in the CQL version that the first filter leaves
			// out; it stays null in state, so the plan after the apply is empty.
			{
				Config: pluginUnitConfig(url, pluginEntityConfig),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(name, tfjsonpath.New("blob_sha256"), knownvalue.StringExact(pluginBlobV2Sha256)),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "blob", "<html><body>v2</body></html>"),
					resource.TestCheckResourceAttr(name, "blob_sha256", pluginBlobV2Sha256),
					resource.TestCheckResourceAttr(name, "is_draft", "true"),
					resource.TestCheckResourceAttr(name, "contexts.#", "2"),
					resource.TestCheckResourceAttr(name, "contexts.0.entity_filter.type", "CQL_FILTER"),
					resource.TestCheckNoResourceAttr(name, "contexts.0.entity_filter.cql_version"),
					resource.TestCheckResourceAttr(name, "contexts.1.entity_filter.cql_filter.cql_version", "1.0"),
					resource.TestCheckResourceAttr(name, "contexts.1.entity_filter.type_filter.providers.0", "AWS"),
					resource.TestCheckNoResourceAttr(name, "contexts.1.entity_filter.entity_group_filter.excluded_entity_groups"),
					func(*terraform.State) error {
						fake.mu.Lock()
						defer fake.mu.Unlock()
						if fake.sent[1].EntityFilter.CqlFilter.Type != "CQL_FILTER" {
							return fmt.Errorf("cql_filter was sent without its type: %+v", fake.sent[1].EntityFilter.CqlFilter)
						}
						if fake.sent[0].EntityFilter.TypeFilter != nil || fake.sent[0].EntityFilter.EntityGroupFilter != nil {
							return fmt.Errorf("CQL_FILTER was sent with group or type filters: %+v", fake.sent[0].EntityFilter)
						}
						return nil
					},
				),
			},
			// Import reads the blob with includeBlob=true. Without a configuration to compare with, it takes the CQL
			// version that the API filled in.
			{
				ResourceName:            name,
				ImportState:             true,
				ImportStateId:           "my-plugin",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"contexts.0.entity_filter.cql_version"},
			},
			// A blob changed outside Terraform shows up in the plan, through its hash.
			{
				PreConfig: func() { fake.setBlob("my-plugin", "<html>changed in Cortex</html>") },
				Config:    pluginUnitConfig(url, pluginEntityConfig),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(name, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(name, tfjsonpath.New("blob_sha256"), knownvalue.StringExact(pluginBlobV2Sha256)),
					},
				},
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			// The apply writes the configured blob back.
			{
				Config: pluginUnitConfig(url, pluginEntityConfig),
				Check: checkFakePlugin(fake, func(p cortex.Plugin) error {
					if p.Blob != "<html><body>v2</body></html>" {
						return fmt.Errorf("blob was not restored, got %q", p.Blob)
					}
					return nil
				}),
			},
			// A plugin deleted outside Terraform is created again.
			{
				PreConfig: func() { fake.remove("my-plugin") },
				Config:    pluginUnitConfig(url, pluginEntityConfig),
				Check: checkFakePlugin(fake, func(p cortex.Plugin) error {
					if p.Name != "My Plugin" {
						return fmt.Errorf("unexpected plugin %+v", p)
					}
					return nil
				}),
			},
			// Removing the optional attributes clears them.
			{
				Config: pluginUnitConfig(url, pluginGlobalConfig),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(name, "description"),
					resource.TestCheckNoResourceAttr(name, "version"),
					resource.TestCheckResourceAttr(name, "is_draft", "false"),
					checkFakePlugin(fake, func(p cortex.Plugin) error {
						if p.Description != "" || p.Version != "" || p.IsDraft {
							return fmt.Errorf("optional attributes were not cleared: %+v", p)
						}
						return nil
					}),
				),
			},
		},
		CheckDestroy: func(*terraform.State) error {
			if _, ok := fake.get("my-plugin"); ok {
				return fmt.Errorf("plugin my-plugin still exists")
			}
			return nil
		},
	})
}

func pluginContextConfig(context string) string {
	return fmt.Sprintf(`
resource "cortex_plugin" "test" {
  tag                   = "my-plugin"
  name                  = "My Plugin"
  blob                  = "<html></html>"
  minimum_role_required = "VIEWER"
  contexts              = [%s]
}
`, context)
}

func TestPluginResource_ValidateConfig(t *testing.T) {
	cases := map[string]struct {
		context string
		error   string
	}{
		"filter on GLOBAL": {
			context: `{ type = "GLOBAL", entity_filter = { type = "SERVICE_FILTER" } }`,
			error:   "only applies to `ENTITY` contexts",
		},
		"CQL without query": {
			context: `{ type = "ENTITY", entity_filter = { type = "CQL_FILTER", category = "Service" } }`,
			error:   "needs `query`",
		},
		"type filter on SERVICE_FILTER": {
			context: `{ type = "ENTITY", entity_filter = { type = "SERVICE_FILTER", type_filter = { include = true } } }`,
			error:   "`type_filter` does not apply to a `SERVICE_FILTER`",
		},
		"query on COMPOUND_FILTER": {
			context: `{ type = "ENTITY", entity_filter = { type = "COMPOUND_FILTER", query = "x" } }`,
			error:   "`query` does not apply to a `COMPOUND_FILTER`",
		},
		"unknown provider": {
			context: `{ type = "ENTITY", entity_filter = { type = "RESOURCE_FILTER", type_filter = { include = true, providers = ["OCI"] } } }`,
			error:   `got: "OCI"`,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config:      pluginUnitConfig("http://127.0.0.1:1", pluginContextConfig(tc.context)),
						PlanOnly:    true,
						ExpectError: regexp.MustCompile(regexp.QuoteMeta(tc.error)),
					},
				},
			})
		})
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
