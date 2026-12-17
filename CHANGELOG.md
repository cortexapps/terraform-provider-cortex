Changelog for the Cortex terraform provider.

## Unreleased
* Add `cortex_plugin` resource to manage Cortex plugins: the HTML source, where the plugin appears (globally or on entity pages that match an entity filter), the minimum role, and draft status. The HTML source is sensitive, so plans show its SHA-256 (`blob_sha256`) instead of the HTML.
* Add `cortex_secret` and `cortex_secret_value` resources to manage Cortex secrets. `cortex_secret` manages the tag and name and creates the secret with an empty value; `cortex_secret_value` sets the value. The value goes in `value`, which is stored in the state, or in the write-only `value_wo`, which accepts ephemeral values and is never stored in the plan or state (Terraform 1.11 or later). Change `value_wo_version` to send a new `value_wo`. Destroying `cortex_secret_value` sets the value back to an empty string.
* `cortex_catalog_entity`: an update no longer deletes a Slack channel's `id` and `description` or a link's `description` that were set outside Terraform, also with `ignore_changes = [slack, links]`. The provider dropped these fields when it read the entity, and an update writes the whole descriptor back. `slack.channels` now accepts `id` and `description`, and `name` is optional: a channel needs `id`, `name`, or both. `links` now accepts `description`. These attributes can't be empty strings, so a channel with `name = ""` is now a validation error instead of an empty channel. If you set these fields outside Terraform and don't ignore changes to them, the next plan shows their removal; add them to your configuration to keep them.
* `cortex_catalog_entity`: a Slack channel without `notifications_enabled` no longer fails the apply with "Provider produced inconsistent result after apply". The attribute now defaults to `false`.
* `cortex_entity_relationship`: an apply no longer fails with "Provider produced inconsistent result after apply" when Cortex takes more than 3 seconds to show changed destinations. The provider now waits up to 15 seconds. If Cortex still shows the old destinations, the apply succeeds with a warning and keeps the applied destinations in state.
* The provider is built with Go 1.26.10. Its TLS checks now reject certificate chains through the eight compromised eMudhra intermediate CAs, also when the system trust store still has their roots.
* Add `cortex_integration_configuration` resource to manage integration configurations for Datadog, GitLab, Harness, incident.io, Jira, PagerDuty, and Rootly.
* `cortex_integration_configuration`: removing the Datadog `custom_subdomain` now updates the configuration in place instead of replacing it.
* `cortex_integration_configuration`: a change of the GitLab `host` now updates the configuration in place instead of replacing it. Removing `host` still replaces the configuration. This needs a Cortex version that applies the GitLab host on update; with an older version, the apply of a host change fails with an inconsistent result.
* `cortex_catalog_entity`: reading an entity no longer crashes the provider when its Datadog monitors are stored as objects (`- id: 123`). A monitor with an `alias` is now an error, because the provider cannot store the alias.
* `cortex_catalog_entity`: these `static_analysis` configurations no longer fail the apply with "Provider produced inconsistent result after apply": an empty `static_analysis` or `mend` block, an empty Mend ID list, a `static_analysis` block without `mend`, and a `veracode` block without `sandboxes`. Reads no longer crash the provider for a `mend` block with only one ID list, numeric or null Mend IDs or Veracode application names, or a `veracode` block without `application_names`.
* `cortex_catalog_entity`: when an entity is deleted outside Terraform, the plan now creates it again instead of failing with "not found". Read adds a warning, because the API also answers "not found" for an entity that the token cannot see.

## 0.5.0

### Breaking Changes
* **Scorecard Filter V2**: Migrated scorecard `filter` to new V2 format
  - **REMOVED**: `category` field (use `types.include`/`types.exclude` instead)
  - **ADDED**: `types` object with `include` and `exclude` string sets for filtering by entity types
  - **ADDED**: `groups` object with `include` and `exclude` string sets for filtering by entity groups
  - **CHANGED**: `query` field remains but works with the new filter structure
  - Migration example:
    ```hcl
    # Old (V1) - DEPRECATED
    filter = {
      category = "SERVICE"
      query    = "description != null"
    }

    # New (V2) - Required
    filter = {
      types = {
        include = ["service"]
      }
      query = "description != null"
    }
    ```

## 0.4.7
* Updates to `cortex_catalog_entity` resource to force resource recreation when the type is changed.

## 0.4.6
* Version bump in Makefile

