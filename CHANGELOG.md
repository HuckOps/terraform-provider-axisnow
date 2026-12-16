# Changelog

## 0.1.2 (December 16, 2026)

BUG FIXES:

- `axisnow_origin_object`: attributes left out of the configuration stay null
  after create, update and refresh, even when the API echoes back defaults
  such as `dns_resolver_mode` "system". This fixes "Provider produced
  inconsistent result after apply" for objects without an explicit DNS
  resolver mode and removes the permanent update shown on every plan.

## 0.1.1 (December 16, 2026)

BUG FIXES:

- `axisnow_certificate`: the `certificate` attribute is now computed, so
  applying an application certificate no longer fails with "Provider produced
  inconsistent result after apply" once the platform fills in the issued PEM
- `axisnow_certificate`: import restores the requested domain from the
  server-side name, avoiding an unintended replacement after import
- `axisnow_certificate`: `subject_names` are sorted, so refreshes no longer
  show a diff on every plan
- `axisnow_origin_object`: optional fields that the API does not return
  (description, DNS resolver, health check) are preserved from the
  configuration on refresh and update, and server order is matched for
  cluster and resolver server lists, eliminating false per-plan updates

## 0.1.0 (December 11, 2026)

FEATURES:

- `axisnow_subscription` resource: subscribe the tenant to a share code
- `axisnow_origin_object` resource and `axisnow_origin_objects` data source:
  load balancing clusters of origin servers
- `axisnow_certificate` resource and `axisnow_certificates` data source:
  upload certificates or apply for them with DNS validation
- `axisnow_endpoint` resource and `axisnow_endpoints` data source: HTTP and
  TCP endpoints
