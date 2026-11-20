---
subcategory: "Zero Trust Gateway"
layout: "zscaler"
page_title: "ZTC: ztc_zero_trust_gateway"
description: |-
  Creates and manages Zscaler Managed Zero Trust Gateways (ZTGW) on AWS and Google Cloud Platform (GCP).
---

# ztc_zero_trust_gateway (Resource)

Use the **ztc_zero_trust_gateway** resource to provision and manage a Zscaler Managed Zero Trust Gateway (ZTGW) on AWS (Gateway Load Balancer) or GCP (Network Security Integration Intercept Deployment Group) via Zscaler OneAPI.

## Example Usage (AWS)

```hcl
resource "ztc_zero_trust_gateway" "aws_gateway" {
  name                  = "aws-ztgw-us-east-1"
  platform              = "AWS"
  region                = "us-east-1"
  availability_zone_ids = ["use1-az1", "use1-az2"]
  allowlist_projects    = ["123456789012"]
  auto_activate_pending = true
}

output "endpoint_service_name" {
  value = ztc_zero_trust_gateway.aws_gateway.endpoint_service_name
}
```

## Example Usage (Google Cloud)

```hcl
resource "ztc_zero_trust_gateway" "gcp_gateway" {
  name                  = "gcp-ztgw-us-central1"
  platform              = "GCP"
  region                = "us-central1"
  availability_zone_ids = ["us-central1-a", "us-central1-b"]
  allowlist_projects    = ["customer-gcp-project-id"]
  auto_activate_pending = true
}

output "intercept_deployment_group" {
  value = ztc_zero_trust_gateway.gcp_gateway.intercept_deployment_group
}
```

## Schema

### Required

- `name` (String, Required) Descriptive name for the ZTGW instance.
- `platform` (String, Required) Cloud platform hosting the gateway: `AWS` or `GCP`.
- `region` (String, Required) Target cloud region (e.g. `us-east-1` or `us-central1`).
- `availability_zone_ids` (List of String, Required) Physical Availability Zones for HA (minimum 2 zones, e.g. `["use1-az1", "use1-az2"]`).

### Optional

- `allowlist_projects` (List of String, Optional) Customer AWS Account IDs or GCP Project IDs authorized to connect to the gateway.
- `location_name` (String, Optional) Location name in Zscaler portal (defaults to `Unified-<PLATFORM>-<REGION>`).
- `location_template_id` (Number, Optional) Location Template ID to associate. If omitted, the tenant default template is auto-associated.
- `auto_activate_pending` (Boolean, Optional) Automatically activate tenant changes after creation or deletion. Default: `true`.
- `poll_timeout_minutes` (Number, Optional) Timeout in minutes to wait for the gateway to reach `HEALTHY` status. Default: `10`.
- `dr_testing_mode` (Boolean, Optional) Enable Disaster Recovery testing mode. Default: `false`.

### Read-Only

- `id` (String) The ID of this resource.
- `gateway_id` (Number) The cloud-assigned integer ID of the gateway.
- `health_status` (String) Current reported health status of the gateway (e.g. `HEALTHY`).
- `endpoint_service_name` (String) The AWS Gateway Load Balancer Endpoint Service name (AWS platform only).
- `intercept_deployment_group` (String) The GCP Intercept Deployment Group URI (GCP platform only).

## Import

Zero Trust Gateways can be imported using the gateway integer ID or name:

```bash
terraform import ztc_zero_trust_gateway.example 26568540
# Or by name
terraform import ztc_zero_trust_gateway.example "aws-ztgw-us-east-1"
```
