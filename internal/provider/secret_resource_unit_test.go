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

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

type fakeSecret struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Tag   string `json:"tag"`
	value string
}

// fakeSecretsApi stores secrets like the backend and records each secret value it receives.
type fakeSecretsApi struct {
	mu      sync.Mutex
	secrets map[string]*fakeSecret
	nextId  int
	written []string
}

func newFakeSecretsApi(t *testing.T) (*fakeSecretsApi, string) {
	f := &fakeSecretsApi{secrets: map[string]*fakeSecret{}}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	return f, server.URL
}

func (f *fakeSecretsApi) find(tagOrId string) *fakeSecret {
	for _, s := range f.secrets {
		if s.ID == tagOrId || s.Tag == tagOrId {
			return s
		}
	}
	return nil
}

func (f *fakeSecretsApi) remove(tag string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s := f.find(tag); s != nil {
		delete(f.secrets, s.ID)
	}
}

func (f *fakeSecretsApi) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var body struct {
		Name   *string `json:"name"`
		Secret *string `json:"secret"`
		Tag    *string `json:"tag"`
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			fakeCatalogFail(w, http.StatusBadRequest, "bad body")
			return
		}
		if body.Secret != nil {
			f.written = append(f.written, *body.Secret)
		}
	}

	if r.URL.Path == "/api/v1/secrets" && r.Method == http.MethodPost {
		if body.Name == nil || body.Secret == nil || body.Tag == nil {
			fakeCatalogFail(w, http.StatusBadRequest, "name, secret and tag are required")
			return
		}
		if f.find(*body.Tag) != nil {
			fakeCatalogFail(w, http.StatusConflict, "tag exists")
			return
		}
		f.nextId++
		s := &fakeSecret{ID: fmt.Sprintf("se%016d", f.nextId), Name: *body.Name, Tag: *body.Tag, value: *body.Secret}
		f.secrets[s.ID] = s
		writeFakeSecret(w, s)
		return
	}

	tagOrId, ok := strings.CutPrefix(r.URL.Path, "/api/v1/secrets/")
	if !ok {
		fakeCatalogFail(w, http.StatusInternalServerError, "unexpected request "+r.Method+" "+r.URL.Path)
		return
	}
	s := f.find(tagOrId)
	if s == nil {
		fakeCatalogFail(w, http.StatusNotFound, "secret not found")
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeFakeSecret(w, s)
	case http.MethodPut:
		// Like the real API, a PUT without a name clears the name.
		s.Name = ""
		if body.Name != nil {
			s.Name = *body.Name
		}
		if body.Secret != nil {
			s.value = *body.Secret
		}
		writeFakeSecret(w, s)
	case http.MethodDelete:
		delete(f.secrets, s.ID)
		w.WriteHeader(http.StatusOK)
	default:
		fakeCatalogFail(w, http.StatusInternalServerError, "unexpected request "+r.Method+" "+r.URL.Path)
	}
}

func writeFakeSecret(w http.ResponseWriter, s *fakeSecret) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s)
}

// checkWrittenValues checks every secret value that the fake received so far, in order.
func checkWrittenValues(f *fakeSecretsApi, want ...string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		if strings.Join(f.written, ",") != strings.Join(want, ",") {
			return fmt.Errorf("secret values sent: got %q, want %q", f.written, want)
		}
		return nil
	}
}

// checkStoredValue checks the value that the fake holds for the secret with the tag.
func checkStoredValue(f *fakeSecretsApi, tag, want string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		s := f.find(tag)
		if s == nil {
			return fmt.Errorf("secret %q does not exist", tag)
		}
		if s.value != want {
			return fmt.Errorf("secret %q holds %q, want %q", tag, s.value, want)
		}
		return nil
	}
}

func secretUnitConfig(url, tag, name, valueBlock string) string {
	return catalogUnitConfig(url, fmt.Sprintf(`
resource "cortex_secret" "test" {
  tag  = %q
  name = %q
}
%s`, tag, name, valueBlock))
}

