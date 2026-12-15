# Creates the secret with an empty value. Set the value with cortex_secret_value.
resource "cortex_secret" "database_password" {
  tag  = "database_password"
  name = "Database password"
}
