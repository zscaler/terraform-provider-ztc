---
subcategory: "Activation"
layout: "zscaler"
page_title: "ZTC: activation_status"
description: |-
  Triggers activation of ZTC pending configuration changes as part of the Terraform graph.
---

# ztc_activation_status (Resource)

* [Official documentation](https://automate.zscaler.com/docs/api-reference-and-guides/api-reference/zcloudconnector/activation/ec-activate-z-resource-activate)
* [API documentation](https://automate.zscaler.com/docs/api-reference-and-guides/api-reference/zcloudconnector/activation/ec-activate-z-resource-activate)

The **ztc_activation_status** resource triggers activation of ZTC pending configuration changes. Use it when you want activation to run as part of your Terraform run, after specific resources are applied — for example, by listing those resources in a `depends_on` block so that activation runs only after they are created or updated.

Activation timing is controlled by the ZTC platform, not by Terraform. The provider cannot override ZTC’s native behavior (including auto-activation after inactivity or logout). This resource is one of three ways to activate changes with the provider. For the full picture and recommended options, see the [Activation Overview](https://registry.terraform.io/providers/zscaler/ztc/latest/docs/guides/ztc-activator-overview) guide.

~> **NOTE** Activation is tenant-wide, not per-resource: a single activation call publishes every pending change in the tenant. Because `depends_on` cannot be inferred, **every resource whose changes must be activated has to be listed explicitly**. Any resource you omit may be applied after activation and therefore left pending. In configurations built from reusable modules this list is difficult to maintain, since you must depend on whole modules and keep that list in step with every future change. For module-based or large configurations, prefer the out-of-band **ztcActivator** CLI.

~> **NOTE** The `ztc_zero_trust_gateway` resource activates pending changes on its own before each create, update or delete, because Zero Trust Gateways can't be changed while changes are pending. You don't need to list it in `depends_on` to clear pending changes before it runs.

## Example Usage

Trigger activation after specific resources are applied using `depends_on`:

```hcl
resource "ztc_dns_forwarding_gateway" "example" {
  name = "DNS_FW_GTW01"
  # ... other arguments
}

resource "ztc_activation_status" "activation" {

  depends_on = [ztc_dns_forwarding_gateway.example]
}
```

## Argument Reference

The following arguments are supported:

### Required

* `adminActivateStatus` - (Required) Activates configuration changes.
  * ``0`` = ``ADM_ACTV_DONE``

## Attributes Reference

N/A

## Import

Activation is not an importable resource.

