resource "cortex_secret" "database_password" {
  tag  = "database_password"
  name = "Database password"
}

# An ephemeral variable is never stored in the plan or state. It can only be passed to a write-only attribute such as
# value_wo, which needs Terraform 1.11 or later.
variable "database_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "cortex_secret_value" "database_password" {
  secret_id = cortex_secret.database_password.id
  value_wo  = var.database_password

  # Terraform cannot see a change of value_wo. Increment the version to send a new value to Cortex.
  value_wo_version = 1
}

# value is stored in the state as a sensitive value.
variable "webhook_token" {
  type      = string
  sensitive = true
}

resource "cortex_secret" "webhook_token" {
  tag  = "webhook_token"
  name = "Webhook token"
}

resource "cortex_secret_value" "webhook_token" {
  secret_id = cortex_secret.webhook_token.id
  value     = var.webhook_token
}
