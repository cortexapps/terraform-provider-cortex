package cortex

import (
	"context"
	"errors"

	"github.com/dghubble/sling"
)

type PluginsClientInterface interface {
	Get(ctx context.Context, tag string, includeBlob bool) (Plugin, error)
	List(ctx context.Context, includeDrafts bool) ([]Plugin, error)
	Create(ctx context.Context, req CreatePluginRequest) (Plugin, error)
	Update(ctx context.Context, tag string, req UpdatePluginRequest) (Plugin, error)
	Delete(ctx context.Context, tag string) error
}

type PluginsClient struct {
	client *HttpClient
}

var _ PluginsClientInterface = &PluginsClient{}

func (c *PluginsClient) Client() *sling.Sling {
	return c.client.Client()
}

/***********************************************************************************************************************
 * Types
 **********************************************************************************************************************/

// PluginContext is where a plugin appears: GLOBAL, or ENTITY with an optional entity filter.
type PluginContext struct {
	Type         string              `json:"type"`
	EntityFilter *PluginEntityFilter `json:"entityFilter,omitempty"`
}

// PluginEntityFilter selects the entities an ENTITY plugin appears on. Type is one of CQL_FILTER, SERVICE_FILTER,
// RESOURCE_FILTER, DOMAIN_FILTER, TEAM_FILTER or COMPOUND_FILTER, and decides which other fields apply.
type PluginEntityFilter struct {
	Type              string              `json:"type"`
	Category          string              `json:"category,omitempty"`
	Query             string              `json:"query,omitempty"`
	CqlVersion        string              `json:"cqlVersion,omitempty"`
	EntityGroupFilter *EntityGroupFilter  `json:"entityGroupFilter,omitempty"`
	TypeFilter        *PluginTypeFilter   `json:"typeFilter,omitempty"`
	CqlFilter         *PluginEntityFilter `json:"cqlFilter,omitempty"`
}

// EntityGroupFilter includes or excludes entities by group. The API requires both lists.
type EntityGroupFilter struct {
	EntityGroups         []string `json:"entityGroups"`
	ExcludedEntityGroups []string `json:"excludedEntityGroups"`
}

// PluginTypeFilter includes or excludes entities by type and cloud provider. Unlike EntityTypeFilter, it always sends
// both lists, because the plugin API requires them.
type PluginTypeFilter struct {
	Include   bool     `json:"include"`
	Types     []string `json:"types"`
	Providers []string `json:"providers"`
}

// Plugin is the plugin metadata the API returns. Blob is only set when it is requested with includeBlob.
type Plugin struct {
	Tag                 string          `json:"tag"`
	Name                string          `json:"name"`
	Description         string          `json:"description,omitempty"`
	Blob                string          `json:"blob,omitempty"`
	Contexts            []PluginContext `json:"contexts"`
	IsDraft             bool            `json:"isDraft"`
	MinimumRoleRequired string          `json:"minimumRoleRequired"`
	IconTag             string          `json:"iconTag,omitempty"`
	ProxyTag            string          `json:"proxyTag,omitempty"`
	Version             string          `json:"version,omitempty"`
	LastUpdated         string          `json:"lastUpdated,omitempty"`
}

// CreatePluginRequest is the POST body for creating a plugin.
type CreatePluginRequest struct {
	Tag                 string          `json:"tag"`
	Name                string          `json:"name"`
	Description         string          `json:"description,omitempty"`
	Blob                string          `json:"blob"`
	Contexts            []PluginContext `json:"contexts"`
	IsDraft             bool            `json:"isDraft"`
	MinimumRoleRequired string          `json:"minimumRoleRequired"`
	IconTag             string          `json:"iconTag,omitempty"`
	ProxyTag            string          `json:"proxyTag,omitempty"`
	Version             string          `json:"version,omitempty"`
}

// UpdatePluginRequest is the PUT body for updating a plugin. The tag is in the path.
//
// The optional fields have no omitempty: when they are removed from the configuration, they are sent as null so that
// the old values do not stay on the plugin.
type UpdatePluginRequest struct {
	Name                string          `json:"name"`
	Description         *string         `json:"description"`
	Blob                string          `json:"blob"`
	Contexts            []PluginContext `json:"contexts"`
	IsDraft             bool            `json:"isDraft"`
	MinimumRoleRequired string          `json:"minimumRoleRequired"`
	IconTag             *string         `json:"iconTag"`
	ProxyTag            *string         `json:"proxyTag"`
	Version             *string         `json:"version"`
}

