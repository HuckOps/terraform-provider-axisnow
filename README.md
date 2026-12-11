# AxisNow Terraform Provider

The AxisNow provider lets you manage [AxisNow](https://www.axisnow.io) tenant
resources with [Terraform](https://www.terraform.io): subscriptions, origin
objects, certificates and endpoints, using the AxisNow client API.

## Requirements

- [Terraform](https://developer.hashicorp.com/terraform/downloads) >= 1.0
- An AxisNow API token (from the AxisNow console)

## Using the provider

```terraform
terraform {
  required_providers {
    axisnow = {
      source  = "HuckOps/axisnow"
    }
  }
}

provider "axisnow" {
  # api_token can also be provided via the AXISNOW_API_TOKEN environment variable
  api_token = var.axisnow_api_token
}
```

## Example: origin, certificate and endpoint

```terraform
resource "axisnow_origin_object" "example" {
  name      = "example-origin"
  algorithm = "weight_round_robin"

  primary_cluster = [
    {
      ip     = "10.0.0.1"
      weight = 100
    },
  ]
}

resource "axisnow_certificate" "example" {
  name        = "example-cert"
  certificate = file("${path.module}/cert.pem")
  private_key = file("${path.module}/cert-key.pem")
}

# Apply for a certificate instead of uploading one:
# the required CNAME record is exposed through dcv_delegation.
resource "axisnow_certificate" "example_application" {
  domain = "example.com"
}

resource "axisnow_endpoint" "example" {
  name = "example-endpoint"
  type = "http"

  conf = {
    client_address = {
      address = ["www.example.com"]
    }
    origin = {
      object_uuid = axisnow_origin_object.example.uuid
      protocol    = "http"
      port        = 8080
    }
  }
}
```

See the [documentation index](docs/index.md) and the resource guides under
`docs/resources` for the full schema of each resource.

## Developing

```shell
make build   # builds terraform-provider-axisnow into the repository root
make test    # runs the unit tests
```

The `test/` directory holds a local development environment used against a
live AxisNow tenant; it is not part of the release.

## Releasing

Push a `v*` tag; [goreleaser](https://goreleaser.com) builds the binaries
through the `release.yml` workflow, which is what the Terraform Registry
serves.

## License

[MPL-2.0](LICENSE)
