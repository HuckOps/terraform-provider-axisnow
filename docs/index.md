---
page_title: "AxisNow Provider"
subcategory: ""
description: |-
  Terraform provider for AxisNow tenant resources, using the AxisNow client API.
---

# AxisNow Provider

Manage resources in AxisNow through the AxisNow client API.

## Example Usage

```terraform
provider "axisnow" {
  # api_token may also be set through the AXISNOW_API_TOKEN environment variable.
  # api_token = "..."
}
```

## Authentication

The provider authenticates every request with a bearer token generated in the
AxisNow console. Provide the token through the `api_token` attribute or the
`AXISNOW_API_TOKEN` environment variable.

## Schema

### Optional

- `api_base_url` (String) Base URL of the AxisNow client API. Defaults to `https://api.axisnow.io/client/v1`.
- `api_token` (String, Sensitive) Bearer token used to authenticate against the AxisNow client API. May also be set through the AXISNOW_API_TOKEN environment variable.
