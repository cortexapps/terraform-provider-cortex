package provider

import (
	"encoding/json"
	"testing"

	"github.com/cortexapps/terraform-provider-cortex/internal/cortex"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
)

// Removed optional fields must reach the API as null, or the old values stay on the plugin.
func TestPluginUpdateRequestSendsNullForRemovedFields(t *testing.T) {
	m := PluginResourceModel{Name: types.StringValue("p"), Description: types.StringNull(), IconTag: types.StringValue("")}
	body, err := json.Marshal(m.ToUpdateRequest())
	assert.NoError(t, err)
	assert.Contains(t, string(body), `"description":null`)
	assert.Contains(t, string(body), `"iconTag":null`)
	assert.Contains(t, string(body), `"proxyTag":null`)
	assert.Contains(t, string(body), `"version":null`)
}

// A different order from the API must not move one context's filter details onto another.
func TestPluginFromApiModelMatchesContextsByContent(t *testing.T) {
	filter := func(typ, query string, cqlVersion types.String) PluginContextModel {
		return PluginContextModel{
			Type:         types.StringValue("ENTITY"),
			EntityFilter: &PluginEntityFilterModel{Type: types.StringValue(typ), Query: types.StringValue(query), CqlVersion: cqlVersion},
		}
	}
	prior := &PluginResourceModel{Contexts: []PluginContextModel{
		filter("CQL_FILTER", "a", types.StringNull()),
		filter("CQL_FILTER", "b", types.StringValue("1.0")),
	}}
	plugin := cortex.Plugin{Tag: "t", Contexts: []cortex.PluginContext{
		{Type: "ENTITY", EntityFilter: &cortex.PluginEntityFilter{Type: "CQL_FILTER", Query: "b", CqlVersion: "1.0"}},
		{Type: "ENTITY", EntityFilter: &cortex.PluginEntityFilter{Type: "CQL_FILTER", Query: "a", CqlVersion: "1.0"}},
	}}
	var m PluginResourceModel
	m.FromApiModel(plugin, prior)
	assert.Equal(t, types.StringValue("1.0"), m.Contexts[0].EntityFilter.CqlVersion)
	assert.True(t, m.Contexts[1].EntityFilter.CqlVersion.IsNull(), "default version for a stays null")
}
