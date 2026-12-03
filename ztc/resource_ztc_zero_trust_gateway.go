package ztc

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/zscaler/zscaler-sdk-go/v3/zscaler"
	"github.com/zscaler/zscaler-sdk-go/v3/zscaler/errorx"
	"github.com/zscaler/zscaler-sdk-go/v3/zscaler/ztw/services/activation"
	ztgateway "github.com/zscaler/zscaler-sdk-go/v3/zscaler/ztw/services/zt_gateway"
)

var (
	// zeroTrustGatewayLock serializes Zero Trust Gateway writes. The API rejects a gateway
	// POST, PUT or DELETE while the tenant has pending changes, so each write first activates
	// pending changes and then sends the write while holding this lock. Without it, two
	// gateways in the same apply could each activate and then race each other's write.
	zeroTrustGatewayLock sync.Mutex

	// ztGatewayActivationTimeout is how long to wait for pending changes to clear after a
	// forced activation before giving up on the write.
	ztGatewayActivationTimeout = 5 * time.Minute

	// ztGatewayActivationPollInterval is how often the activation status is re-read while
	// waiting for pending changes to clear.
	ztGatewayActivationPollInterval = 5 * time.Second
)

func resourceZeroTrustGateway() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceZeroTrustGatewayCreate,
		ReadContext:   resourceZeroTrustGatewayRead,
		UpdateContext: resourceZeroTrustGatewayUpdate,
		DeleteContext: resourceZeroTrustGatewayDelete,
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
				zClient := meta.(*Client)
				service := zClient.Service

				id := d.Id()
				idInt, parseIDErr := strconv.ParseInt(id, 10, 64)
				if parseIDErr == nil {
					_ = d.Set("gateway_id", idInt)
				} else {
					resp, err := ztgateway.GetZtGatewayByName(ctx, service, id)
					if err == nil {
						d.SetId(strconv.Itoa(resp.ID))
						_ = d.Set("gateway_id", resp.ID)
					} else {
						return []*schema.ResourceData{d}, err
					}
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
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "The unique identifier assigned to the Zero Trust Gateway",
			},
			"name": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The name of the Zero Trust Gateway",
			},
			"platform": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "The cloud platform where the Zero Trust Gateway is deployed",
			},
			"region": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "The cloud region where the Zero Trust Gateway is deployed",
			},
			"availability_zone_ids": {
				Type:        schema.TypeSet,
				Optional:    true,
				Description: "The IDs of the availability zones where the Zero Trust Gateway is deployed",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"intercept_deployment_group": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The intercept deployment group associated with the Zero Trust Gateway (GCP only)",
			},
			"endpoint_service_name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The namespace associated with the endpoint",
			},
			"prov_data": {
				Type:        schema.TypeList,
				Optional:    true,
				Computed:    true,
				MaxItems:    1,
				Description: "Provisioning details of the Zero Trust Gateway",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"location_template": {
							Type:        schema.TypeList,
							Optional:    true,
							Computed:    true,
							MaxItems:    1,
							Description: "The location template applied to the location created for the Zero Trust Gateway. If omitted, the default location template is used.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"id": {
										Type:        schema.TypeInt,
										Required:    true,
										Description: "The ID of the location template",
									},
								},
							},
						},
						"account_groups":   setIDsSchemaTypeCustom(nil, "IDs of the account groups that are allowed to use the Zero Trust Gateway"),
						"allowed_accounts": setIDsSchemaTypeCustom(nil, "IDs of the public cloud accounts that are allowed to use the Zero Trust Gateway"),
						"additional_aws_accounts": {
							Type:        schema.TypeSet,
							Optional:    true,
							Description: "IDs of additional AWS accounts that are allowed to connect to the Zero Trust Gateway",
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
						},
					},
				},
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

	req := expandZeroTrustGateway(d)
	log.Printf("[INFO] Creating ztc zero trust gateway\n%+v\n", req)

	var resp *ztgateway.ZtGateway
	err := withZtGatewayWriteLock(ctx, newZtGatewayActivationClient(service), "create", func() error {
		created, _, createErr := ztgateway.Create(ctx, service, &req)
		resp = created
		return createErr
	})
	if err != nil {
		return diag.FromErr(err)
	}
	log.Printf("[INFO] Created ztc zero trust gateway request. ID: %v\n", resp)
	d.SetId(strconv.Itoa(resp.ID))
	_ = d.Set("gateway_id", resp.ID)

	// Poll until ZTGW is HEALTHY and cloud connection handles are populated
	log.Printf("[INFO] Waiting for ZTGW %d to become HEALTHY and populate connection handles...", resp.ID)
	pollTimeout := 10 * time.Minute
	deadline := time.Now().Add(pollTimeout)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

