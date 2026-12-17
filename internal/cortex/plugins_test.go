package cortex_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/cortexapps/terraform-provider-cortex/internal/cortex"
	"github.com/stretchr/testify/assert"
)

var testPluginResponse = &cortex.Plugin{
	Tag:                 "test-plugin",
	Name:                "Test Plugin",
	Description:         "A test plugin",
	Blob:                "<html><body>Hello</body></html>",
	Contexts:            []cortex.PluginContext{{Type: "GLOBAL"}},
	IsDraft:             false,
	MinimumRoleRequired: "VIEWER",
	LastUpdated:         "2026-12-07T10:00:00Z",
}

func TestGetPlugin(t *testing.T) {
	c, teardown, err := setupClient(
		cortex.Route("plugins", "test-plugin"),
		testPluginResponse,
		AssertRequestMethod(t, "GET"),
		AssertRequestURI(t, "/api/v1/plugins/test-plugin"),
	)
	assert.Nil(t, err, "could not setup client")
	defer teardown()

	res, err := c.Plugins().Get(context.Background(), "test-plugin", false)
	assert.Nil(t, err, "error retrieving a plugin")
	assert.Equal(t, testPluginResponse.Tag, res.Tag)
	assert.Equal(t, testPluginResponse.Contexts, res.Contexts)
}

func TestGetPluginWithBlob(t *testing.T) {
	c, teardown, err := setupClient(
		cortex.Route("plugins", "test-plugin"),
		testPluginResponse,
		AssertRequestMethod(t, "GET"),
		AssertRequestURI(t, "/api/v1/plugins/test-plugin?includeBlob=true"),
	)
	assert.Nil(t, err, "could not setup client")
	defer teardown()

	res, err := c.Plugins().Get(context.Background(), "test-plugin", true)
	assert.Nil(t, err, "error retrieving a plugin")
	assert.Equal(t, testPluginResponse.Blob, res.Blob)
}

func TestCreatePlugin(t *testing.T) {
	req := cortex.CreatePluginRequest{
		Tag:  "test-plugin",
		Name: "Test Plugin",
		Blob: "<html></html>",
		Contexts: []cortex.PluginContext{
			{
				Type: "ENTITY",
				EntityFilter: &cortex.PluginEntityFilter{
					Type: "COMPOUND_FILTER",
					CqlFilter: &cortex.PluginEntityFilter{
						Type:     "CQL_FILTER",
						Category: "Service",
						Query:    "tag = \"x\"",
					},
					EntityGroupFilter: &cortex.EntityGroupFilter{
						EntityGroups:         []string{"a"},
						ExcludedEntityGroups: []string{},
					},
					TypeFilter: &cortex.PluginTypeFilter{Include: true, Types: []string{"service"}, Providers: []string{}},
				},
			},
		},
		MinimumRoleRequired: "USER",
	}
	c, teardown, err := setupClient(
		cortex.Route("plugins", ""),
		testPluginResponse,
		AssertRequestMethod(t, "POST"),
		AssertRequestBody(t, req),
	)
	assert.Nil(t, err, "could not setup client")
	defer teardown()

	res, err := c.Plugins().Create(context.Background(), req)
	assert.Nil(t, err, "error creating a plugin")
	assert.Equal(t, testPluginResponse.Tag, res.Tag)
}

// The API discriminates contexts and filters by type, so fields that don't belong to a type must stay out of the body.
func TestPluginContextJSONOmitsUnsetFields(t *testing.T) {
	body, err := json.Marshal([]cortex.PluginContext{
		{Type: "GLOBAL"},
		{Type: "ENTITY", EntityFilter: &cortex.PluginEntityFilter{Type: "SERVICE_FILTER"}},
	})
	assert.Nil(t, err)
	assert.JSONEq(t, `[{"type":"GLOBAL"},{"type":"ENTITY","entityFilter":{"type":"SERVICE_FILTER"}}]`, string(body))
}

func TestUpdatePlugin(t *testing.T) {
	req := cortex.UpdatePluginRequest{
		Name:                "Test Plugin",
		Blob:                "<html></html>",
		Contexts:            []cortex.PluginContext{{Type: "GLOBAL"}},
		IsDraft:             true,
		MinimumRoleRequired: "VIEWER",
	}
	c, teardown, err := setupClient(
		cortex.Route("plugins", "test-plugin"),
		testPluginResponse,
		AssertRequestMethod(t, "PUT"),
		AssertRequestBody(t, req),
	)
	assert.Nil(t, err, "could not setup client")
	defer teardown()

	res, err := c.Plugins().Update(context.Background(), "test-plugin", req)
	assert.Nil(t, err, "error updating a plugin")
	assert.Equal(t, testPluginResponse.Tag, res.Tag)
}

func TestDeletePlugin(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(cortex.Route("plugins", "test-plugin"), func(w http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "DELETE", req.Method)
		w.WriteHeader(http.StatusNoContent)
	})
	c, teardown, err := buildClient(mux)
	assert.Nil(t, err, "could not setup client")
	defer teardown()

	err = c.Plugins().Delete(context.Background(), "test-plugin")
	assert.Nil(t, err, "error deleting a plugin")
}

func TestDeletePluginNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(cortex.Route("plugins", "missing"), func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"type":"NOT_FOUND","message":"Plugin not found"}`))
	})
	c, teardown, err := buildClient(mux)
	assert.Nil(t, err, "could not setup client")
	defer teardown()

	err = c.Plugins().Delete(context.Background(), "missing")
	assert.ErrorIs(t, err, cortex.ApiErrorNotFound)
}

func TestListPluginsReadsAllPages(t *testing.T) {
	var queries []string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/plugins/", func(w http.ResponseWriter, req *http.Request) {
		queries = append(queries, req.URL.RawQuery)
		page, _ := strconv.Atoi(req.URL.Query().Get("page"))
		_ = json.NewEncoder(w).Encode(cortex.PluginsResponse{
			Page:       page,
			Total:      2,
			TotalPages: 2,
			Plugins:    []cortex.Plugin{{Tag: "plugin-" + strconv.Itoa(page)}},
		})
	})
	c, teardown, err := buildClient(mux)
	assert.Nil(t, err, "could not setup client")
	defer teardown()

	plugins, err := c.Plugins().List(context.Background(), true)
	assert.Nil(t, err, "error listing plugins")
	assert.Equal(t, []string{"plugin-0", "plugin-1"}, []string{plugins[0].Tag, plugins[1].Tag})
	assert.Equal(t, []string{
		"includeDrafts=true&page=0&pageSize=250",
		"includeDrafts=true&page=1&pageSize=250",
	}, queries)
}
