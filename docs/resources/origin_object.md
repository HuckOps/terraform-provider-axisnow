---
page_title: "axisnow_origin_object Resource - terraform-provider-axisnow"
subcategory: ""
description: |-
  Defines an origin object: a load balancing cluster of origin servers.
---

# Resource: axisnow_origin_object

Defines an origin object: a load balancing cluster of origin servers with
optional DNS resolution, health checks and ownership metadata. Updates apply
the full configuration, and optional sections that are removed from the
configuration are reset to their defaults on the API side.

## Example Usage

```terraform
resource "axisnow_origin_object" "example" {
  name      = "example-origin"
  algorithm = "weight_round_robin"

  primary_cluster = [
    { ip = "1.2.3.4", weight = 5 },
    { ip = "origin.example.com", weight = 1 },
  ]

  backup_cluster = [
    { ip = "backup.example.com", weight = 3 },
  ]

  dns_resolver_mode    = "customized"
  dns_resolver_servers = ["udp://8.8.8.8:53"]

  health_check = {
    down_time = 30

    passive = {
      window    = 60
      max_fails = 5
    }

    active = {
      protocol = "tcp"
      port     = 443
    }
  }
}
```

## Import

Import an origin object by its uuid.

```shell
terraform import axisnow_origin_object.example "17c13665-9f30-4498-8494-6cb3fe324bfb"
```

## Schema

### Required

- `algorithm` (String) Load balancing algorithm, one of `ip_hash`, `weight_round_robin`, `weight_least_connections` or `ewma`.
- `name` (String) Name of the origin object, up to 50 characters.
- `primary_cluster` (List of Object) Primary cluster of origin servers, at least one server. (see below for nested schema)

### Optional

- `backup_cluster` (List of Object) Backup cluster of origin servers. Removing the attribute clears the backup cluster. (see below for nested schema)
- `description` (String) Description of the origin object, up to 255 characters.
- `dns_resolver_mode` (String) DNS resolver mode, one of `system` (default), `gateway` or `customized`. Removing the attribute resets the resolver to `system`.
- `dns_resolver_servers` (List of String) DNS server addresses in `udp://host:port` format. Required when `dns_resolver_mode` is `customized`.
- `external_ref` (String) UUID of the corresponding object on the managing platform, lowercase. Setting an empty string clears the value; removing the attribute keeps the current value.
- `health_check` (Object) Health check configuration. Removing the attribute disables both active and passive checks. (see below for nested schema)
- `managed_by` (String) Identifier of the external platform that manages this origin object. Setting an empty string clears the value; removing the attribute keeps the current value.

### Read-Only

- `created_at` (String) Creation timestamp of the origin object.
- `referenced_count` (Number) Number of times the origin object is referenced by other resources.
- `updated_at` (String) Last update timestamp of the origin object.
- `uuid` (String) UUID of the origin object.
- `version` (Number) Revision number assigned by the API. Absent from filter results.

<a id="nestedatt--primary_cluster"></a>

### Nested Schema for `primary_cluster`

Required:

- `ip` (String) IPv4, IPv6 address or domain of the origin server.
- `weight` (Number) Weight of the server in the cluster, between 1 and 100. The API rejects requests without an explicit weight despite documenting a default of 1.

The `backup_cluster` block uses the same schema.

<a id="nestedobj--health_check"></a>

### Nested Schema for `health_check`

Optional:

- `down_time` (Number) Seconds an unhealthy server stays out of the pool, between 1 and 3600.
- `passive` (Object) Passive health check. Presenting the block enables it. `window` (Number, 1-3600, default 120), `max_fails` (Number, 1-1000, default 10).
- `active` (Object) Active health check. Presenting the block enables it. Required: `protocol` (String, only `tcp`), `port` (Number, 1-65535). Optional: `timeout` (1-60, default 10), `interval` (5-30, default 10), `fall` (1-100, default 3), `rise` (1-100, default 3).