pollLoop:
	for {
		select {
		case <-ctx.Done():
			return diag.FromErr(ctx.Err())
		case <-ticker.C:
			if time.Now().After(deadline) {
				return diag.Errorf("timeout waiting for ZTGW %d to become HEALTHY after %v", resp.ID, pollTimeout)
			}

			gw, getErr := ztgateway.Get(ctx, service, resp.ID)
			if getErr != nil {
				log.Printf("[WARN] Error checking health for ZTGW %d: %v", resp.ID, getErr)
				continue
			}

			health := strings.ToUpper(gw.HealthStatus)
			log.Printf("[INFO] ZTGW %d current health: %s (endpointServiceName: %s, interceptDeploymentGroup: %s)",
				resp.ID, health, gw.EndpointServiceName, gw.InterceptDeploymentGroup)

			if health == "HEALTHY" {
				platform := strings.ToUpper(d.Get("platform").(string))
				if platform == "AWS" && gw.EndpointServiceName == "" {
					log.Printf("[INFO] ZTGW %d is HEALTHY, waiting for AWS endpointServiceName to populate...", resp.ID)
					continue
				}
				if platform == "GCP" && gw.InterceptDeploymentGroup == "" {
					log.Printf("[INFO] ZTGW %d is HEALTHY, waiting for GCP interceptDeploymentGroup to populate...", resp.ID)
					continue
				}
				log.Printf("[INFO] ZTGW %d is HEALTHY and ready!", resp.ID)
				break pollLoop
			}

			if health == "FAILED" || health == "ERROR" {
				return diag.Errorf("ZTGW %d provisioning entered terminal failure status: %s", resp.ID, health)
			}
		}
	}

	return resourceZeroTrustGatewayRead(ctx, d, meta)
}

func resourceZeroTrustGatewayRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	zClient := meta.(*Client)
	service := zClient.Service

	id, ok := getIntFromResourceData(d, "gateway_id")
	if !ok {
		return diag.FromErr(fmt.Errorf("no zero trust gateway id is set"))
	}
	resp, err := ztgateway.Get(ctx, service, id)
	if err != nil {
		if respErr, ok := err.(*errorx.ErrorResponse); ok && respErr.IsObjectNotFound() {
			log.Printf("[WARN] Removing ztc_zero_trust_gateway %s from state because it no longer exists in ZTC", d.Id())
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}

	log.Printf("[INFO] Getting ztc zero trust gateway:\n%+v\n", resp)

	d.SetId(fmt.Sprintf("%d", resp.ID))
	_ = d.Set("gateway_id", resp.ID)
	_ = d.Set("name", resp.Name)
	_ = d.Set("platform", resp.Platform)
	_ = d.Set("region", resp.Region)
	_ = d.Set("intercept_deployment_group", resp.InterceptDeploymentGroup)
	_ = d.Set("endpoint_service_name", resp.EndpointServiceName)

	if err := d.Set("availability_zone_ids", resp.AvailabilityZoneIds); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("prov_data", flattenZtGatewayProvData(resp.ProvData)); err != nil {
		return diag.FromErr(err)
	}

	return nil
}

func resourceZeroTrustGatewayUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	zClient := meta.(*Client)
	service := zClient.Service

	id, ok := getIntFromResourceData(d, "gateway_id")
	if !ok {
		log.Printf("[ERROR] zero trust gateway ID not set: %v\n", id)
	}
	log.Printf("[INFO] Updating ztc zero trust gateway ID: %v\n", id)
	req := expandZeroTrustGateway(d)

	if _, err := ztgateway.Get(ctx, service, id); err != nil {
		if respErr, ok := err.(*errorx.ErrorResponse); ok && respErr.IsObjectNotFound() {
			d.SetId("")
			return nil
		}
	}

	err := withZtGatewayWriteLock(ctx, newZtGatewayActivationClient(service), "update", func() error {
		_, _, updateErr := ztgateway.Update(ctx, service, id, &req)
		return updateErr
	})
	if err != nil {
		return diag.FromErr(err)
	}

	return resourceZeroTrustGatewayRead(ctx, d, meta)
}

func resourceZeroTrustGatewayDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	zClient := meta.(*Client)
	service := zClient.Service

	id, ok := getIntFromResourceData(d, "gateway_id")
	if !ok {
		log.Printf("[ERROR] zero trust gateway ID not set: %v\n", id)
	}
	log.Printf("[INFO] Deleting ztc zero trust gateway ID: %v\n", (d.Id()))

	err := withZtGatewayWriteLock(ctx, newZtGatewayActivationClient(service), "delete", func() error {
		_, deleteErr := ztgateway.Delete(ctx, service, id)
		return deleteErr
	})
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId("")
	log.Printf("[INFO] ztc zero trust gateway deleted")

	return nil
}

func expandZeroTrustGateway(d *schema.ResourceData) ztgateway.ZtGateway {
	id, _ := getIntFromResourceData(d, "gateway_id")
	result := ztgateway.ZtGateway{
		ID:                  id,
		Name:                d.Get("name").(string),
		Platform:            d.Get("platform").(string),
		Region:              d.Get("region").(string),
		AvailabilityZoneIds: SetToStringList(d, "availability_zone_ids"),
		// intercept_deployment_group and endpoint_service_name are read-only; the API assigns them, so they are never sent.
	}

	result.ProvData = expandZtGatewayProvData(d)
	return result
}

func expandZtGatewayProvData(d *schema.ResourceData) *ztgateway.ProvData {
	provDataList, ok := d.GetOk("prov_data")
	if !ok {
		return nil
	}

	provDataItems, ok := provDataList.([]interface{})
	if !ok || len(provDataItems) == 0 {
		return nil
	}

	provDataMap, ok := provDataItems[0].(map[string]interface{})
	if !ok {
		return nil
	}

	result := &ztgateway.ProvData{}
	empty := true

	if id, ok := expandZtGatewaySingleID(provDataMap["location_template"]); ok {
		result.LocationTemplate = &ztgateway.LocationTemplate{ID: id}
		empty = false
	}

	for _, id := range expandZtGatewayNestedIDs(provDataMap["account_groups"]) {
		result.AccountGroups = append(result.AccountGroups, ztgateway.AccountGroup{ID: id})
		empty = false
	}

	for _, id := range expandZtGatewayNestedIDs(provDataMap["allowed_accounts"]) {
		result.AllowedAccounts = append(result.AllowedAccounts, ztgateway.AllowedAccount{ID: id})
		empty = false
	}

	if accounts, ok := provDataMap["additional_aws_accounts"].(*schema.Set); ok && accounts.Len() > 0 {
		result.AdditionalAwsAccounts = SetToStringSlice(accounts)
		empty = false
	}

	if empty {
		return nil
	}
	return result
}

