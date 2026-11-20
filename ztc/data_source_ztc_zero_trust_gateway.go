package ztc

import (
	"context"
	"fmt"
	"log"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/zscaler/terraform-provider-ztc/ztc/services/ztgateway"
)

func dataSourceZeroTrustGateway() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceZeroTrustGatewayRead,
		Schema: map[string]*schema.Schema{
			"id": {
				Type:        schema.TypeString,
				Computed:    true,
				Optional:    true,
				Description: "The ID of the Zero Trust Gateway.",
			},
			"gateway_id": {
				Type:        schema.TypeInt,
				Optional:    true,
				Computed:    true,
				Description: "The integer ID of the Zero Trust Gateway.",
			},
			"name": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "The name of the Zero Trust Gateway.",
			},
			"platform": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "Target cloud platform: AWS or GCP.",
			},
			"region": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The region where the ZTGW is deployed.",
			},
			"availability_zone_ids": {
				Type:        schema.TypeList,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "The physical Availability Zones configured for this ZTGW.",
			},
			"health_status": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Reported health status of the gateway (HEALTHY).",
			},
			"endpoint_service_name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "AWS Gateway Load Balancer Endpoint Service name.",
			},
			"intercept_deployment_group": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "GCP Intercept Deployment Group URI.",
			},
		},
	}
}

func dataSourceZeroTrustGatewayRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	zClient, ok := meta.(*Client)
	if !ok {
		return diag.Errorf("unexpected meta type: expected *Client, got %T", meta)
	}
	service := zClient.Service

	var gw *ztgateway.ZtGateway
	platform := d.Get("platform").(string)

	if id, ok := d.GetOk("gateway_id"); ok {
		resp, _, err := ztgateway.Get(ctx, service, id.(int))
		if err != nil {
			return diag.FromErr(err)
		}
		gw = resp
	} else if idStr, ok := d.GetOk("id"); ok {
		idInt, err := strconv.Atoi(idStr.(string))
		if err != nil {
			return diag.FromErr(fmt.Errorf("invalid gateway id '%s': %w", idStr, err))
		}
		resp, _, err := ztgateway.Get(ctx, service, idInt)
		if err != nil {
			return diag.FromErr(err)
		}
		gw = resp
	} else if name, ok := d.GetOk("name"); ok {
		resp, err := ztgateway.GetByName(ctx, service, name.(string), platform)
		if err != nil {
			return diag.FromErr(err)
		}
		gw = resp
	} else {
		return diag.FromErr(fmt.Errorf("either 'gateway_id', 'id', or 'name' must be specified for data source ztc_zero_trust_gateway"))
	}

	log.Printf("[INFO] Discovered ZTGW %s (ID: %d)", gw.Name, gw.ID)
	d.SetId(strconv.Itoa(gw.ID))
	_ = d.Set("gateway_id", gw.ID)
	_ = d.Set("name", gw.Name)
	_ = d.Set("platform", gw.Platform)
	_ = d.Set("region", gw.Region)
	_ = d.Set("health_status", gw.HealthStatus)
	_ = d.Set("endpoint_service_name", gw.EndpointServiceName)
	_ = d.Set("intercept_deployment_group", gw.InterceptDeploymentGroup)

	if len(gw.AvailabilityZoneIDs) > 0 {
		_ = d.Set("availability_zone_ids", gw.AvailabilityZoneIDs)
	}

	return nil
}