func secretValueBlock(attributes string) string {
	return fmt.Sprintf(`
resource "cortex_secret_value" "test" {
%s
}
`, attributes)
}

func writeOnlyValueBlock(value string, version int) string {
	return secretValueBlock(fmt.Sprintf(`
  secret_id        = cortex_secret.test.id
  value_wo         = %q
  value_wo_version = %d`, value, version))
}

// cortex_secret alone creates a secret with an empty value, and a rename leaves the value alone.
func TestSecretResource_WithoutValue(t *testing.T) {
	f, url := newFakeSecretsApi(t)
	name := "cortex_secret.test"

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: secretUnitConfig(url, "my_secret", "My Secret", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "tag", "my_secret"),
					resource.TestCheckResourceAttr(name, "name", "My Secret"),
					resource.TestCheckResourceAttr(name, "id", "se0000000000000001"),
					checkWrittenValues(f, ""),
				),
			},
			{
				Config: secretUnitConfig(url, "my_secret", "Renamed", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "name", "Renamed"),
					checkWrittenValues(f, ""),
				),
			},
			// The import accepts the ID as well as the tag.
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateId:     "se0000000000000001",
				ImportStateVerify: true,
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateId:     "my_secret",
				ImportStateVerify: true,
			},
		},
	})
}

// value_wo reaches Cortex on create and on a version change, never the state. A change of value_wo alone and a rename
// of the secret do not send it again, and destroying cortex_secret_value empties the secret but keeps it.
func TestSecretValueResource_WriteOnlyValue(t *testing.T) {
	f, url := newFakeSecretsApi(t)
	name := "cortex_secret_value.test"

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: secretUnitConfig(url, "my_secret", "My Secret", writeOnlyValueBlock("first", 1)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", "se0000000000000001"),
					resource.TestCheckResourceAttr(name, "secret_id", "se0000000000000001"),
					resource.TestCheckResourceAttr(name, "value_wo_version", "1"),
					resource.TestCheckNoResourceAttr(name, "value_wo"),
					resource.TestCheckNoResourceAttr(name, "value"),
					checkWrittenValues(f, "", "first"),
					checkStoredValue(f, "my_secret", "first"),
				),
			},
			{
				Config:   secretUnitConfig(url, "my_secret", "My Secret", writeOnlyValueBlock("second", 1)),
				PlanOnly: true,
			},
			{
				Config: secretUnitConfig(url, "my_secret", "My Secret", writeOnlyValueBlock("second", 2)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "value_wo_version", "2"),
					checkWrittenValues(f, "", "first", "second"),
				),
			},
			{
				Config: secretUnitConfig(url, "my_secret", "Renamed", writeOnlyValueBlock("second", 2)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cortex_secret.test", "name", "Renamed"),
					checkWrittenValues(f, "", "first", "second"),
					checkStoredValue(f, "my_secret", "second"),
				),
			},
			{
				Config: secretUnitConfig(url, "my_secret", "Renamed", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkWrittenValues(f, "", "first", "second", ""),
					checkStoredValue(f, "my_secret", ""),
				),
			},
		},
	})
}

func TestSecretValueResource_Value(t *testing.T) {
	f, url := newFakeSecretsApi(t)
	name := "cortex_secret_value.test"
	config := func(secretId, value string) string {
		return secretUnitConfig(url, "my_secret", "My Secret",
			secretValueBlock(fmt.Sprintf("  secret_id = %s\n  value = %q", secretId, value)))
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("cortex_secret.test.id", "first"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "value", "first"),
					checkWrittenValues(f, "", "first"),
				),
			},
			{
				Config: config("cortex_secret.test.id", "second"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "value", "second"),
					checkWrittenValues(f, "", "first", "second"),
				),
			},
			// The tag of the same secret updates in place, without sending the value again.
			{
				Config: config("cortex_secret.test.tag", "second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(name, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "secret_id", "my_secret"),
					resource.TestCheckResourceAttr(name, "id", "se0000000000000001"),
					checkWrittenValues(f, "", "first", "second"),
				),
			},
			// The API does not return the value.
			{
				ResourceName:            name,
				ImportState:             true,
				ImportStateId:           "my_secret",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"value"},
			},
		},
	})
}