## 0.4.5
* Fix acceptance tests
* Enhance team data source to return team members and slack channels
* Fix readme provider source and version pinning
* Bump github.com/life4/genesis from 1.8.1 to 1.10.2

## 0.4.4
* Fix for broken integration test
* Add support for an Open API specification to be associated with an Entity

## 0.4.3
* Remove category usage in tests, add deprecation for scorecard category field
* Make `draft` optional for scorecards
* Update test requirements for PRs and `main` branch
* Fix CI Suite, support CircleCI stanza for catalog entities
* Move CI suite to Terraform 1.10

## 0.4.2
* Fixes `cortex_scorecard` resource so that `rules` are a set. Order doesn't matter.

## 0.4.1
* Fixes `cortex_scorecard` resource so that `description` and `filter` fields can be computed from provider response

## 0.4.0
* Deprecate `x-cortex-parents` and use `x-cortex-parents` instead
* Bump Go version 1.20 -> 1.22

## 0.3.1
* Fix serialization for `git` / `sonarqube` / `codecov`
* Make owner type case insensitive

## 0.3.1-alpha.1
* Fix build

## 0.3.0
* Repackage for Terraform registry publishing
* Don't fail cortex_catalog_entity on linter warnings
* Don't fail on cortex_catalog_entity deletion empty response

## 0.2.2

* Add `x-cortex-launch-darkly` support

## 0.2.1

* Add the ability to pass `role` in `x-cortex-team.members` attributes
* Add `x-cortex-coralogix` support
* Add `x-cortex-k8s` support

## 0.2.0

* Re-license to MIT
* Add support for `owner` and `flag` attributes on `code_cov` block
* Add support for `x-cortex-microsoft-teams`
* Bump `hashicorp/terraform-plugin-sdk/v2` from 2.28 to 2.29
* Bump `hashicorp/terraform-plugin-testing` from 1.4.0 to 1.5.1
* Bump `hashicorp/terraform-plugin-go` from 0.18 to 0.19
* Bump `hashicorp/terraform-plugin-framework` from 1.3.5 to 1.4.0
* Add `x-cortex-servicenow` support for ServiceNow integration
* Bump `hashicorp/terraform-plugin-framework-validators` from 0.11 to 0.12
* Bump `life4/genesis` from 1.7 to 1.8.1

## 0.1.11

* Handle null description values on catalog entity dependencies 
* Adjustments to NewRelic APM to allow for multiple applications
* Bump `life4/genesis` from 1.4 to 1.7
* Better handling of empty values of Description fields across models
* Catalog Entities: Fast fail during errors if issue in parsing tf configuration occurs

## 0.1.10

* Fix casting issue with int values in prometheus SLOs

## 0.1.9

* Fix detection mechanism for `cortex_catalog_entity_custom_data` and complex data types

## 0.1.8

* Add Buildkite support for Catalog Entities
* Add support for `x-cortex-slack` on catalog entities

## 0.1.7

* Add `domain_parents` support to catalog entities
* Add `cortex_scorecard` data source for retrieving scorecards
* Add `cortex_scorecard` resource for managing cortex scorecards
* Add `cortex_resource_definition` data source for retrieving resource definitions
* Add `cortex_catalog_entity_custom_data` data source for retrieving scoped custom data on catalog entities
* Add `cortex_catalog_entity_custom_data` resource for managing scoped custom data on catalog entities

## 0.1.6

* Full resource definition support

## 0.1.5

* Fix provider null issue when a domain is created with no children

## 0.1.4

* Fix issue with duplicated query params in parallel subsequent requests in cortex client

## 0.1.2

* Fix issue with XMatters null type being omitted in state cases when not used

## 0.1.1

* Omit `defaultJql` from JIRA issue management when empty

## 0.1.0

* Add `children` support for Domain Catalog Entities
* Add `xmatters` support for OnCall for Catalog Entities
* Add `wiz` support for Catalog Entities
* Add `firehydrant` support for Catalog Entities
* Add the ability to ignore metadata on a Catalog Entity, allowing it to be managed via API instead

## 0.0.10

* Better handle empty values for description and type on Catalog Entities

## 0.0.9

* Add ability to manage custom resources
 
## 0.0.8

* Fix issue with empty metadata responses on x-cortex-dependency entities

## 0.0.7

* Fix issue where `sumo_logic` was improperly required for `slos` block

## 0.0.6

* Fix issue with owners and notificationsEnabled parsing in every type unnecessarily

## 0.0.1

* Initial release
