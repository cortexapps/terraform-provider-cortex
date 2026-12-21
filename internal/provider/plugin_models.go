package provider

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/cortexapps/terraform-provider-cortex/internal/cortex"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

/***********************************************************************************************************************
 * Models
 **********************************************************************************************************************/

type PluginResourceModel struct {
	ID                  types.String         `tfsdk:"id"`
	Tag                 types.String         `tfsdk:"tag"`
	Name                types.String         `tfsdk:"name"`
	Description         types.String         `tfsdk:"description"`
	Blob                types.String         `tfsdk:"blob"`
	BlobSha256          types.String         `tfsdk:"blob_sha256"`
	Contexts            []PluginContextModel `tfsdk:"contexts"`
	IsDraft             types.Bool           `tfsdk:"is_draft"`
	MinimumRoleRequired types.String         `tfsdk:"minimum_role_required"`
	IconTag             types.String         `tfsdk:"icon_tag"`
	ProxyTag            types.String         `tfsdk:"proxy_tag"`
	Version             types.String         `tfsdk:"version"`
	LastUpdated         types.String         `tfsdk:"last_updated"`
}

type PluginContextModel struct {
	Type         types.String             `tfsdk:"type"`
	EntityFilter *PluginEntityFilterModel `tfsdk:"entity_filter"`
}

type PluginEntityFilterModel struct {
	Type              types.String                  `tfsdk:"type"`
	Category          types.String                  `tfsdk:"category"`
	Query             types.String                  `tfsdk:"query"`
	CqlVersion        types.String                  `tfsdk:"cql_version"`
	EntityGroupFilter *PluginEntityGroupFilterModel `tfsdk:"entity_group_filter"`
	TypeFilter        *PluginTypeFilterModel        `tfsdk:"type_filter"`
	CqlFilter         *PluginCqlFilterModel         `tfsdk:"cql_filter"`
}

type PluginCqlFilterModel struct {
	Category   types.String `tfsdk:"category"`
	Query      types.String `tfsdk:"query"`
	CqlVersion types.String `tfsdk:"cql_version"`
}

type PluginEntityGroupFilterModel struct {
	EntityGroups         types.Set `tfsdk:"entity_groups"`
	ExcludedEntityGroups types.Set `tfsdk:"excluded_entity_groups"`
}

type PluginTypeFilterModel struct {
	Include   types.Bool `tfsdk:"include"`
	Types     types.Set  `tfsdk:"types"`
	Providers types.Set  `tfsdk:"providers"`
}

/***********************************************************************************************************************
 * Terraform -> API
 **********************************************************************************************************************/

func (m *PluginResourceModel) ToCreateRequest() cortex.CreatePluginRequest {
	return cortex.CreatePluginRequest{
		Tag:                 m.Tag.ValueString(),
		Name:                m.Name.ValueString(),
		Description:         m.Description.ValueString(),
		Blob:                m.Blob.ValueString(),
		Contexts:            pluginContextsToApi(m.Contexts),
		IsDraft:             m.IsDraft.ValueBool(),
		MinimumRoleRequired: m.MinimumRoleRequired.ValueString(),
		IconTag:             m.IconTag.ValueString(),
		ProxyTag:            m.ProxyTag.ValueString(),
		Version:             m.Version.ValueString(),
	}
}

func (m *PluginResourceModel) ToUpdateRequest() cortex.UpdatePluginRequest {
	return cortex.UpdatePluginRequest{
		Name:                m.Name.ValueString(),
		Description:         nullableString(m.Description),
		Blob:                m.Blob.ValueString(),
		Contexts:            pluginContextsToApi(m.Contexts),
		IsDraft:             m.IsDraft.ValueBool(),
		MinimumRoleRequired: m.MinimumRoleRequired.ValueString(),
		IconTag:             nullableString(m.IconTag),
		ProxyTag:            nullableString(m.ProxyTag),
		Version:             nullableString(m.Version),
	}
}

// nullableString returns nil for a null, unknown or empty value, which is sent as JSON null.
func nullableString(s types.String) *string {
	if s.IsNull() || s.IsUnknown() || s.ValueString() == "" {
		return nil
	}
	v := s.ValueString()
	return &v
}

func pluginContextsToApi(contexts []PluginContextModel) []cortex.PluginContext {
	result := make([]cortex.PluginContext, 0, len(contexts))
	for _, c := range contexts {
		result = append(result, cortex.PluginContext{
			Type:         c.Type.ValueString(),
			EntityFilter: pluginEntityFilterToApi(c.EntityFilter),
		})
	}
	return result
}

