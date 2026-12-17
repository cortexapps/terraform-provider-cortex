package provider

import (
	"github.com/cortexapps/terraform-provider-cortex/internal/cortex"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

/***********************************************************************************************************************
 * Models
 **********************************************************************************************************************/

// SecretResourceModel describes the cortex_secret resource data model.
type SecretResourceModel struct {
	ID   types.String `tfsdk:"id"`
	Tag  types.String `tfsdk:"tag"`
	Name types.String `tfsdk:"name"`
}

func (o *SecretResourceModel) FromApiModel(secret cortex.Secret) {
	o.ID = types.StringValue(secret.ID)
	o.Tag = types.StringValue(secret.Tag)
	o.Name = types.StringValue(secret.Name)
}

// SecretValueResourceModel describes the cortex_secret_value resource data model.
type SecretValueResourceModel struct {
	ID             types.String `tfsdk:"id"`
	SecretID       types.String `tfsdk:"secret_id"`
	Value          types.String `tfsdk:"value"`
	ValueWo        types.String `tfsdk:"value_wo"`
	ValueWoVersion types.Int64  `tfsdk:"value_wo_version"`
}
