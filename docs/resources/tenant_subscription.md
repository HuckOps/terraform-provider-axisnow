---
page_title: "axisnow_tenant_subscription Resource - terraform-provider-axisnow"
subcategory: ""
description: |-
  Subscribes the tenant to a shared domain by share code.
---

# Resource: axisnow_tenant_subscription

Subscribes the tenant to a shared domain by share code. The API does not
expose a delete endpoint, so destroying this resource cancels the subscription
through a status update.

## Example Usage

```terraform
resource "axisnow_tenant_subscription" "example" {
  share_code = "SHARECODE1"
}
```

## Import

Import a subscription by its uuid.

```shell
terraform import axisnow_tenant_subscription.example "0d5b4f42-2b6a-4b6f-9a8f-4b9e2e5f1f4a"
```

## Schema

### Required

- `share_code` (String) Share code of the domain share to subscribe to. Changing this value forces replacement, as the API creates one subscription per share code.

### Optional

- `status` (String) Desired subscription status. Only `active` can be configured and `active` is used when omitted. The API may report other states such as `disabled` or `quota_suspended`, which show up as drift.

### Read-Only

- `created_at` (String) Creation timestamp of the subscription.
- `effective_peak_bandwidth_mbps` (Number) Effective peak bandwidth in Mbps. Null when the effective peak bandwidth mode is `unlimited`.
- `effective_peak_bandwidth_mode` (String) Effective peak bandwidth mode after inheritance, one of `unlimited` or `fixed`.
- `effective_quota_mb` (Number) Effective quota in megabytes. Null when the effective quota mode is `unlimited`.
- `effective_quota_mode` (String) Effective quota mode after inheritance, one of `unlimited` or `fixed`.
- `expire_at` (String) Expiration timestamp of the subscription, if any.
- `over_quota` (Boolean) Whether the subscription is over its quota.
- `peak_bandwidth_mode` (String) Configured peak bandwidth mode, one of `inherit`, `unlimited` or `fixed`.
- `quota_mode` (String) Configured quota mode, one of `inherit`, `unlimited` or `fixed`.
- `quota_period` (String) Quota period the usage refers to, in YYYY-MM format.
- `sharer_tenant_uuid` (String) UUID of the tenant sharing the domain.
- `subscription_cname_count` (Number) Number of CNAME records in the subscription.
- `subscription_domains` (List of Object) Domains bound to this subscription. (see below for nested schema)
- `subscription_eips_count` (Number) Number of Elastic IP addresses in the subscription.
- `subscription_private_eips_count` (Number) Number of private Elastic IP addresses in the subscription.
- `tenant_uuid` (String) UUID of the subscribing tenant.
- `transitioning` (Boolean) Whether the subscription is transitioning. The API clears this flag within 120 seconds.
- `updated_at` (String) Last update timestamp of the subscription.
- `used_bytes` (String) Bytes used by the subscription. Returned by the API as a string encoding of an integer.
- `usage_updated_at` (String) Timestamp of the last usage update.
- `uuid` (String) UUID of the subscription.

<a id="nestedblock--subscription_domains"></a>

### Nested Schema for `subscription_domains`

Read-Only:

- `created_at` (String) Creation timestamp of the domain subscription.
- `dns_domain_uuid` (String) UUID of the DNS domain.
- `dns_provider_type` (String) Type of the DNS provider, if any.
- `dns_provider_uuid` (String) UUID of the DNS provider, if any.
- `expire_at` (String) Expiration timestamp of the domain subscription, if any.
- `share_code` (String) Share code the domain belongs to.
- `share_subscription_uuid` (String) UUID of the share subscription this domain belongs to.
- `sharer_tenant_uuid` (String) UUID of the tenant sharing the domain.
- `status` (String) Status of the domain subscription.
- `tenant_uuid` (String) UUID of the subscribing tenant.
- `updated_at` (String) Last update timestamp of the domain subscription.
- `uuid` (String) UUID of the subscription domain.
