---
page_title: "axisnow_certificates Data Source - terraform-provider-axisnow"
subcategory: ""
description: |-
  Fetches certificates by uuid through the certificates filter endpoint.
---

# Data Source: axisnow_certificates

Fetches one or more certificates by uuid through the
`POST /certificates/filter` endpoint.

## Example Usage

```terraform
data "axisnow_certificates" "example" {
  certificate_uuids = ["e9618f70-a1d5-4b51-aac1-25f180b04cbb"]
}
```

## Schema

### Required

- `certificate_uuids` (List of String) UUIDs of the certificates to fetch.

### Read-Only

- `certificates` (List of Object) List of matching certificates. Each element carries the same attributes as the `axisnow_certificate` resource: `uuid`, `name`, `certificate`, `private_key` (always null, the API never returns private keys), `type` (`upload` or `application`), `domain` (null in filter results), `subject_names`, `issuer`, `subject`, `order_type`, `order_status`, `dcv_delegation`, `issue_time`, `expire_time`, `referenced_count`, `renewal_status`, `certificate_ecc`, `managed_by`, `external_ref`, `created_at` and `updated_at`.