func pluginEntityFilterToApi(f *PluginEntityFilterModel) *cortex.PluginEntityFilter {
	if f == nil {
		return nil
	}
	result := &cortex.PluginEntityFilter{
		Type:       f.Type.ValueString(),
		Category:   f.Category.ValueString(),
		Query:      f.Query.ValueString(),
		CqlVersion: f.CqlVersion.ValueString(),
	}
	if f.EntityGroupFilter != nil {
		result.EntityGroupFilter = &cortex.EntityGroupFilter{
			EntityGroups:         setToStrings(f.EntityGroupFilter.EntityGroups),
			ExcludedEntityGroups: setToStrings(f.EntityGroupFilter.ExcludedEntityGroups),
		}
	}
	if f.TypeFilter != nil {
		result.TypeFilter = &cortex.PluginTypeFilter{
			Include:   f.TypeFilter.Include.ValueBool(),
			Types:     setToStrings(f.TypeFilter.Types),
			Providers: setToStrings(f.TypeFilter.Providers),
		}
	}
	if f.CqlFilter != nil {
		result.CqlFilter = &cortex.PluginEntityFilter{
			Type:       "CQL_FILTER",
			Category:   f.CqlFilter.Category.ValueString(),
			Query:      f.CqlFilter.Query.ValueString(),
			CqlVersion: f.CqlFilter.CqlVersion.ValueString(),
		}
	}
	return result
}

/***********************************************************************************************************************
 * API -> Terraform
 **********************************************************************************************************************/

// FromApiModel sets the model from an API response. prior is the plan or state the response belongs to, or nil on
// import. The API returns no blob unless it was asked for, so an empty blob keeps the prior value.
//
// Cortex can fill in defaults that the configuration left out: a CQL version, or an empty group or type filter. When
// prior left such a field out and the API returns only its default, the field stays null so that the next plan is
// empty.
func (m *PluginResourceModel) FromApiModel(plugin cortex.Plugin, prior *PluginResourceModel) {
	m.ID = types.StringValue(plugin.Tag)
	m.Tag = types.StringValue(plugin.Tag)
	m.Name = types.StringValue(plugin.Name)
	m.Description = optionalString(plugin.Description)
	m.IsDraft = types.BoolValue(plugin.IsDraft)
	m.MinimumRoleRequired = types.StringValue(plugin.MinimumRoleRequired)
	m.IconTag = optionalString(plugin.IconTag)
	m.ProxyTag = optionalString(plugin.ProxyTag)
	m.Version = optionalString(plugin.Version)
	m.LastUpdated = types.StringValue(plugin.LastUpdated)

	switch {
	case plugin.Blob != "":
		m.Blob = types.StringValue(plugin.Blob)
	case prior != nil:
		m.Blob = prior.Blob
	default:
		m.Blob = types.StringNull()
	}
	m.BlobSha256 = blobSha256(m.Blob)

	priorFilters := matchPriorFilters(plugin.Contexts, prior)
	m.Contexts = make([]PluginContextModel, len(plugin.Contexts))
	for i, c := range plugin.Contexts {
		filter := c.EntityFilter
		if p := priorFilters[i]; p == nil || p.Type.ValueString() == pluginFilterCql {
			if cql := cqlFilterFromCompound(filter); cql != nil {
				filter = cql
			}
		}
		m.Contexts[i] = PluginContextModel{
			Type:         types.StringValue(c.Type),
			EntityFilter: pluginEntityFilterFromApi(filter, priorFilters[i]),
		}
	}
}

var pluginCategoryForEntityType = map[string]string{
	"service": "Service",
	"domain":  "Domain",
	"team":    "Team",
}

// cqlFilterFromCompound returns the CQL_FILTER that f stands for, or nil. Cortex stores a CQL_FILTER with a category
// such as Service as a COMPOUND_FILTER: a type filter that includes only that entity type, and a Generic CQL filter
// with the same query.
func cqlFilterFromCompound(f *cortex.PluginEntityFilter) *cortex.PluginEntityFilter {
	if f == nil || f.Type != pluginFilterCompound || f.Category != "" || f.Query != "" || f.CqlFilter == nil || f.TypeFilter == nil {
		return nil
	}
	if g := f.EntityGroupFilter; g != nil && (len(g.EntityGroups) > 0 || len(g.ExcludedEntityGroups) > 0) {
		return nil
	}
	t := f.TypeFilter
	if !t.Include || len(t.Types) != 1 || len(t.Providers) > 0 || f.CqlFilter.Category != "Generic" {
		return nil
	}
	category, ok := pluginCategoryForEntityType[t.Types[0]]
	if !ok {
		return nil
	}
	return &cortex.PluginEntityFilter{
		Type:       pluginFilterCql,
		Category:   category,
		Query:      f.CqlFilter.Query,
		CqlVersion: f.CqlFilter.CqlVersion,
	}
}