// expandZtGatewayNestedIDs reads an `account_groups { id = [...] }` or `allowed_accounts { id = [...] }`
// block nested inside prov_data (a set with one element whose `id` attribute is a set of ints).
func expandZtGatewayNestedIDs(v interface{}) []int {
	set, ok := v.(*schema.Set)
	if !ok || set == nil {
		return nil
	}
	var ids []int
	for _, item := range set.List() {
		itemMap, ok := item.(map[string]interface{})
		if !ok || itemMap == nil {
			continue
		}
		idSet, ok := itemMap["id"].(*schema.Set)
		if !ok || idSet == nil {
			continue
		}
		for _, idVal := range idSet.List() {
			if id, ok := scalarIntFromInterface(idVal); ok && id > 0 {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// expandZtGatewaySingleID reads the single-item `location_template { id = N }` block nested inside prov_data.
func expandZtGatewaySingleID(v interface{}) (int, bool) {
	list, ok := v.([]interface{})
	if !ok || len(list) == 0 {
		return 0, false
	}
	itemMap, ok := list[0].(map[string]interface{})
	if !ok || itemMap == nil {
		return 0, false
	}
	id, ok := scalarIntFromInterface(itemMap["id"])
	return id, ok && id > 0
}

func flattenZtGatewayProvData(provData *ztgateway.ProvData) []map[string]interface{} {
	if provData == nil {
		return nil
	}

	locationTemplateID := 0
	if provData.LocationTemplate != nil {
		locationTemplateID = provData.LocationTemplate.ID
	}
	accountGroupIDs := make([]int, 0, len(provData.AccountGroups))
	for _, item := range provData.AccountGroups {
		if item.ID > 0 {
			accountGroupIDs = append(accountGroupIDs, item.ID)
		}
	}
	allowedAccountIDs := make([]int, 0, len(provData.AllowedAccounts))
	for _, item := range provData.AllowedAccounts {
		if item.ID > 0 {
			allowedAccountIDs = append(allowedAccountIDs, item.ID)
		}
	}

	if locationTemplateID == 0 && len(accountGroupIDs) == 0 && len(allowedAccountIDs) == 0 && len(provData.AdditionalAwsAccounts) == 0 {
		return nil
	}

	return []map[string]interface{}{
		{
			"location_template":       flattenZtGatewaySingleID(locationTemplateID),
			"account_groups":          flattenZtGatewayIDsSet(accountGroupIDs),
			"allowed_accounts":        flattenZtGatewayIDsSet(allowedAccountIDs),
			"additional_aws_accounts": provData.AdditionalAwsAccounts,
		},
	}
}

// flattenZtGatewayIDsSet builds the `{ id = [...] }` block used by account_groups and allowed_accounts.
func flattenZtGatewayIDsSet(ids []int) []interface{} {
	if len(ids) == 0 {
		return nil
	}
	return []interface{}{
		map[string]interface{}{
			"id": ids,
		},
	}
}

func flattenZtGatewaySingleID(id int) []interface{} {
	if id == 0 {
		return nil
	}
	return []interface{}{
		map[string]interface{}{
			"id": id,
		},
	}
}

// ztGatewayActivationClient holds the two activation calls the pre-write check needs, so the
// check can be unit tested without a live tenant.
type ztGatewayActivationClient struct {
	getStatus     func(ctx context.Context) (*activation.ECAdminActivation, error)
	forceActivate func(ctx context.Context) (*activation.ECAdminActivation, error)
}

func newZtGatewayActivationClient(service *zscaler.Service) ztGatewayActivationClient {
	return ztGatewayActivationClient{
		getStatus: func(ctx context.Context) (*activation.ECAdminActivation, error) {
			return activation.GetActivationStatus(ctx, service)
		},
		forceActivate: func(ctx context.Context) (*activation.ECAdminActivation, error) {
			// The forced activation endpoint takes no meaningful payload.
			return activation.ForceActivationStatus(ctx, service, activation.ECAdminActivation{})
		},
	}
}

// withZtGatewayWriteLock activates any pending tenant changes and then runs write, holding
// zeroTrustGatewayLock for both so no other gateway write can slip in between.
func withZtGatewayWriteLock(ctx context.Context, client ztGatewayActivationClient, operation string, write func() error) error {
	zeroTrustGatewayLock.Lock()
	defer zeroTrustGatewayLock.Unlock()

	if err := activatePendingChangesBeforeZtGatewayWrite(ctx, client, operation); err != nil {
		return err
	}
	return write()
}

// activatePendingChangesBeforeZtGatewayWrite makes sure the tenant has no pending changes
// before a Zero Trust Gateway POST, PUT or DELETE:
//  1. Read the activation status. If nothing is pending, return.
//  2. Force-activate the pending changes.
//  3. Re-read the status until nothing is pending, or fail after ztGatewayActivationTimeout.
//
// Any failure is returned so the caller does not send the write.
func activatePendingChangesBeforeZtGatewayWrite(ctx context.Context, client ztGatewayActivationClient, operation string) error {
	status, err := client.getStatus(ctx)
	if err != nil {
		return fmt.Errorf("checking for pending changes before zero trust gateway %s: %w", operation, err)
	}
	if !ztGatewayHasPendingChanges(status) {
		log.Printf("[DEBUG] No pending changes before zero trust gateway %s (%s)", operation, describeZtGatewayActivationStatus(status))
		return nil
	}

	log.Printf("[INFO] Pending changes found before zero trust gateway %s (%s). Forcing activation.", operation, describeZtGatewayActivationStatus(status))
	resp, err := client.forceActivate(ctx)
	if err != nil {
		return fmt.Errorf("activating pending changes before zero trust gateway %s: %w", operation, err)
	}
	if resp != nil {
		log.Printf("[INFO] Forced activation before zero trust gateway %s returned %q", operation, resp.AdminActivateStatus)
		if resp.AdminActivateStatus == "ADM_ACTV_FAIL" {
			return fmt.Errorf("activating pending changes before zero trust gateway %s failed: activation status %s", operation, resp.AdminActivateStatus)
		}
	}

	deadline := time.Now().Add(ztGatewayActivationTimeout)
	for {
		status, err = client.getStatus(ctx)
		if err != nil {
			return fmt.Errorf("checking activation status before zero trust gateway %s: %w", operation, err)
		}
		if !ztGatewayHasPendingChanges(status) {
			log.Printf("[INFO] Pending changes cleared before zero trust gateway %s (%s)", operation, describeZtGatewayActivationStatus(status))
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("pending changes were not cleared within %s before zero trust gateway %s (%s)", ztGatewayActivationTimeout, operation, describeZtGatewayActivationStatus(status))
		}

		log.Printf("[DEBUG] Waiting for pending changes to clear before zero trust gateway %s (%s)", operation, describeZtGatewayActivationStatus(status))
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for pending changes to clear before zero trust gateway %s: %w", operation, ctx.Err())
		case <-time.After(ztGatewayActivationPollInterval):
		}
	}
}

// ztGatewayHasPendingChanges reports whether the tenant has changes that block a gateway
// write: edits waiting for activation, or an administrator editing, queued or activating.
func ztGatewayHasPendingChanges(status *activation.ECAdminActivation) bool {
	if status == nil {
		return false
	}
	if status.OrgEditStatus == "EDITS_PRESENT" {
		return true
	}
	for _, v := range status.AdminStatusMap {
		switch v {
		case "ADM_EDITING", "ADM_ACTV_QUEUED", "ADM_ACTIVATING":
			return true
		}
	}
	return false
}

// describeZtGatewayActivationStatus summarizes an activation status for logs. Admin
// identifiers (the map keys) are left out on purpose.
func describeZtGatewayActivationStatus(status *activation.ECAdminActivation) string {
	if status == nil {
		return "no status returned"
	}
	adminStatuses := make(map[string]int)
	for _, v := range status.AdminStatusMap {
		adminStatuses[fmt.Sprintf("%v", v)]++
	}
	return fmt.Sprintf("orgEditStatus=%s, orgLastActivateStatus=%s, adminStatuses=%v", status.OrgEditStatus, status.OrgLastActivateStatus, adminStatuses)
}
