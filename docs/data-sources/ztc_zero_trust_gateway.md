---
subcategory: "Zero Trust Gateway"
layout: "zscaler"
page_title: "ZTC: ztc_zero_trust_gateway"
description: |-
  Look up an existing Zscaler Managed Zero Trust Gateway (ZTGW) on AWS or GCP.
---

# ztc_zero_trust_gateway (Data Source)

Use the **ztc_zero_trust_gateway** data source to look up an existing Zscaler Managed Zero Trust Gateway (ZTGW) by ID or name to retrieve its connection handles (AWS GWLB Endpoint Service name or GCP Intercept Deployment Group URI).

## Example Usage (By Name)

```hcl
data "ztc_zero_trust_gateway" "by_name" {
  name     = "aws-ztgw-us-east-1"
  platform = "AWS"
}

output "endpoint_service_name" {
  value = data.ztc_zero_trust_gateway.by_name.endpoint_service_name
}
```

## Example Usage (By ID)

```hcl
data "ztc_zero_trust_gateway" "by_id" {
  gateway_id = 26568540
}
```

## Schema

### Optional

- `gateway_id` (Number, Optional) The integer ID of the Zero Trust Gateway.
- `id` (String, Optional) The string ID of the Zero Trust Gateway.
- `name` (String, Optional) The name of the Zero Trust Gateway.
- `platform` (String, Optional) The target cloud platform (`AWS` or `GCP`).

### Read-Only

- `region` (String) The cloud region hosting the gateway.
- `availability_zone_ids` (List of String) The physical Availability Zones configured for HA.
- `health_status` (String) The current reported health status (e.g. `HEALTHY`).
- `endpoint_service_name` (String) The AWS Gateway Load Balancer Endpoint Service name.
- `intercept_deployment_group` (String) The GCP Intercept Deployment Group URI.
