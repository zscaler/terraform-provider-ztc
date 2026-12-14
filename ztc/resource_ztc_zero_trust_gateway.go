package ztc

import (
	"context"
	"errors"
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

	// ztGatewayReadyPollInterval is how often a new gateway is re-read while waiting for it
	// to become ready after create.
	ztGatewayReadyPollInterval = 15 * time.Second

	// ztGatewayCreateTimeout bounds a whole create: the pre-write activation, the POST, and
	// the wait for the new gateway to become ready. It's fixed on purpose, not a user-facing
	// timeouts block (see CreateWithoutTimeout in resourceZeroTrustGateway).
	ztGatewayCreateTimeout = 30 * time.Minute
)

func resourceZeroTrustGateway() *schema.Resource {
	return &schema.Resource{
		// Every operation runs with the response cache skipped: see ztGatewaySkipCache.
		//
		// Create uses CreateWithoutTimeout so the plugin SDK applies no deadline of its own;
		// resourceZeroTrustGatewayCreate sets the fixed ztGatewayCreateTimeout instead. The
		// resource declares no Timeouts, so users get no timeouts block. Read, Update and
		// Delete keep the plugin SDK's standard deadline.
		CreateWithoutTimeout: ztGatewaySkipCache(resourceZeroTrustGatewayCreate),
		ReadContext:          ztGatewaySkipCache(resourceZeroTrustGatewayRead),
		UpdateContext:        ztGatewaySkipCache(resourceZeroTrustGatewayUpdate),
		DeleteContext:        ztGatewaySkipCache(resourceZeroTrustGatewayDelete),
		Importer: &schema.ResourceImporter{
			StateContext: ztGatewaySkipCacheImport(resourceZeroTrustGatewayImport),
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
			"health_status": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The health status of the Zero Trust Gateway",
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
							Description: "The location template applied to the location created for the Zero Trust Gateway. The API requires a location template, either the default one or a custom one.",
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
						"global_profile": {
							Type:        schema.TypeList,
							Optional:    true,
							Computed:    true,
							MaxItems:    1,
							Description: "The global profile associated with the Zero Trust Gateway",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"id": {
										Type:        schema.TypeInt,
										Required:    true,
										Description: "The ID of the global profile",
									},
								},
							},
						},
						"location_name": {
							Type:        schema.TypeString,
							Optional:    true,
							Computed:    true,
							Description: "The name of the location associated with the Zero Trust Gateway",
						},
						"dr_testing_mode": {
							Type:        schema.TypeBool,
							Optional:    true,
							Computed:    true,
							Description: "Whether disaster recovery testing mode is enabled for the Zero Trust Gateway",
						},
						"account_groups":   setIDsSchemaTypeCustom(nil, "IDs of the AWS account groups that are allowed to use the Zero Trust Gateway (AWS only)"),
						"allowed_accounts": setIDsSchemaTypeCustom(nil, "IDs of the AWS accounts that are allowed to connect to the Zero Trust Gateway (AWS only)"),
						"iam_principals": {
							Type:        schema.TypeSet,
							Optional:    true,
							Description: "The IAM principals (users, groups or service accounts) that are allowed to connect to the Zero Trust Gateway (GCP only)",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"type": {
										Type:        schema.TypeString,
										Optional:    true,
										Description: "The type of the IAM principal: USER, GROUP or SERVICE_ACCOUNT",
									},
									"value": {
										Type:        schema.TypeString,
										Optional:    true,
										Description: "The email address of the user, group or service account",
									},
								},
							},
						},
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

// ztGatewaySkipCache runs a Create, Read, Update or Delete with a context that skips the
// SDK response cache, so every GET this resource sends reaches the API and Terraform state
// always reflects the gateway's current state. This is scoped to ztc_zero_trust_gateway:
// the provider-wide cache in config.go is unchanged, every other resource and data source
// (the ztc_zero_trust_gateway data source included) keeps using it, and the fresh responses
// are still written to the cache.
func ztGatewaySkipCache(f func(context.Context, *schema.ResourceData, interface{}) diag.Diagnostics) func(context.Context, *schema.ResourceData, interface{}) diag.Diagnostics {
	return func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
		return f(zscaler.ContextWithFreshCache(ctx), d, meta)
	}
}

