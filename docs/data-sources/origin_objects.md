---
page_title: "axisnow_origin_objects Data Source - terraform-provider-axisnow"
subcategory: ""
description: |-
  Fetches origin objects by uuid through the origin objects filter endpoint.
---

# Data Source: axisnow_origin_objects

Fetches one or more origin objects by uuid through the
`POST /endpoints/origin_objects/filter` endpoint.

## Example Usage

```terraform
data "axisnow_origin_objects" "example" {
  object_uuids = ["17c13665-9f30-4498-8494-6cb3fe324bfb"]
}
```

## Schema

### Required

- `object_uuids` (List of String) UUIDs of the origin objects to fetch.

### Read-Only

- `origin_objects` (List of Object) List of matching origin objects. Each element carries the same attributes as the `axisnow_origin_object` resource: `uuid`, `name`, `description`, `version` (null in filter results), `referenced_count`, `algorithm`, `managed_by`, `external_ref`, `dns_resolver_mode`, `dns_resolver_servers`, `primary_cluster`, `backup_cluster`, `health_check` (with `passive` and `active` sub-blocks, null when disabled), `created_at` and `updated_at`.