// matchPriorFilters pairs each API context with the prior entity filter that describes it, so that a different
// order from the API does not mix up filters. Contexts are matched by context type, filter type, category and query,
// and then, for the ones left, by context type and filter type only. Each prior context is used once; equal contexts
// are paired in order. The result has a nil filter where nothing matches.
func matchPriorFilters(contexts []cortex.PluginContext, prior *PluginResourceModel) []*PluginEntityFilterModel {
	// result[i] is the prior filter for contexts[i]; it stays nil when nothing matches.
	result := make([]*PluginEntityFilterModel, len(contexts))
	if prior == nil {
		return result
	}

	// used[j] marks prior contexts that are already paired, so two API contexts never take the same one.
	used := make([]bool, len(prior.Contexts))

	// Each key function turns a context's fields into a comparable string. The passes run from the most specific
	// key to the least specific, so exact matches are paired before looser ones can claim them. "\x00" separates the
	// parts so that different field values cannot join into the same string.
	keys := []func(typ, filterType, category, query string) string{
		// Pass 1: context type, filter type, category and query must all be equal.
		func(typ, filterType, category, query string) string {
			return strings.Join([]string{typ, filterType, category, query}, "\x00")
		},
		// Pass 2: context type and filter type only, for contexts whose query or category changed or were defaulted.
		func(typ, filterType, _, _ string) string { return typ + "\x00" + filterType },
	}

	for _, key := range keys {
		for i, c := range contexts {
			// Skip contexts that an earlier pass already paired, and contexts without a filter (such as GLOBAL).
			if result[i] != nil || c.EntityFilter == nil {
				continue
			}
			// The key of the API context that we look for in the prior contexts, and the key of the CQL_FILTER that
			// it can stand for.
			want := key(c.Type, c.EntityFilter.Type, c.EntityFilter.Category, c.EntityFilter.Query)
			wantCql := ""
			if cql := cqlFilterFromCompound(c.EntityFilter); cql != nil {
				wantCql = key(c.Type, cql.Type, cql.Category, cql.Query)
			}

			for j, p := range prior.Contexts {
				if used[j] || p.EntityFilter == nil {
					continue
				}
				f := p.EntityFilter
				if k := key(p.Type.ValueString(), f.Type.ValueString(), f.Category.ValueString(), f.Query.ValueString()); k == want || k == wantCql {
					// Take the first unused prior context with the same key. Equal contexts are therefore paired in
					// order, and a prior context is never used twice.
					used[j] = true
					result[i] = f
					break
				}
			}
		}
	}
	return result
}

func pluginEntityFilterFromApi(f *cortex.PluginEntityFilter, prior *PluginEntityFilterModel) *PluginEntityFilterModel {
	if f == nil {
		return nil
	}
	// Without a prior filter (import, or a filter added outside Terraform), take the API values as they are.
	known := prior != nil
	if !known {
		prior = &PluginEntityFilterModel{}
	}
	result := &PluginEntityFilterModel{
		Type:       types.StringValue(f.Type),
		Category:   optionalString(f.Category),
		Query:      optionalString(f.Query),
		CqlVersion: cqlVersionFromApi(f.CqlVersion, prior.CqlVersion, known),
	}

	if g := f.EntityGroupFilter; g != nil && (len(g.EntityGroups) > 0 || len(g.ExcludedEntityGroups) > 0 || prior.EntityGroupFilter != nil) {
		result.EntityGroupFilter = &PluginEntityGroupFilterModel{
			EntityGroups:         stringsToSet(g.EntityGroups),
			ExcludedEntityGroups: stringsToSet(g.ExcludedEntityGroups),
		}
	}

	if t := f.TypeFilter; t != nil && (t.Include || len(t.Types) > 0 || len(t.Providers) > 0 || prior.TypeFilter != nil) {
		result.TypeFilter = &PluginTypeFilterModel{
			Include:   types.BoolValue(t.Include),
			Types:     stringsToSet(t.Types),
			Providers: stringsToSet(t.Providers),
		}
	}

	if c := f.CqlFilter; c != nil {
		priorCqlVersion := types.StringNull()
		if prior.CqlFilter != nil {
			priorCqlVersion = prior.CqlFilter.CqlVersion
		}
		result.CqlFilter = &PluginCqlFilterModel{
			Category:   types.StringValue(c.Category),
			Query:      types.StringValue(c.Query),
			CqlVersion: cqlVersionFromApi(c.CqlVersion, priorCqlVersion, known && prior.CqlFilter != nil),
		}
	}

	return result
}

// cqlVersionFromApi keeps a CQL version that the configuration left out null, as Cortex may return its default.
// hasPrior is false when there is no prior filter to compare with; then the API value is used.
func cqlVersionFromApi(apiValue string, prior types.String, hasPrior bool) types.String {
	if hasPrior && prior.IsNull() {
		return types.StringNull()
	}
	return optionalString(apiValue)
}

// blobSha256 returns the lowercase hex SHA-256 of blob. It is null or unknown when blob is.
func blobSha256(blob types.String) types.String {
	if blob.IsUnknown() {
		return types.StringUnknown()
	}
	if blob.IsNull() {
		return types.StringNull()
	}
	sum := sha256.Sum256([]byte(blob.ValueString()))
	return types.StringValue(hex.EncodeToString(sum[:]))
}

func optionalString(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}