// ztGatewaySkipCacheImport is ztGatewaySkipCache for the importer.
func ztGatewaySkipCacheImport(f schema.StateContextFunc) schema.StateContextFunc {
	return func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
		return f(zscaler.ContextWithFreshCache(ctx), d, meta)
	}
}

// resourceZeroTrustGatewayImport imports a gateway by numeric ID or by name.
func resourceZeroTrustGatewayImport(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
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
}

func resourceZeroTrustGatewayCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	ctx, cancel := context.WithTimeout(ctx, ztGatewayCreateTimeout)
	defer cancel()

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

	// The API provisions the gateway after the POST returns. Wait until it reports the
	// gateway healthy with its connection details, so resources that use
	// endpoint_service_name or intercept_deployment_group get a usable value. This runs
	// outside zeroTrustGatewayLock so a slow provisioning doesn't block other gateway writes.
	// The ID is already set, so if the wait fails Terraform keeps the gateway in state
	// (marked tainted) instead of losing track of it.
	getGateway := func(ctx context.Context, gatewayID int) (*ztgateway.ZtGateway, error) {
		return ztgateway.Get(ctx, service, gatewayID)
	}
	if err := waitForZtGatewayReady(ctx, getGateway, resp.ID); err != nil {
		return diag.FromErr(err)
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
	_ = d.Set("health_status", resp.HealthStatus)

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

	if principals := expandZtGatewayIamPrincipals(provDataMap["iam_principals"]); len(principals) > 0 {
		result.IamPrincipals = principals
		empty = false
	}

	if id, ok := expandZtGatewaySingleID(provDataMap["global_profile"]); ok {
		result.GlobalProfile = &ztgateway.GlobalProfile{ID: id}
		empty = false
	}

	if name, ok := provDataMap["location_name"].(string); ok && name != "" {
		result.LocationName = name
		empty = false
	}

	if enabled, ok := provDataMap["dr_testing_mode"].(bool); ok && enabled {
		result.DrTestingMode = true
		empty = false
	}

	if empty {
		return nil
	}
	return result
}

