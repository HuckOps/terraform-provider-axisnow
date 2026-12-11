---
page_title: "axisnow_endpoint Resource - terraform-provider-axisnow"
subcategory: ""
description: |-
  Manages an endpoint: the client facing entry point of a service.
---

# Resource: axisnow_endpoint

Manages an endpoint: the client facing entry point of a service. HTTP
endpoints serve a domain and forward traffic through a standard origin or path
based routes; TCP endpoints proxy one or more ports. Origin addresses
reference an Origin Address Object managed by `axisnow_origin_object` — the
platform resolves direct IP addresses into such objects, so referencing them
directly is the drift-free form. Updates replace the whole configuration;
changing the type replaces the endpoint.

Each client facing address can only be bound to one endpoint across the
tenant.

## Example Usage

```terraform
resource "axisnow_endpoint" "example" {
  name = "example-endpoint"
  type = "http"

  conf = {
    client_address = {
      address = ["www.example.com"]
    }
    listen = {
      http_ports  = ["80"]
      https_ports = ["443"]
    }
    origin = {
      object_uuid = axisnow_origin_object.example.uuid
      protocol    = "http"
      port        = 8080
    }
  }
}
```

TCP endpoint:

```terraform
resource "axisnow_endpoint" "example_tcp" {
  name = "example-endpoint-tcp"
  type = "tcp"

  conf = {
    client_address = {
      address = ["tcp.example.com"]
    }
    proxy = [
      {
        tcp_ports = ["16666"]
        origin = {
          object_uuid = axisnow_origin_object.example.uuid
          port        = 7000
        }
      },
    ]
  }
}
```

## Import

Import an endpoint by its uuid.

```shell
terraform import axisnow_endpoint.example "5c2cd4d0-74f5-4dc0-a25c-272085edb908"
```

## Schema

### Required

- `conf` (Object) Endpoint configuration. HTTP endpoints require exactly one of `origin` or `routes`; TCP endpoints require `proxy`. (see below for nested schema)
- `type` (String) Type of the endpoint, `http` or `tcp`. Changing the type replaces the endpoint.

### Optional

- `description` (String) Description of the endpoint, up to 255 characters. Setting an empty string clears the value; removing the attribute keeps the current value.
- `external_ref` (String) UUID of the corresponding object on the managing platform, lowercase. Setting an empty string clears the value; removing the attribute keeps the current value.
- `managed_by` (String) Identifier of the external platform that manages this endpoint. Setting an empty string clears the value; removing the attribute keeps the current value.
- `name` (String) Name of the endpoint, up to 50 characters. The server derives a name when omitted.

### Read-Only

- `cert_status` (String) Certificate status of an HTTP endpoint, such as `awaiting_issuance`, `issued` or `failed`; null for TCP endpoints and when the endpoint uses an alias object.
- `created_at` (String) Creation timestamp of the endpoint.
- `referenced_count` (Number) Number of times the endpoint is referenced by other resources.
- `updated_at` (String) Last update timestamp of the endpoint.
- `uuid` (String) UUID of the endpoint.
- `version` (Number) Revision number assigned by the API. Absent from filter results.

<a id="nestedatt--conf"></a>

### Nested Schema for `conf`

Required:

- `client_address` (Object) Address clients use to reach the endpoint: an FQDN, wildcard domain, IPv4/IPv6 address or CIDR for HTTP endpoints; an FQDN or IP address for TCP endpoints. At most one entry. (see below)

Optional:

- `listen` (Object) Ports the edge listens on for HTTP endpoints. Defaults to HTTP 80 and HTTPS 443; the defaults are stored in state. Removing the attribute keeps the current ports, set them explicitly to reset to the defaults.
- `origin` (Object) Standard origin of an HTTP endpoint: all traffic is forwarded to it. Conflicts with `routes`.
- `proxy` (List of Object) Proxy rules of a TCP endpoint, one per forwarded port group.
- `routes` (List of Object) Path based routing rules of an HTTP endpoint, evaluated in order. Conflicts with `origin`.

`client_address`:

- `address` (List of String) Client facing address, at most one entry. (Required)
- `address_domain_verification_uuids` (List of String) Per-address domain verification record uuids, index-aligned with `address`. (Read-Only)
- `address_verify_statuses` (List of String) Per-address domain ownership verification status. (Read-Only)

`listen`:

- `http_ports` (List of String) HTTP listen port numbers.
- `https_ports` (List of String) HTTPS listen port numbers.

`origin` and each route/proxy `origin`:

- `object_uuid` (String) UUID of the Origin Address Object to forward to, for example from `axisnow_origin_object`. (Required)
- `protocol` (String) Protocol towards the origin, `http`, `https` or `follow`. Only used by HTTP endpoints. (Optional)
- `host` (String) Host header to send to the origin. Only used by HTTP endpoints. (Optional)
- `port` (Number) Port to reach the origin on; `0` follows the protocol default. Only used by TCP endpoints. (Optional)
- `path` (String) Path prefix prepended to the forwarded request path. Only used by HTTP endpoints. (Optional)

Each route additionally: `path` (String, Required) request path pattern, `ports` (List of String, Optional) ports within the listen ports. Each proxy rule additionally: `tcp_ports` (List of String, Required) client facing TCP port numbers.