// A change of the tag replaces the secret, and with it the value, which is set again on the new secret.
func TestSecretValueResource_ReplacedWithSecret(t *testing.T) {
	f, url := newFakeSecretsApi(t)
	value := secretValueBlock("  secret_id = cortex_secret.test.id\n  value = \"first\"")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: secretUnitConfig(url, "my_secret", "My Secret", value),
				Check:  checkStoredValue(f, "my_secret", "first"),
			},
			{
				Config: secretUnitConfig(url, "other_secret", "My Secret", value),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("cortex_secret.test", plancheck.ResourceActionDestroyBeforeCreate),
						plancheck.ExpectResourceAction("cortex_secret_value.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cortex_secret_value.test", "id", "se0000000000000002"),
					checkStoredValue(f, "other_secret", "first"),
				),
			},
		},
	})
}

// Moving from value to value_wo sends the write-only value, even with no value_wo_version.
func TestSecretValueResource_SwitchToWriteOnly(t *testing.T) {
	f, url := newFakeSecretsApi(t)

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: secretUnitConfig(url, "my_secret", "My Secret",
					secretValueBlock("  secret_id = cortex_secret.test.id\n  value = \"first\"")),
				Check: checkWrittenValues(f, "", "first"),
			},
			{
				Config: secretUnitConfig(url, "my_secret", "My Secret",
					secretValueBlock("  secret_id = cortex_secret.test.id\n  value_wo = \"second\"")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("cortex_secret_value.test", "value"),
					checkWrittenValues(f, "", "first", "second"),
				),
			},
		},
	})
}

func TestSecretResource_RecreatesSecretDeletedOutsideTerraform(t *testing.T) {
	f, url := newFakeSecretsApi(t)
	config := secretUnitConfig(url, "my_secret", "My Secret",
		secretValueBlock("  secret_id = cortex_secret.test.id\n  value = \"first\""))

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  resource.TestCheckResourceAttr("cortex_secret.test", "id", "se0000000000000001"),
			},
			{
				PreConfig: func() { f.remove("my_secret") },
				Config:    config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("cortex_secret.test", "id", "se0000000000000002"),
					resource.TestCheckResourceAttr("cortex_secret_value.test", "id", "se0000000000000002"),
					checkStoredValue(f, "my_secret", "first"),
				),
			},
		},
	})
}

func TestSecretValueResource_Validation(t *testing.T) {
	_, url := newFakeSecretsApi(t)
	cases := map[string]struct {
		attributes string
		err        string
	}{
		"no value": {
			attributes: `secret_id = "my_secret"`,
			err:        `Exactly one of these attributes must be configured: \[value,value_wo\]`,
		},
		"both values": {
			attributes: `
  secret_id = "my_secret"
  value     = "a"
  value_wo  = "b"`,
			err: `Exactly one of these attributes must be configured: \[value,value_wo\]`,
		},
		"version without value_wo": {
			attributes: `
  secret_id        = "my_secret"
  value            = "a"
  value_wo_version = 1`,
			err: `Attribute "value_wo" must be specified when "value_wo_version" is specified`,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)},
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      catalogUnitConfig(url, secretValueBlock(c.attributes)),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(c.err),
				}},
			})
		})
	}
}

// Cortex rejects tags with characters other than letters, digits and underscores, so the plan fails first.
func TestSecretResource_TagValidation(t *testing.T) {
	_, url := newFakeSecretsApi(t)
	for _, tag := range []string{"tf-test-secret", "has space", "dot.ted", ""} {
		t.Run(tag, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      secretUnitConfig(url, tag, "My Secret", ""),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(`must contain only letters, digits and underscores`),
				}},
			})
		})
	}
}
