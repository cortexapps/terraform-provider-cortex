# Import by the tag or ID of the secret. The Cortex API never returns the value, so the first apply after the import
# sends the value from the configuration: always for `value`, and for `value_wo` when the configuration sets
# `value_wo_version`.
terraform import cortex_secret_value.database_password database_password
