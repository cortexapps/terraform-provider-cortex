# A plugin with its own page in Cortex.
resource "cortex_plugin" "status_page" {
  tag                   = "status-page"
  name                  = "Status Page"
  description           = "Shows the status of our vendors."
  minimum_role_required = "VIEWER"

  # Usually read from a file: blob = file("${path.module}/status-page.html")
  blob = <<-EOT
    <html>
      <body>
        <h1>Status Page</h1>
      </body>
    </html>
  EOT

  contexts = [
    { type = "GLOBAL" }
  ]
}

# A plugin on the pages of some services and AWS resources.
resource "cortex_plugin" "deployments" {
  tag                   = "deployments"
  name                  = "Deployments"
  minimum_role_required = "USER"
  is_draft              = true
  version               = "1.2.0"
  blob                  = file("${path.module}/deployments.html")

  contexts = [
    {
      type = "ENTITY"
      entity_filter = {
        type     = "CQL_FILTER"
        category = "Service"
        query    = "ownership != null"
      }
    },
    {
      type = "ENTITY"
      entity_filter = {
        type = "RESOURCE_FILTER"
        entity_group_filter = {
          entity_groups = ["platform"]
        }
        type_filter = {
          include   = true
          providers = ["AWS"]
        }
      }
    }
  ]
}
