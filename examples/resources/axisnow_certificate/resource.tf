resource "axisnow_certificate" "example" {
  name        = "example-cert"
  certificate = file("${path.module}/cert.pem")
  private_key = file("${path.module}/cert-key.pem")

  managed_by   = "multicdn-a"
  external_ref = "3f2b8c1e-5d4a-4b6f-9e21-7c0d8a9b1e34"
}

# Apply for a certificate: create the CNAME record from dcv_delegation with
# your DNS provider, and the platform issues the certificate once it verifies.
resource "axisnow_certificate" "example_application" {
  domain = "example.com"

  managed_by = "multicdn-a"
}

