---
subcategory: "Zero Trust Gateway"
layout: "zscaler"
page_title: "ZTC: ztc_zero_trust_gateway"
description: |-
  Official documentation https://help.zscaler.com/cloud-branch-connector
  API documentation https://automate.zscaler.com/docs/api-reference-and-guides/api-reference/zcloudconnector/zero-trust-gateway/zt-gateway-z-resource-get-zt-gateways
  Creates and manages Zero Trust Gateways.
---

# ztc_zero_trust_gateway (Resource)

* [Official documentation](https://help.zscaler.com/cloud-branch-connector)
* [API documentation](https://automate.zscaler.com/docs/api-reference-and-guides/api-reference/zcloudconnector/zero-trust-gateway/zt-gateway-z-resource-get-zt-gateways)

The **ztc_zero_trust_gateway** resource allows you to create and manage Zero Trust Gateway configurations in the Zscaler Zero Trust Cloud (ZTC) platform.

~> **NOTE:** Zero Trust Gateways can't be created, updated or deleted while the tenant has pending configuration changes. Before each create, update or delete, this resource checks for pending changes. If it finds any, it force-activates them and waits up to 5 minutes for the activation to complete before it continues. This includes changes made by other administrators, such as edits in progress in the Admin Portal, so plan these runs accordingly. If the pending changes can't be activated, the operation stops with an error and the gateway isn't changed. Unlike other resources in this provider, you don't need `ztc_activation_status` to clear pending changes before managing a Zero Trust Gateway.

~> **NOTE:** After creating a Zero Trust Gateway, this resource waits until the gateway is provisioned: its health status is `HEALTHY` and its connection details are assigned (`endpoint_service_name` on AWS, `intercept_deployment_group` on GCP). Resources that use these attributes therefore get a usable value. Provisioning can take several minutes. If the gateway isn't ready within 30 minutes of the start of the create, the apply fails and the gateway is marked as tainted, so the next apply replaces it. In testing, a gateway took about 6 to 8 minutes to become healthy. Don't interrupt the Terraform run during that time.

## Example Usage - Basic

The API requires a location template for every Zero Trust Gateway, either the default location template or a custom one.

```hcl
data "ztc_location_template" "this" {
  name = "Default Location Template"
}

resource "ztc_zero_trust_gateway" "example" {
  name                  = "Example Zero Trust Gateway"
  platform              = "AWS"
  region                = "us-east-1"
  availability_zone_ids = ["use1-az1", "use1-az2"]

  prov_data {
    location_template {
      id = data.ztc_location_template.this.id
    }
  }
}
```

## Example Usage - With Account Groups and Allowed Accounts (AWS)

Use the `ztc_account_groups` data source to look up an existing account group. Its `id` goes in `account_groups`, and the IDs of the public cloud accounts in that group (`public_cloud_accounts`) can go in `allowed_accounts`.

```hcl
data "ztc_location_template" "this" {
  name = "Default Location Template"
}

data "ztc_account_groups" "this" {
  name = "AWS_Account_Group01"
}

resource "ztc_zero_trust_gateway" "example" {
  name                  = "Example Zero Trust Gateway"
  platform              = "AWS"
  region                = "ca-central-1"
  availability_zone_ids = ["cac1-az1", "cac1-az2"]

  prov_data {
    location_template {
      id = data.ztc_location_template.this.id
    }

    account_groups {
      id = [data.ztc_account_groups.this.id]
    }

    allowed_accounts {
      id = data.ztc_account_groups.this.public_cloud_accounts[*].id
    }

    additional_aws_accounts = ["644370868001"]
  }
}

output "ztgw_endpoint_service_name" {
  value = ztc_zero_trust_gateway.example.endpoint_service_name
}
```

## Example Usage - With a New Account Group

You can also create the account group in the same configuration with the `ztc_account_groups` resource.

```hcl
data "ztc_location_template" "this" {
  name = "Default Location Template"
}

resource "ztc_account_groups" "this" {
  name        = "AWS_Account_Group01"
  description = "AWS_Account_Group01"
  cloud_type  = "AWS"
  public_cloud_accounts {
    id = [6380535]
  }
}

resource "ztc_zero_trust_gateway" "example" {
  name                  = "Example Zero Trust Gateway"
  platform              = "AWS"
  region                = "ca-central-1"
  availability_zone_ids = ["cac1-az1", "cac1-az2"]

  prov_data {
    location_template {
      id = data.ztc_location_template.this.id
    }

    account_groups {
      id = [ztc_account_groups.this.id]
    }
  }
}
```

## Example Usage - With IAM Principals (GCP)

On GCP, `iam_principals` lists the users, groups and service accounts that are allowed to connect to the Zero Trust Gateway.

```hcl
data "ztc_location_template" "this" {
  name = "Default Location Template"
}

resource "ztc_zero_trust_gateway" "gcp" {
  name                  = "Example GCP Zero Trust Gateway"
  platform              = "GCP"
  region                = "us-central1"
  availability_zone_ids = ["us-central1-a", "us-central1-b"]

  prov_data {
    location_template {
      id = data.ztc_location_template.this.id
    }

    iam_principals {
      type  = "SERVICE_ACCOUNT"
      value = "workload@example-project.iam.gserviceaccount.com"
    }

    iam_principals {
      type  = "GROUP"
      value = "network-admins@example.com"
    }
  }
}
```

## Argument Reference

### Required

- `name` - (String) The name of the Zero Trust Gateway.

### Optional

- `platform` - (String) The cloud platform where the Zero Trust Gateway is deployed: `AWS` or `GCP`.
- `region` - (String) The cloud region where the Zero Trust Gateway is deployed (for example, `us-east-1` for AWS or `us-central1` for GCP).
- `availability_zone_ids` - (Set of String) The IDs of the availability zones where the Zero Trust Gateway is deployed (for example, `use1-az1`).
- `prov_data` - (Block List, Max: 1) Provisioning details of the Zero Trust Gateway.
  - `location_template` - (Block List, Max: 1) The location template applied to the location created for the Zero Trust Gateway. The API requires a location template, so always set it, either to the default location template or to a custom one. Use the `ztc_location_template` resource or data source to get the ID.
    - `id` - (Number, Required) The ID of the location template.
  - `global_profile` - (Block List, Max: 1) The global profile associated with the Zero Trust Gateway. If it's not set, the gateway keeps the global profile the API assigns.
    - `id` - (Number, Required) The ID of the global profile.
  - `location_name` - (String) The name of the location associated with the Zero Trust Gateway. If it's not set, the gateway keeps the name the API assigns.
  - `dr_testing_mode` - (Boolean) Whether disaster recovery testing mode is enabled for the Zero Trust Gateway.
  - `account_groups` - (Block Set, Max: 1, AWS only) The AWS account groups that are allowed to use the Zero Trust Gateway. Use the `ztc_account_groups` data source to look up an existing group, or the `ztc_account_groups` resource to create one.
    - `id` - (Set of Number) The IDs of the account groups.
  - `allowed_accounts` - (Block Set, Max: 1, AWS only) The AWS accounts that are allowed to connect to the Zero Trust Gateway. The `public_cloud_accounts` attribute of the `ztc_account_groups` data source lists the IDs of the accounts in a group.
    - `id` - (Set of Number) The IDs of the public cloud accounts.
  - `additional_aws_accounts` - (Set of String, AWS only) The IDs of additional AWS accounts that are allowed to connect to the Zero Trust Gateway (for example, `644370868001`).
  - `iam_principals` - (Block Set, GCP only) The IAM principals that are allowed to connect to the Zero Trust Gateway. Repeat the block for each principal.
    - `type` - (String, Required) The type of the IAM principal: `USER`, `GROUP` or `SERVICE_ACCOUNT`.
    - `value` - (String, Required) The email address of the user, group or service account.

## Attribute Reference

In addition to all arguments above, the following attributes are exported:

- `id` - (String) The unique identifier for the Zero Trust Gateway.
- `gateway_id` - (Number) The numeric identifier assigned by the API.
- `endpoint_service_name` - (String) The name of the endpoint service exposed by the Zero Trust Gateway (AWS only). Use it to create the endpoints that send traffic to the gateway. It reads `NOT_AVAILABLE` until the gateway finishes provisioning.
- `intercept_deployment_group` - (String) The intercept deployment group of the Zero Trust Gateway (GCP only).
- `health_status` - (String) The health status of the Zero Trust Gateway (for example, `HEALTHY`).

## Import

Zscaler offers a dedicated tool called Zscaler-Terraformer to allow the automated import of ZTC configurations into Terraform-compliant HashiCorp Configuration Language.
[Visit](https://github.com/zscaler/zscaler-terraformer)

**ztc_zero_trust_gateway** can be imported by using `<GATEWAY_ID>` or `<GATEWAY_NAME>` as the import ID.

For example:

```shell
terraform import ztc_zero_trust_gateway.example <gateway_id>
```

or

```shell
terraform import ztc_zero_trust_gateway.example <gateway_name>
```
