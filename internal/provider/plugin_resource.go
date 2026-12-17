package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/cortexapps/terraform-provider-cortex/internal/cortex"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &PluginResource{}
var _ resource.ResourceWithImportState = &PluginResource{}
var _ resource.ResourceWithValidateConfig = &PluginResource{}

func NewPluginResource() resource.Resource {
	return &PluginResource{}
}

const (
	pluginContextGlobal = "GLOBAL"
	pluginContextEntity = "ENTITY"

	pluginFilterCql      = "CQL_FILTER"
	pluginFilterService  = "SERVICE_FILTER"
	pluginFilterResource = "RESOURCE_FILTER"
	pluginFilterDomain   = "DOMAIN_FILTER"
	pluginFilterTeam     = "TEAM_FILTER"
	pluginFilterCompound = "COMPOUND_FILTER"
)

var pluginCqlCategories = []string{"Service", "Resource", "Domain", "Team", "Generic"}
var pluginCqlVersions = []string{"1.0", "2.0"}

/***********************************************************************************************************************
 * Types
 **********************************************************************************************************************/

// PluginResource defines the resource implementation.
type PluginResource struct {
	client *cortex.HttpClient
}

/***********************************************************************************************************************
 * Schema
 **********************************************************************************************************************/

func (r *PluginResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_plugin"
}

func nonEmptyStringSet(description string) schema.SetAttribute {
	return schema.SetAttribute{
		MarkdownDescription: description + " Must contain at least one value if set.",
		ElementType:         types.StringType,
		Optional:            true,
		Validators:          []validator.Set{setvalidator.SizeAtLeast(1)},
	}
}

// pluginCqlFilterAttributes is the schema of a COMPOUND_FILTER's cql_filter.
func pluginCqlFilterAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"category": schema.StringAttribute{
			MarkdownDescription: "Entity category the query runs against. One of `Service`, `Resource`, `Domain`, `Team` or `Generic`.",
			Required:            true,
			Validators:          []validator.String{stringvalidator.OneOf(pluginCqlCategories...)},
		},
		"query": schema.StringAttribute{
			MarkdownDescription: "CQL query that selects the entities.",
			Required:            true,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
		},
		"cql_version": schema.StringAttribute{
			MarkdownDescription: "CQL version of the query, `1.0` or `2.0`. If unset, Cortex uses its default.",
			Optional:            true,
			Validators:          []validator.String{stringvalidator.OneOf(pluginCqlVersions...)},
		},
	}
}

