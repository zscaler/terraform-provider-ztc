---
subcategory: "Zero Trust Gateway"
layout: "zscaler"
page_title: "ZTC: ztc_zero_trust_gateway (Data Source)"
description: |-
  Official documentation https://help.zscaler.com/cloud-branch-connector
  API documentation https://automate.zscaler.com/docs/api-reference-and-guides/api-reference/zcloudconnector/zero-trust-gateway/zt-gateway-z-resource-get-zt-gateways
  Get information about Zero Trust Gateways.
---

# ztc_zero_trust_gateway (Data Source)

* [Official documentation](https://help.zscaler.com/cloud-branch-connector)
* [API documentation](https://automate.zscaler.com/docs/api-reference-and-guides/api-reference/zcloudconnector/zero-trust-gateway/zt-gateway-z-resource-get-zt-gateways)

Use the **ztc_zero_trust_gateway** data source to get information about a Zero Trust Gateway in the Zscaler Zero Trust Cloud (ZTC) platform. This data source can be used to reference Zero Trust Gateways in other Terraform resources, for example to retrieve the endpoint service name when creating cloud endpoints that connect to the gateway.

## Example Usage

```hcl
# Retrieve by name
data "ztc_zero_trust_gateway" "example" {
  name = "Example Zero Trust Gateway"
}

# Retrieve by ID
data "ztc_zero_trust_gateway" "example_by_id" {
  id = 12345
}

output "ztc_zero_trust_gateway_endpoint_service_name" {
  value = data.ztc_zero_trust_gateway.example.endpoint_service_name
}
```

## Argument Reference

The following arguments are supported:

- `id` - (Optional, Number) The unique identifier for the Zero Trust Gateway.
- `name` - (Optional, String) The name of the Zero Trust Gateway.

~> **NOTE:** One of `id` or `name` must be provided.

## Attribute Reference

In addition to the arguments above, the following attributes are exported:

- `platform` - (String) The cloud platform where the Zero Trust Gateway is deployed (`AWS` or `GCP`).
- `region` - (String) The cloud region where the Zero Trust Gateway is deployed.
- `availability_zone_ids` - (List of String) The IDs of the availability zones where the Zero Trust Gateway is deployed.
- `intercept_deployment_group` - (String) The intercept deployment group associated with the Zero Trust Gateway (GCP only).
- `health_status` - (String) The health status of the Zero Trust Gateway.
- `endpoint_service_name` - (String) The name of the endpoint service exposed by the Zero Trust Gateway (AWS only). It reads `NOT_AVAILABLE` until the gateway finishes provisioning.
- `endpoints_count` - (String) The number of endpoints connected to the Zero Trust Gateway.
- `endpoints` - (List of Map of String) The endpoints connected to the Zero Trust Gateway.
- `intercept_endpoint_groups_count` - (String) The number of intercept endpoint groups associated with the Zero Trust Gateway.
- `intercept_endpoint_groups` - (List of Map of String) The intercept endpoint groups associated with the Zero Trust Gateway.
- `egress_ips` - (Map of String) The egress IP addresses of the Zero Trust Gateway. Values that are not plain strings are returned as JSON-encoded strings.
- `create_time` - (Number) Time when the Zero Trust Gateway was created.
- `last_mod_time` - (Number) Time when the Zero Trust Gateway was last modified.
- `last_mod_uid` - (Set) Details of the user who last modified the Zero Trust Gateway.
  - `id` - (Number) Identifier of the user.
  - `name` - (String) Name of the user.
- `prov_data` - (List) Provisioning details of the Zero Trust Gateway.
  - `location_name` - (String) The name of the location created for the Zero Trust Gateway.
  - `dr_testing_mode` - (Boolean) Whether disaster recovery testing mode is enabled for the Zero Trust Gateway.
  - `additional_aws_accounts` - (List of String, AWS only) Additional AWS account IDs that are allowed to connect to the Zero Trust Gateway.
  - `account_groups` - (List, AWS only) The AWS account groups that are allowed to use the Zero Trust Gateway.
    - `id` - (Number) Identifier of the account group.
    - `name` - (String) Name of the account group.
  - `allowed_accounts` - (List, AWS only) The AWS accounts that are allowed to connect to the Zero Trust Gateway.
    - `id` - (Number) Identifier of the account.
    - `name` - (String) Name of the account.
  - `global_profile` - (List) The global profile associated with the Zero Trust Gateway.
    - `id` - (Number) Identifier of the global profile.
    - `name` - (String) Name of the global profile.
  - `location_template` - (List) The location template applied to the location created for the Zero Trust Gateway.
    - `id` - (Number) Identifier of the location template.
    - `name` - (String) Name of the location template.
    - `desc` - (String) Description of the location template.
    - `editable` - (Boolean) Whether the location template can be edited.
    - `last_mod_time` - (Number) Time when the location template was last modified.
    - `last_mod_uid` - (Set) The administrator who last modified the location template.
      - `id` - (Number) Identifier of the administrator.
      - `name` - (String) Name of the administrator.
      - `is_name_l10n_tag` - (Boolean) Whether the name is a localization tag.
      - `extensions` - (Map of String) Additional attributes of the administrator.
      - `deleted` - (Boolean) Whether the administrator has been deleted.
      - `external_id` - (String) External identifier of the administrator.
      - `association_time` - (Number) Time when the administrator was associated.
    - `template` - (List) The location settings the template applies.
      - `template_prefix` - (String) Prefix of the names of locations created from the template.
      - `xff_forward_enabled` - (Boolean) Whether traffic is passed to the Zscaler cloud in the X-Forwarded-For header.
      - `auth_required` - (Boolean) Whether authentication is enforced.
      - `caution_enabled` - (Boolean) Whether Caution is enabled.
      - `aup_enabled` - (Boolean) Whether the Acceptable Use Policy (AUP) is enabled.
      - `aup_timeout_in_days` - (Number) How often, in days, the AUP is shown.
      - `ofw_enabled` - (Boolean) Whether the firewall is enabled.
      - `ips_control` - (Boolean) Whether IPS is enabled.
      - `enforce_bandwidth_control` - (Boolean) Whether bandwidth limits are enforced.
      - `up_bandwidth` - (Number) Upload bandwidth limit. `0` means no limit.
      - `dn_bandwidth` - (Number) Download bandwidth limit. `0` means no limit.
      - `display_time_unit` - (String) Time unit used to display the idle time: `MINUTE`, `HOUR` or `DAY`.
      - `idle_time_in_minutes` - (Number) Idle time, in minutes, after which a user is logged out.
      - `surrogate_ip` - (Boolean) Whether IP Surrogate is enabled.
      - `surrogate_ip_enforced_for_known_browsers` - (Boolean) Whether IP Surrogate is enforced for known browsers.
      - `surrogate_refresh_time_unit` - (String) Time unit of the IP Surrogate refresh time: `MINUTE`, `HOUR` or `DAY`.
      - `surrogate_refresh_time_in_minutes` - (Number) IP Surrogate refresh time, in minutes.
  - `iam_principals` - (List, GCP only) IAM principals that are allowed to connect to the Zero Trust Gateway.
    - `type` - (String) The type of the IAM principal: `USER`, `GROUP` or `SERVICE_ACCOUNT`.
    - `value` - (String) The email address of the user, group or service account.
    - `added_on` - (Number) Time when the IAM principal was added.