// expandZtGatewayIamPrincipals reads the GCP `iam_principals` blocks nested inside prov_data.
// Only type and value are sent; the API sets addedOn itself.
func expandZtGatewayIamPrincipals(v interface{}) []ztgateway.IamPrincipal {
	set, ok := v.(*schema.Set)
	if !ok || set == nil {
		return nil
	}
	var result []ztgateway.IamPrincipal
	for _, item := range set.List() {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		principalType, _ := m["type"].(string)
		value, _ := m["value"].(string)
		result = append(result, ztgateway.IamPrincipal{Type: principalType, Value: value})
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

	iamPrincipals := make([]interface{}, 0, len(provData.IamPrincipals))
	for _, p := range provData.IamPrincipals {
		iamPrincipals = append(iamPrincipals, map[string]interface{}{
			"type":  p.Type,
			"value": p.Value,
		})
	}

	globalProfileID := 0
	if provData.GlobalProfile != nil {
		globalProfileID = provData.GlobalProfile.ID
	}

	if locationTemplateID == 0 && len(accountGroupIDs) == 0 && len(allowedAccountIDs) == 0 && len(provData.AdditionalAwsAccounts) == 0 &&
		len(iamPrincipals) == 0 && globalProfileID == 0 && provData.LocationName == "" && !provData.DrTestingMode {
		return nil
	}

	return []map[string]interface{}{
		{
			"location_template":       flattenZtGatewaySingleID(locationTemplateID),
			"global_profile":          flattenZtGatewaySingleID(globalProfileID),
			"location_name":           provData.LocationName,
			"dr_testing_mode":         provData.DrTestingMode,
			"account_groups":          flattenZtGatewayIDsSet(accountGroupIDs),
			"allowed_accounts":        flattenZtGatewayIDsSet(allowedAccountIDs),
			"additional_aws_accounts": provData.AdditionalAwsAccounts,
			"iam_principals":          iamPrincipals,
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
//
// Every status read bypasses the SDK response cache (ContextWithFreshCache), because a cached
// status can be up to the cache TTL old: the check could miss pending changes, and the poll
// could keep seeing an activation in progress after it finished.
func activatePendingChangesBeforeZtGatewayWrite(ctx context.Context, client ztGatewayActivationClient, operation string) error {
	freshCtx := zscaler.ContextWithFreshCache(ctx)
	status, err := client.getStatus(freshCtx)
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
		status, err = client.getStatus(freshCtx)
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

// ztGatewayGetter reads one gateway. Create passes ztgateway.Get; tests pass a fake.
type ztGatewayGetter func(ctx context.Context, gatewayID int) (*ztgateway.ZtGateway, error)

// waitForZtGatewayReady polls a new gateway until it is ready (see ztGatewayIsReady). It
// stops when ctx ends, which for Create is ztGatewayCreateTimeout. Any read error
// stops the wait; the SDK already retries rate-limited and server errors.
//
// Each read bypasses the SDK response cache (ContextWithFreshCache). Otherwise every poll
// after the first gets the first status read for the whole cache TTL, and the wait sees the
// gateway ready up to that long after it is. The fresh response is still cached, so the Read
// after the wait gets the ready gateway.
func waitForZtGatewayReady(ctx context.Context, get ztGatewayGetter, gatewayID int) error {
	freshCtx := zscaler.ContextWithFreshCache(ctx)
	var last *ztgateway.ZtGateway
	for {
		gw, err := get(freshCtx, gatewayID)
		if err != nil {
			if ctx.Err() != nil {
				return ztGatewayReadyWaitEnded(ctx, gatewayID, last)
			}
			return fmt.Errorf("checking whether zero trust gateway %d is ready: %w", gatewayID, err)
		}
		last = gw
		if ztGatewayIsReady(gw) {
			log.Printf("[INFO] Zero trust gateway %d is ready (%s)", gatewayID, describeZtGatewayHealth(gw))
			return nil
		}

		log.Printf("[DEBUG] Waiting for zero trust gateway %d to become ready (%s)", gatewayID, describeZtGatewayHealth(gw))
		select {
		case <-ctx.Done():
			return ztGatewayReadyWaitEnded(ctx, gatewayID, last)
		case <-time.After(ztGatewayReadyPollInterval):
		}
	}
}

func ztGatewayReadyWaitEnded(ctx context.Context, gatewayID int, last *ztgateway.ZtGateway) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("zero trust gateway %d was created but wasn't ready within %s (%s). It is marked as tainted, so the next apply replaces it", gatewayID, ztGatewayCreateTimeout, describeZtGatewayHealth(last))
	}
	return fmt.Errorf("waiting for zero trust gateway %d to become ready: %w", gatewayID, ctx.Err())
}

// ztGatewayIsReady reports whether a gateway is healthy and has the connection details for
// its platform: endpointServiceName on AWS, interceptDeploymentGroup on GCP. Until the
// gateway is provisioned the API returns these as NOT_AVAILABLE.
func ztGatewayIsReady(gw *ztgateway.ZtGateway) bool {
	if gw == nil || !strings.EqualFold(gw.HealthStatus, "HEALTHY") {
		return false
	}
	switch strings.ToUpper(gw.Platform) {
	case "AWS":
		return ztGatewayValueAssigned(gw.EndpointServiceName)
	case "GCP":
		return ztGatewayValueAssigned(gw.InterceptDeploymentGroup)
	default:
		return ztGatewayValueAssigned(gw.EndpointServiceName) || ztGatewayValueAssigned(gw.InterceptDeploymentGroup)
	}
}

func ztGatewayValueAssigned(v string) bool {
	return v != "" && !strings.EqualFold(v, "NOT_AVAILABLE")
}

// describeZtGatewayHealth summarizes the fields the ready check looks at, for logs and errors.
func describeZtGatewayHealth(gw *ztgateway.ZtGateway) string {
	if gw == nil {
		return "no status returned"
	}
	return fmt.Sprintf("healthStatus=%s, platform=%s, endpointServiceName=%s, interceptDeploymentGroup=%s", gw.HealthStatus, gw.Platform, gw.EndpointServiceName, gw.InterceptDeploymentGroup)
}