func (r *PluginResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	entityFilterAttributes := map[string]schema.Attribute{}
	entityFilterAttributes["category"] = schema.StringAttribute{
		MarkdownDescription: "For `CQL_FILTER` only, required: entity category the query runs against. One of `Service`, `Resource`, `Domain`, `Team` or `Generic`.",
		Optional:            true,
		Validators:          []validator.String{stringvalidator.OneOf(pluginCqlCategories...)},
	}
	entityFilterAttributes["query"] = schema.StringAttribute{
		MarkdownDescription: "For `CQL_FILTER` only, required: CQL query that selects the entities.",
		Optional:            true,
		Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
	}
	entityFilterAttributes["cql_version"] = schema.StringAttribute{
		MarkdownDescription: "For `CQL_FILTER` only: CQL version of the query, `1.0` or `2.0`. If unset, Cortex uses its default.",
		Optional:            true,
		Validators:          []validator.String{stringvalidator.OneOf(pluginCqlVersions...)},
	}
	entityFilterAttributes["type"] = schema.StringAttribute{
		MarkdownDescription: "Kind of filter: `CQL_FILTER`, `SERVICE_FILTER`, `RESOURCE_FILTER`, `DOMAIN_FILTER`, `TEAM_FILTER` or `COMPOUND_FILTER`. It decides which other attributes apply.",
		Required:            true,
		Validators: []validator.String{stringvalidator.OneOf(
			pluginFilterCql, pluginFilterService, pluginFilterResource, pluginFilterDomain, pluginFilterTeam, pluginFilterCompound,
		)},
	}
	entityFilterAttributes["entity_group_filter"] = schema.SingleNestedAttribute{
		MarkdownDescription: "For `SERVICE_FILTER`, `RESOURCE_FILTER`, `DOMAIN_FILTER`, `TEAM_FILTER` and `COMPOUND_FILTER`: entity groups to include or exclude.",
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"entity_groups":          nonEmptyStringSet("Entity groups to include."),
			"excluded_entity_groups": nonEmptyStringSet("Entity groups to exclude."),
		},
	}
	entityFilterAttributes["type_filter"] = schema.SingleNestedAttribute{
		MarkdownDescription: "For `RESOURCE_FILTER` and `COMPOUND_FILTER`: entity types and cloud providers to include or exclude.",
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"include": schema.BoolAttribute{
				MarkdownDescription: "Whether to include (`true`) or exclude (`false`) the listed types and providers.",
				Required:            true,
			},
			"types": nonEmptyStringSet("Entity types to filter on."),
			"providers": schema.SetAttribute{
				MarkdownDescription: "Cloud providers to filter on: `AWS`, `GCP` or `AZURE`. Must contain at least one value if set.",
				ElementType:         types.StringType,
				Optional:            true,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(stringvalidator.OneOf("AWS", "GCP", "AZURE")),
				},
			},
		},
	}
	entityFilterAttributes["cql_filter"] = schema.SingleNestedAttribute{
		MarkdownDescription: "For `COMPOUND_FILTER` only: CQL query that the entities must also match.",
		Optional:            true,
		Attributes:          pluginCqlFilterAttributes(),
	}

	optionalNonEmptyString := func(description string) schema.StringAttribute {
		return schema.StringAttribute{
			MarkdownDescription: description,
			Optional:            true,
			Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
		}
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Plugin resource. A plugin is an HTML app that Cortex shows on its own page (`GLOBAL`) or on entity pages (`ENTITY`).",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Same as `tag`.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"tag": schema.StringAttribute{
				MarkdownDescription: "Unique identifier for the plugin. Changing it replaces the plugin.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Display name of the plugin.",
				Required:            true,
			},
			"blob": schema.StringAttribute{
				MarkdownDescription: "Source code of the plugin, as one HTML file. Use `file(\"${path.module}/plugin.html\")` to read it from a file. " +
					"It is marked sensitive so that plans do not print it; `blob_sha256` shows when it changes.",
				Required:   true,
				Sensitive:  true,
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"blob_sha256": schema.StringAttribute{
				MarkdownDescription: "SHA-256 of `blob`, in lowercase hex. Plans show it change when the blob changes. " +
					"It matches `sha256(...)`, `filesha256(...)` and `sha256sum`.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{pluginBlobSha256Modifier{}},
			},
			"minimum_role_required": schema.StringAttribute{
				MarkdownDescription: "Lowest role that can see the plugin: `VIEWER`, `USER`, `MANAGER`, `OWNER`, or the tag of a custom role.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"contexts": schema.ListNestedAttribute{
				MarkdownDescription: "Where the plugin appears.",
				Required:            true,
				Validators:          []validator.List{listvalidator.SizeAtLeast(1)},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							MarkdownDescription: "`GLOBAL` for a plugin with its own page, `ENTITY` for a plugin on entity pages.",
							Required:            true,
							Validators:          []validator.String{stringvalidator.OneOf(pluginContextGlobal, pluginContextEntity)},
						},
						"entity_filter": schema.SingleNestedAttribute{
							MarkdownDescription: "For `ENTITY` only: the entities whose pages show the plugin. Without a filter, the plugin is on every entity page.",
							Optional:            true,
							Attributes:          entityFilterAttributes,
						},
					},
				},
			},
			"is_draft": schema.BoolAttribute{
				MarkdownDescription: "Whether the plugin is a draft. Drafts are not generally available. Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"description": optionalNonEmptyString("Description of the plugin."),
			"icon_tag":    optionalNonEmptyString("Icon tag of the plugin."),
			"proxy_tag":   optionalNonEmptyString("Tag of the proxy that the plugin's requests go through."),
			"version":     optionalNonEmptyString("Version of the plugin."),
			"last_updated": schema.StringAttribute{
				MarkdownDescription: "When the plugin was last updated.",
				Computed:            true,
			},
		},
	}
}

// pluginBlobSha256Modifier plans blob_sha256 from the planned blob, so the plan shows the new hash instead of
// "(known after apply)". The hash is unknown while the blob is.
type pluginBlobSha256Modifier struct{}

func (m pluginBlobSha256Modifier) Description(_ context.Context) string {
	return "Sets the value to the SHA-256 of the planned blob."
}

func (m pluginBlobSha256Modifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m pluginBlobSha256Modifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.Plan.Raw.IsNull() {
		return // The resource is being destroyed.
	}
	var blob types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("blob"), &blob)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.PlanValue = blobSha256(blob)
}

