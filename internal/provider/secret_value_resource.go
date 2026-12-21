package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/cortexapps/terraform-provider-cortex/internal/cortex"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &SecretValueResource{}
var _ resource.ResourceWithImportState = &SecretValueResource{}
var _ resource.ResourceWithConfigValidators = &SecretValueResource{}
var _ resource.ResourceWithModifyPlan = &SecretValueResource{}

func NewSecretValueResource() resource.Resource {
	return &SecretValueResource{}
}

/***********************************************************************************************************************
 * Types
 **********************************************************************************************************************/

// SecretValueResource manages the value of a secret that cortex_secret manages.
type SecretValueResource struct {
	client *cortex.HttpClient
}

/***********************************************************************************************************************
 * Schema
 **********************************************************************************************************************/

func (r *SecretValueResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret_value"
}

func (r *SecretValueResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Value of a secret, usually one that `cortex_secret` manages. Set the value with exactly " +
			"one of `value` and `value_wo`. Use one `cortex_secret_value` per secret.\n\n" +
			"`value_wo` is write-only: Terraform does not store it in the plan or state, and it accepts ephemeral " +
			"values, such as an ephemeral input variable or an ephemeral resource. It needs Terraform 1.11 or later. " +
			"Because Terraform cannot compare a write-only value with the previous one, a change of `value_wo` " +
			"alone does nothing: change `value_wo_version` to send the new value.\n\n" +
			"`value` is stored in the state as a sensitive value.\n\n" +
			"Destroying this resource sets the value of the secret to an empty string; it does not delete the secret. " +
			"The Cortex API never returns the value, so Terraform cannot detect a value changed outside Terraform.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Identifier that Cortex generates for the secret. Same as `cortex_secret.id`.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"secret_id": schema.StringAttribute{
				MarkdownDescription: "ID or tag of the secret, for example `cortex_secret.example.id`. A change to " +
					"another secret replaces this resource; a change between the ID and the tag of the same secret does not.",
				Required:   true,
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"value": schema.StringAttribute{
				MarkdownDescription: "Value of the secret. Stored in the state. Conflicts with `value_wo`; use " +
					"`value_wo` to keep the value out of the state.",
				Optional:   true,
				Sensitive:  true,
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"value_wo": schema.StringAttribute{
				MarkdownDescription: "Write-only value of the secret. Not stored in the plan or state, and accepts " +
					"ephemeral values. Requires Terraform 1.11 or later. Terraform sends it when it creates this resource " +
					"and when `value_wo_version` changes. Conflicts with `value`.",
				Optional:   true,
				Sensitive:  true,
				WriteOnly:  true,
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"value_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Version of `value_wo`. Change it, for example increment it, to send the current " +
					"`value_wo` to Cortex. Requires `value_wo`.",
				Optional: true,
				Validators: []validator.Int64{
					int64validator.AlsoRequires(path.MatchRoot("value_wo")),
				},
			},
		},
	}
}

func (r *SecretValueResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(path.MatchRoot("value"), path.MatchRoot("value_wo")),
	}
}

// ModifyPlan replaces the resource when secret_id points to another secret. It resolves the new secret_id, so that a
// switch between the tag and the ID of the same secret updates in place.
func (r *SecretValueResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var plan, state SecretValueResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || plan.SecretID.Equal(state.SecretID) {
		return
	}

	if plan.SecretID.IsUnknown() {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("secret_id"))
		return
	}

	secret, err := r.client.Secrets().Get(ctx, plan.SecretID.ValueString())
	if err != nil && !errors.Is(err, cortex.ApiErrorNotFound) {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read secret, got error: %s", err))
		return
	}
	if err != nil || secret.ID != state.ID.ValueString() {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("secret_id"))
	}
}

/***********************************************************************************************************************
 * Methods
 **********************************************************************************************************************/

func (r *SecretValueResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// writeOnlyValue reads value_wo from the configuration, the only place that holds write-only values.
func writeOnlyValue(ctx context.Context, config tfsdk.Config, diags *diag.Diagnostics) string {
	var value types.String
	diags.Append(config.GetAttribute(ctx, path.Root("value_wo"), &value)...)
	return value.ValueString()
}

func (r *SecretValueResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data SecretValueResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// After an import, only secret_id is known.
	tagOrId := data.ID.ValueString()
	if tagOrId == "" {
		tagOrId = data.SecretID.ValueString()
	}

	// The API never returns the value, so Read only checks that the secret still exists.
	secret, err := r.client.Secrets().Get(ctx, tagOrId)
	if err != nil {
		if errors.Is(err, cortex.ApiErrorNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read secret, got error: %s", err))
		return
	}

	data.ID = types.StringValue(secret.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SecretValueResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data SecretValueResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	value := data.Value.ValueString()
	if data.Value.IsNull() {
		value = writeOnlyValue(ctx, req.Config, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	secret, err := r.setValue(ctx, data.SecretID.ValueString(), value)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to set secret value, got error: %s", err))
		return
	}

	data.ID = types.StringValue(secret.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SecretValueResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state SecretValueResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Only send a value that Terraform knows changed.
	var value *string
	switch {
	case !plan.Value.IsNull():
		if !plan.Value.Equal(state.Value) {
			v := plan.Value.ValueString()
			value = &v
		}
	// A new value_wo_version, or a switch from value to value_wo.
	case !plan.ValueWoVersion.Equal(state.ValueWoVersion) || !state.Value.IsNull():
		v := writeOnlyValue(ctx, req.Config, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}
		value = &v
	}

	plan.ID = state.ID
	if value != nil {
		secret, err := r.setValue(ctx, state.ID.ValueString(), *value)
		if err != nil {
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to set secret value, got error: %s", err))
			return
		}
		plan.ID = types.StringValue(secret.ID)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete sets the value to an empty string. The secret itself belongs to cortex_secret.
func (r *SecretValueResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data SecretValueResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.setValue(ctx, data.ID.ValueString(), "")
	if err != nil && !errors.Is(err, cortex.ApiErrorNotFound) {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to clear secret value, got error: %s", err))
	}
}

// setValue sends the current name with the value, because a PUT without a name clears the name of the secret.
func (r *SecretValueResource) setValue(ctx context.Context, tagOrId string, value string) (cortex.Secret, error) {
	secret, err := r.client.Secrets().Get(ctx, tagOrId)
	if err != nil {
		return secret, err
	}
	return r.client.Secrets().Update(ctx, secret.ID, cortex.UpdateSecretRequest{Name: secret.Name, Secret: &value})
}

// ImportState accepts the tag or the ID of the secret. The import cannot read the value, so the first apply after the
// import sends the value from the configuration: always for `value`, and for `value_wo` when the configuration sets
// `value_wo_version`.
func (r *SecretValueResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("secret_id"), req, resp)
}
