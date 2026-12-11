---
page_title: "axisnow_certificate Resource - terraform-provider-axisnow"
subcategory: ""
description: |-
  Manages an X.509 certificate, either uploaded with its private key or applied for through the platform.
---

# Resource: axisnow_certificate

Manages an X.509 certificate, either uploaded with its private key or applied
for through the platform. For an upload the API parses the PEM content and
derives the domains, issuer, subject and validity period from the certificate.
For an application the platform starts a DNS validation order; the required
CNAME record is exposed through `dcv_delegation` and can be created with
another Terraform provider, after which the platform issues the certificate.
Updates apply the changed attributes only; uploaded certificate content is
replaced in place, keeping the uuid and every reference to it. Changing the
requested domain replaces the certificate.

## Example Usage

Upload a certificate:

```terraform
resource "axisnow_certificate" "example" {
  name        = "example-cert"
  certificate = file("${path.module}/cert.pem")
  private_key = file("${path.module}/cert-key.pem")

  managed_by   = "multicdn-a"
  external_ref = "3f2b8c1e-5d4a-4b6f-9e21-7c0d8a9b1e34"
}
```

Apply for a certificate, creating the validation record with your DNS
provider of choice:

```terraform
resource "axisnow_certificate" "example_application" {
  domain = "example.com"
}

# Example with a DNS provider: create the CNAME the platform expects.
resource "some_dns_provider_record" "example_dcv" {
  zone   = "example.com"
  name   = axisnow_certificate.example_application.dcv_delegation.cname
  type   = "CNAME"
  target = axisnow_certificate.example_application.dcv_delegation.cname_target
}
```

## Import

Import a certificate by its uuid. The private key is not returned by the API,
so after importing an uploaded certificate, apply once with the private key in
the configuration to store it in state.

```shell
terraform import axisnow_certificate.example "e9618f70-a1d5-4b51-aac1-25f180b04cbb"
```

## Schema

### Optional

- `certificate` (String) PEM content of the certificate, including intermediate certificates. Required for an upload and forbidden for an application.
- `domain` (String) Domains to apply the certificate for, multiple domains separated by commas. Required for an application and forbidden for an upload. Changing the domain replaces the certificate.
- `external_ref` (String) UUID of the corresponding object on the managing platform, lowercase. Setting an empty string clears the value; removing the attribute keeps the current value.
- `managed_by` (String) Identifier of the external platform that manages this certificate. Setting an empty string clears the value; removing the attribute keeps the current value.
- `name` (String) Custom name of the certificate. Required for an upload; for an application the server derives the name from the requested domain.
- `private_key` (String, Sensitive) PEM content of the private key. Required for an upload, forbidden for an application, never returned by the API.

### Read-Only

- `certificate_ecc` (String) PEM content of the ECC certificate, when one was issued alongside the primary certificate.
- `created_at` (String) Creation timestamp of the certificate.
- `dcv_delegation` (Object) DNS validation record of an application certificate: create a CNAME from `cname` to `cname_target` on the domain's DNS to complete the validation. Null for uploads and while no record exists yet. (see below for nested schema)
- `expire_time` (Number) End of the validity period, as a unix timestamp. Null while the application is pending or failed.
- `issue_time` (Number) Start of the validity period, as a unix timestamp. Null while the application is pending or failed.
- `order_status` (String) Order status of the certificate, one of `pending`, `success` or `failed` for an application, null for an upload.
- `order_type` (String) Order type of the certificate, `auto` or `manual` for an application, null for an upload.
- `referenced_count` (Number) Number of times the certificate is referenced by policy rules.
- `renewal_status` (String) Renewal status evaluated by the platform, one of `waiting`, `renewing`, `failed`, `unneeded`, `superseded` or `unsupported`. Always `unsupported` for uploaded certificates.
- `subject_names` (List of String) Domains of the certificate, from the Subject Alternative Name or the requested domains while the application is pending.
- `type` (String) Type of the certificate, `upload` or `application`.
- `updated_at` (String) Last update timestamp of the certificate.
- `uuid` (String) UUID of the certificate.
- `issuer` (Object) Issuer of the certificate, with `country`, `organization`, `organization_unit` and `common_name`. Null while the application is pending or failed.
- `subject` (Object) Holder of the certificate, with `common_name`, `organization` and `organization_unit`. Null while the application is pending or failed.

<a id="nestedatt--dcv_delegation"></a>

### Nested Schema for `dcv_delegation`

Read-Only:

- `cname` (String) Name of the CNAME record to create.
- `cname_target` (String) Target of the CNAME record to create.
- `status` (String) Stored validation status of the record, for example `not_found` or `verified`.
- `uuid` (String) UUID of the DCV delegation.
- `zone` (String) DNS zone the record belongs to.