// PluginsResponse is one page of the plugin list.
type PluginsResponse struct {
	Page       int      `json:"page"`
	Total      int      `json:"total"`
	TotalPages int      `json:"totalPages"`
	Plugins    []Plugin `json:"plugins"`
}

/***********************************************************************************************************************
 * GET /api/v1/plugins/:tag
 **********************************************************************************************************************/

type getPluginParams struct {
	IncludeBlob bool `url:"includeBlob,omitempty"`
}

func (c *PluginsClient) Get(ctx context.Context, tag string, includeBlob bool) (Plugin, error) {
	data := Plugin{}
	apiError := ApiError{}

	params := getPluginParams{IncludeBlob: includeBlob}
	response, err := c.Client().Get(Route("plugins", tag)).QueryStruct(&params).Receive(&data, &apiError)
	if err != nil {
		return data, errors.New("could not get plugin: " + err.Error())
	}

	err = c.client.handleResponseStatus(response, &apiError)
	if err != nil {
		return data, errors.Join(errors.New("Failed getting plugin: "), err)
	}

	return data, nil
}

/***********************************************************************************************************************
 * GET /api/v1/plugins
 **********************************************************************************************************************/

const pluginsPageSize = 250

type listPluginsParams struct {
	IncludeDrafts bool `url:"includeDrafts,omitempty"`
	Page          int  `url:"page"`
	PageSize      int  `url:"pageSize"`
}

// List returns all plugins, reading every page. Drafts are only included when includeDrafts is true.
func (c *PluginsClient) List(ctx context.Context, includeDrafts bool) ([]Plugin, error) {
	plugins := []Plugin{}
	params := listPluginsParams{IncludeDrafts: includeDrafts, PageSize: pluginsPageSize}

	for {
		data := PluginsResponse{}
		apiError := ApiError{}

		response, err := c.Client().Get(Route("plugins", "")).QueryStruct(&params).Receive(&data, &apiError)
		if err != nil {
			return plugins, errors.New("could not get plugins: " + err.Error())
		}

		err = c.client.handleResponseStatus(response, &apiError)
		if err != nil {
			return plugins, err
		}

		plugins = append(plugins, data.Plugins...)
		params.Page++
		if params.Page >= data.TotalPages || len(data.Plugins) == 0 {
			return plugins, nil
		}
	}
}

/***********************************************************************************************************************
 * POST /api/v1/plugins
 **********************************************************************************************************************/

func (c *PluginsClient) Create(ctx context.Context, req CreatePluginRequest) (Plugin, error) {
	data := Plugin{}
	apiError := ApiError{}

	response, err := c.Client().Post(Route("plugins", "")).BodyJSON(&req).Receive(&data, &apiError)
	if err != nil {
		return data, errors.New("could not create plugin: " + err.Error())
	}

	err = c.client.handleResponseStatus(response, &apiError)
	if err != nil {
		return data, err
	}

	return data, nil
}

/***********************************************************************************************************************
 * PUT /api/v1/plugins/:tag
 **********************************************************************************************************************/

func (c *PluginsClient) Update(ctx context.Context, tag string, req UpdatePluginRequest) (Plugin, error) {
	data := Plugin{}
	apiError := ApiError{}

	response, err := c.Client().Put(Route("plugins", tag)).BodyJSON(&req).Receive(&data, &apiError)
	if err != nil {
		return data, errors.New("could not update plugin: " + err.Error())
	}

	err = c.client.handleResponseStatus(response, &apiError)
	if err != nil {
		return data, err
	}

	return data, nil
}

/***********************************************************************************************************************
 * DELETE /api/v1/plugins/:tag
 **********************************************************************************************************************/

func (c *PluginsClient) Delete(ctx context.Context, tag string) error {
	apiError := ApiError{}

	response, err := c.Client().Delete(Route("plugins", tag)).Receive(nil, &apiError)
	if err != nil {
		return errors.New("could not delete plugin: " + err.Error())
	}

	return c.client.handleResponseStatus(response, &apiError)
}
