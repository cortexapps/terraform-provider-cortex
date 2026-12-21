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

// Cortex returns a CQL_FILTER for one entity type as a COMPOUND_FILTER. State keeps the form that the configuration
// uses.
func TestPluginFromApiModelKeepsCqlFilterForm(t *testing.T) {
	compound := cortex.PluginEntityFilter{
		Type:       "COMPOUND_FILTER",
		TypeFilter: &cortex.PluginTypeFilter{Include: true, Types: []string{"service"}},
		CqlFilter:  &cortex.PluginEntityFilter{Type: "CQL_FILTER", Category: "Generic", Query: "q", CqlVersion: "2.0"},
	}
	plugin := cortex.Plugin{Tag: "p", Contexts: []cortex.PluginContext{{Type: "ENTITY", EntityFilter: &compound}}}
	priorWith := func(f PluginEntityFilterModel) *PluginResourceModel {
		return &PluginResourceModel{Contexts: []PluginContextModel{{Type: types.StringValue("ENTITY"), EntityFilter: &f}}}
	}

	for name, prior := range map[string]*PluginResourceModel{
		"CQL_FILTER": priorWith(PluginEntityFilterModel{
			Type: types.StringValue("CQL_FILTER"), Category: types.StringValue("Service"), Query: types.StringValue("q"),
			CqlVersion: types.StringValue("2.0"),
		}),
		"import": nil,
	} {
		t.Run(name, func(t *testing.T) {
			var m PluginResourceModel
			m.FromApiModel(plugin, prior)
			f := m.Contexts[0].EntityFilter
			assert.Equal(t, "CQL_FILTER", f.Type.ValueString())
			assert.Equal(t, "Service", f.Category.ValueString())
			assert.Equal(t, "q", f.Query.ValueString())
			assert.Equal(t, "2.0", f.CqlVersion.ValueString())
			assert.Nil(t, f.TypeFilter)
			assert.Nil(t, f.CqlFilter)
		})
	}

	t.Run("COMPOUND_FILTER", func(t *testing.T) {
		var m PluginResourceModel
		m.FromApiModel(plugin, priorWith(PluginEntityFilterModel{
			Type:       types.StringValue("COMPOUND_FILTER"),
			TypeFilter: &PluginTypeFilterModel{Include: types.BoolValue(true)},
			CqlFilter:  &PluginCqlFilterModel{Category: types.StringValue("Generic"), Query: types.StringValue("q")},
		}))
		f := m.Contexts[0].EntityFilter
		assert.Equal(t, "COMPOUND_FILTER", f.Type.ValueString())
		assert.NotNil(t, f.TypeFilter)
		assert.Equal(t, "Generic", f.CqlFilter.Category.ValueString())
	})
}
