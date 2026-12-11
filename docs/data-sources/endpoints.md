---
page_title: "axisnow_endpoints Data Source - terraform-provider-axisnow"
subcategory: ""
description: |-
  Fetches endpoints by uuid through the endpoints filter endpoint.
---

# Data Source: axisnow_endpoints

Fetches one or more endpoints by uuid through the
`POST /endpoints/entities/filter` endpoint.

## Example Usage

```terraform
data "axisnow_endpoints" "example" {
  endpoint_uuids = ["5c2cd4d0-74f5-4dc0-a25c-272085edb908"]
}
```

## Schema

### Required

- `endpoint_uuids` (List of String) UUIDs of the endpoints to fetch.

### Read-Only

- `endpoints` (List of Object) List of matching endpoints. Each element carries the same attributes as the `axisnow_endpoint` resource: `uuid`, `name`, `description`, `type` (`http` or `tcp`), `conf` (with `client_address`, `listen`, `origin`, `routes` and `proxy`), `version`, `referenced_count`, `cert_status`, `managed_by`, `external_ref`, `created_at` and `updated_at`.
