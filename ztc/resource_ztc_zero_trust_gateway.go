package ztc

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/zscaler/terraform-provider-ztc/ztc/services/ztgateway"
	"github.com/zscaler/zscaler-sdk-go/v3/zscaler/errorx"
)

func resourceZeroTrustGateway() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceZeroTrustGatewayCreate,
		ReadContext:   resourceZeroTrustGatewayRead,
		DeleteContext: resourceZeroTrustGatewayDelete,
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
				zClient, ok := meta.(*Client)
				if !ok {
					return nil, fmt.Errorf("unexpected meta type: expected *Client, got %T", meta)
				}
				service := zClient.Service

				id := d.Id()
				idInt, parseIDErr := strconv.Atoi(id)
				if parseIDErr == nil {
					_ = d.Set("gateway_id", idInt)
				} else {
					resp, err := ztgateway.GetByName(ctx, service, id, "")
					if err != nil {
						return []*schema.ResourceData{d}, err
					}
					d.SetId(strconv.Itoa(resp.ID))
					_ = d.Set("gateway_id", resp.ID)
				}
				return []*schema.ResourceData{d}, nil
			},
		},

		Schema: map[string]*schema.Schema{
			"id": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"gateway_id": {
				Type:     schema.TypeInt,
				Computed: true,
			},
			"name": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "Descriptive name for the ZTGW instance.",
			},
			"platform": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "Target cloud platform for ZTGW: AWS or GCP.",
				ValidateFunc: validation.StringInSlice([]string{
					"AWS",
					"GCP",
				}, false),
			},
			"region": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "Target cloud region (e.g. us-east-1 for AWS or us-central1 for GCP).",
			},
			"availability_zone_ids": {
				Type:        schema.TypeList,
				Required:    true,
				ForceNew:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "List of physical Availability Zone IDs for HA deployment (minimum 2 zones, e.g. ['use1-az1', 'use1-az2']).",
			},
			"location_name": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				ForceNew:    true,
				Description: "Location name in Zscaler portal (must begin with 'Unified').",
			},
			"location_template_id": {
				Type:        schema.TypeInt,
				Optional:    true,
				Computed:    true,
				ForceNew:    true,
				Description: "Optional Location Template ID. If omitted, the default template is auto-associated.",
			},
			"allowlist_projects": {
				Type:        schema.TypeList,
				Optional:    true,
				ForceNew:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "List of customer AWS Account IDs or GCP Project IDs authorized to connect to this ZTGW.",
			},
			"auto_activate_pending": {
				Type:        schema.TypeBool,
				Optional:    true,
				ForceNew:    true,
				Default:     true,
				Description: "Automatically activate tenant changes after provisioning or deprovisioning.",
			},
			"poll_timeout_minutes": {
				Type:        schema.TypeInt,
				Optional:    true,
				ForceNew:    true,
				Default:     10,
				Description: "Timeout in minutes to wait for the ZTGW instance to reach HEALTHY status. Default: 10.",
			},
			"dr_testing_mode": {
				Type:        schema.TypeBool,
				Optional:    true,
				ForceNew:    true,
				Default:     false,
				Description: "Enable Disaster Recovery testing mode.",
			},
			"health_status": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Current health status of the gateway (e.g. HEALTHY).",
			},
			"endpoint_service_name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "AWS Gateway Load Balancer Endpoint Service name (AWS platform only).",
			},
			"intercept_deployment_group": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "GCP Intercept Deployment Group URI (GCP platform only).",
			},
		},
	}
}

func resourceZeroTrustGatewayCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	zClient, ok := meta.(*Client)
	if !ok {
		return diag.Errorf("unexpected meta type: expected *Client, got %T", meta)
	}
	service := zClient.Service

	platform := strings.ToUpper(d.Get("platform").(string))
	region := d.Get("region").(string)
	name := d.Get("name").(string)

	locationName := d.Get("location_name").(string)
	if locationName == "" {
		locationName = fmt.Sprintf("Unified-%s-%s", platform, region)
	}

	rawAZs := d.Get("availability_zone_ids").([]interface{})
	var azs []string
	for _, az := range rawAZs {
		if s, ok := az.(string); ok && s != "" {
			azs = append(azs, s)
		}
	}

	rawAccounts := d.Get("allowlist_projects").([]interface{})
	var accounts []string
	for _, acc := range rawAccounts {
		if s, ok := acc.(string); ok && s != "" {
			accounts = append(accounts, s)
		}
	}

	provData := &ztgateway.ZtProvData{
		LocationName:  locationName,
		DrTestingMode: d.Get("dr_testing_mode").(bool),
	}

	if locTemplateID, ok := d.GetOk("location_template_id"); ok {
		provData.LocationTemplate = &ztgateway.ZtLocationTemplate{ID: locTemplateID.(int)}
	}

	if platform == "AWS" {
		provData.AdditionalAwsAccounts = accounts
	} else {
		provData.AllowedAccounts = accounts
	}

	req := ztgateway.ZtGateway{
		Name:                name,
		Platform:            platform,
		Region:              region,
		AvailabilityZoneIDs: azs,
		DrTestingMode:       d.Get("dr_testing_mode").(bool),
		ProvData:            provData,
	}

	log.Printf("[INFO] Creating ZTGW gateway '%s' on %s in %s...", name, platform, region)
	resp, _, err := ztgateway.Create(ctx, service, &req)
	if err != nil {
		return diag.FromErr(fmt.Errorf("failed to create Zero Trust Gateway '%s': %w", name, err))
	}

	gatewayID := resp.ID
	d.SetId(strconv.Itoa(gatewayID))
	_ = d.Set("gateway_id", gatewayID)

	pollTimeout := time.Duration(d.Get("poll_timeout_minutes").(int)) * time.Minute
	log.Printf("[INFO] Waiting for ZTGW %d to become HEALTHY (timeout: %v)...", gatewayID, pollTimeout)

	healthyGW, err := ztgateway.WaitForHealthy(ctx, service, gatewayID, pollTimeout)
	if err != nil {
		return diag.FromErr(fmt.Errorf("ZTGW %d failed health check: %w", gatewayID, err))
	}

	if d.Get("auto_activate_pending").(bool) {
		log.Printf("[INFO] Auto-activating tenant changes after ZTGW %d creation...", gatewayID)
		if actErr := ztgateway.ForceActivate(ctx, service); actErr != nil {
			log.Printf("[WARN] Error triggering tenant activation for ZTGW %d: %v", gatewayID, actErr)
		}
	}

	_ = d.Set("health_status", healthyGW.HealthStatus)
	_ = d.Set("endpoint_service_name", healthyGW.EndpointServiceName)
	_ = d.Set("intercept_deployment_group", healthyGW.InterceptDeploymentGroup)

	return resourceZeroTrustGatewayRead(ctx, d, meta)
}

func resourceZeroTrustGatewayRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	zClient, ok := meta.(*Client)
	if !ok {
		return diag.Errorf("unexpected meta type: expected *Client, got %T", meta)
	}
	service := zClient.Service

	idStr := d.Id()
	idInt, err := strconv.Atoi(idStr)
	if err != nil {
		return diag.FromErr(fmt.Errorf("invalid ZTGW ID '%s': %w", idStr, err))
	}

	gw, _, err := ztgateway.Get(ctx, service, idInt)
	if err != nil {
		if respErr, ok := err.(*errorx.ErrorResponse); ok && respErr.IsObjectNotFound() {
			log.Printf("[WARN] Removing ZTGW %s from state because it was not found in Zscaler cloud", idStr)
			d.SetId("")
			return nil
		}
		if strings.Contains(err.Error(), "404") || strings.Contains(strings.ToLower(err.Error()), "not found") {
			log.Printf("[WARN] Removing ZTGW %s from state because it was not found in Zscaler cloud", idStr)
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}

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

	if gw.ProvData != nil {
		if gw.ProvData.LocationName != "" {
			_ = d.Set("location_name", gw.ProvData.LocationName)
		}
		if gw.ProvData.LocationTemplate != nil && gw.ProvData.LocationTemplate.ID > 0 {
			_ = d.Set("location_template_id", gw.ProvData.LocationTemplate.ID)
		}
	}

	return nil
}

func resourceZeroTrustGatewayDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	zClient, ok := meta.(*Client)
	if !ok {
		return diag.Errorf("unexpected meta type: expected *Client, got %T", meta)
	}
	service := zClient.Service

	idStr := d.Id()
	idInt, err := strconv.Atoi(idStr)
	if err != nil {
		return diag.FromErr(fmt.Errorf("invalid ZTGW ID '%s': %w", idStr, err))
	}

	log.Printf("[INFO] Deleting ZTGW %d...", idInt)
	_, err = ztgateway.Delete(ctx, service, idInt)
	if err != nil {
		if respErr, ok := err.(*errorx.ErrorResponse); ok && respErr.IsObjectNotFound() {
			d.SetId("")
			return nil
		}
		return diag.FromErr(fmt.Errorf("failed to delete ZTGW %d: %w", idInt, err))
	}

	log.Printf("[INFO] Waiting for ZTGW %d deletion confirmation...", idInt)
	_ = ztgateway.WaitForDeleted(ctx, service, idInt, 90*time.Second)

	if d.Get("auto_activate_pending").(bool) {
		log.Printf("[INFO] Auto-activating tenant changes after ZTGW %d deletion...", idInt)
		if actErr := ztgateway.ForceActivate(ctx, service); actErr != nil {
			log.Printf("[WARN] Error triggering tenant activation after deleting ZTGW %d: %v", idInt, actErr)
		}
	}

	d.SetId("")
	return nil
}