/***********************************************************************************************************************
 * Validation
 **********************************************************************************************************************/

// pluginFilterFields lists, for each filter type, the optional attributes it accepts.
var pluginFilterFields = map[string]map[string]bool{
	pluginFilterCql:      {"category": true, "query": true, "cql_version": true},
	pluginFilterService:  {"entity_group_filter": true},
	pluginFilterDomain:   {"entity_group_filter": true},
	pluginFilterTeam:     {"entity_group_filter": true},
	pluginFilterResource: {"entity_group_filter": true, "type_filter": true},
	pluginFilterCompound: {"entity_group_filter": true, "type_filter": true, "cql_filter": true},
}

func (r *PluginResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var contexts types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("contexts"), &contexts)...)
	if resp.Diagnostics.HasError() || contexts.IsNull() || contexts.IsUnknown() {
		return
	}

	for i, element := range contexts.Elements() {
		pluginContext, ok := element.(types.Object)
		if !ok || pluginContext.IsNull() || pluginContext.IsUnknown() {
			continue
		}
		contextPath := path.Root("contexts").AtListIndex(i)
		contextType, _ := pluginContext.Attributes()["type"].(types.String)
		filter, _ := pluginContext.Attributes()["entity_filter"].(types.Object)
		if contextType.IsUnknown() || filter.IsNull() || filter.IsUnknown() {
			continue
		}
		if contextType.ValueString() == pluginContextGlobal {
			resp.Diagnostics.AddAttributeError(contextPath.AtName("entity_filter"), "Invalid Plugin Context",
				"`entity_filter` only applies to `ENTITY` contexts. Remove it from the `GLOBAL` context.")
			continue
		}
		validatePluginEntityFilter(filter, contextPath.AtName("entity_filter"), resp)
	}
}

func validatePluginEntityFilter(filter types.Object, filterPath path.Path, resp *resource.ValidateConfigResponse) {
	attributes := filter.Attributes()
	filterType, _ := attributes["type"].(types.String)
	if filterType.IsNull() || filterType.IsUnknown() {
		return
	}
	allowed, ok := pluginFilterFields[filterType.ValueString()]
	if !ok {
		return // The OneOf validator reports unknown types.
	}

	for name, value := range attributes {
		if name == "type" || allowed[name] || isNullAttr(value) {
			continue
		}
		resp.Diagnostics.AddAttributeError(filterPath.AtName(name), "Invalid Plugin Entity Filter",
			fmt.Sprintf("`%s` does not apply to a `%s` entity filter.", name, filterType.ValueString()))
	}

	if filterType.ValueString() == pluginFilterCql {
		for _, name := range []string{"category", "query"} {
			if attributes[name].IsNull() {
				resp.Diagnostics.AddAttributeError(filterPath.AtName(name), "Missing Plugin Entity Filter Attribute",
					fmt.Sprintf("A `CQL_FILTER` entity filter needs `%s`.", name))
			}
		}
	}
}

func isNullAttr(value attr.Value) bool {
	return value == nil || value.IsNull()
}

/***********************************************************************************************************************
 * Methods
 **********************************************************************************************************************/

func (r *PluginResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*cortex.HttpClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *http.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

func (r *PluginResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state PluginResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	plugin, err := r.client.Plugins().Get(ctx, state.Tag.ValueString(), true)
	if err != nil {
		if errors.Is(err, cortex.ApiErrorNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read plugin, got error: %s", err))
		return
	}

	// On import the state has only the tag, so there is no prior configuration to compare with.
	var prior *PluginResourceModel
	if state.Contexts != nil {
		prior = &state
	}
	var data PluginResourceModel
	data.FromApiModel(plugin, prior)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *PluginResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan PluginResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	plugin, err := r.client.Plugins().Create(ctx, plan.ToCreateRequest())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create plugin, got error: %s", err))
		return
	}

	var data PluginResourceModel
	data.FromApiModel(plugin, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *PluginResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan PluginResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	plugin, err := r.client.Plugins().Update(ctx, plan.Tag.ValueString(), plan.ToUpdateRequest())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update plugin, got error: %s", err))
		return
	}

	var data PluginResourceModel
	data.FromApiModel(plugin, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *PluginResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state PluginResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.Plugins().Delete(ctx, state.Tag.ValueString())
	if err != nil && !errors.Is(err, cortex.ApiErrorNotFound) {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete plugin, got error: %s", err))
	}
}

func (r *PluginResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("tag"), req, resp)
}
