package ztc

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	ztgateway "github.com/zscaler/zscaler-sdk-go/v3/zscaler/ztw/services/zt_gateway"
)

func dataSourceZeroTrustGateway() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceZeroTrustGatewayRead,
		Schema: map[string]*schema.Schema{
			"id": {
				Type:        schema.TypeInt,
				Computed:    true,
				Optional:    true,
				Description: "A unique identifier assigned to the Zero Trust Gateway",
			},
			"name": {
				Type:        schema.TypeString,
				Computed:    true,
				Optional:    true,
				Description: "The name of the Zero Trust Gateway",
			},
			"platform": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The cloud platform where the Zero Trust Gateway is deployed",
			},
			"region": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The cloud region where the Zero Trust Gateway is deployed",
			},
			"availability_zone_ids": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "The IDs of the availability zones where the Zero Trust Gateway is deployed",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"intercept_deployment_group": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The intercept deployment group associated with the Zero Trust Gateway",
			},
			"health_status": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The health status of the Zero Trust Gateway",
			},
			"endpoint_service_name": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The name of the endpoint service exposed by the Zero Trust Gateway",
			},
			"endpoints_count": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The number of endpoints connected to the Zero Trust Gateway",
			},
			"intercept_endpoint_groups_count": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The number of intercept endpoint groups associated with the Zero Trust Gateway",
			},
			"egress_ips": {
				Type:        schema.TypeMap,
				Computed:    true,
				Description: "The egress IP addresses of the Zero Trust Gateway",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"endpoints": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "The endpoints connected to the Zero Trust Gateway",
				Elem: &schema.Schema{
					Type: schema.TypeMap,
					Elem: &schema.Schema{
						Type: schema.TypeString,
					},
				},
			},
			"intercept_endpoint_groups": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "The intercept endpoint groups associated with the Zero Trust Gateway",
				Elem: &schema.Schema{
					Type: schema.TypeMap,
					Elem: &schema.Schema{
						Type: schema.TypeString,
					},
				},
			},
			"create_time": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Time when the Zero Trust Gateway was created",
			},
			"last_mod_time": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Time when the Zero Trust Gateway was last modified",
			},
			"last_mod_uid": UIDNameSchemaLite(),
			"prov_data": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Provisioning details of the Zero Trust Gateway",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"location_name": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The name of the location created for the Zero Trust Gateway",
						},
						"dr_testing_mode": {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: "Whether disaster recovery testing mode is enabled for the Zero Trust Gateway",
						},
						"additional_aws_accounts": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "Additional AWS account IDs that are allowed to connect to the Zero Trust Gateway",
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
						},
						"account_groups":    dataSourceZtGatewayIDNameSchema("The account groups that are allowed to use the Zero Trust Gateway"),
						"allowed_accounts":  dataSourceZtGatewayIDNameSchema("The public cloud accounts that are allowed to use the Zero Trust Gateway"),
						"global_profile":    dataSourceZtGatewayIDNameSchema("The global profile associated with the Zero Trust Gateway"),
						"location_template": dataSourceZtGatewayLocationTemplateSchema(),
						"iam_principals": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "IAM principals that are allowed to connect to the Zero Trust Gateway endpoint service",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"type": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The type of the IAM principal",
									},
									"value": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The value of the IAM principal",
									},
									"added_on": {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "Time when the IAM principal was added",
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func dataSourceZtGatewayIDNameSchema(desc string) *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeList,
		Computed:    true,
		Description: desc,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"id": {
					Type:     schema.TypeInt,
					Computed: true,
				},
				"name": {
					Type:     schema.TypeString,
					Computed: true,
				},
			},
		},
	}
}

// dataSourceZtGatewayLocationTemplateSchema describes the location template the API returns
// inside a gateway's provData, with all of its settings.
func dataSourceZtGatewayLocationTemplateSchema() *schema.Schema {
	computedString := func(desc string) *schema.Schema {
		return &schema.Schema{Type: schema.TypeString, Computed: true, Description: desc}
	}
	computedBool := func(desc string) *schema.Schema {
		return &schema.Schema{Type: schema.TypeBool, Computed: true, Description: desc}
	}
	computedInt := func(desc string) *schema.Schema {
		return &schema.Schema{Type: schema.TypeInt, Computed: true, Description: desc}
	}

	return &schema.Schema{
		Type:        schema.TypeList,
		Computed:    true,
		Description: "The location template applied to the location created for the Zero Trust Gateway",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"id":            computedInt("Identifier of the location template"),
				"name":          computedString("Name of the location template"),
				"desc":          computedString("Description of the location template"),
				"editable":      computedBool("Whether the location template can be edited"),
				"last_mod_time": computedInt("Time when the location template was last modified"),
				"last_mod_uid":  UIDNameSchema(),
				"template": {
					Type:        schema.TypeList,
					Computed:    true,
					Description: "The location settings the template applies",
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"template_prefix":           computedString("Prefix of the names of locations created from the template"),
							"xff_forward_enabled":       computedBool("Whether traffic is passed to the Zscaler cloud in the X-Forwarded-For header"),
							"auth_required":             computedBool("Whether authentication is enforced"),
							"caution_enabled":           computedBool("Whether Caution is enabled"),
							"aup_enabled":               computedBool("Whether the Acceptable Use Policy (AUP) is enabled"),
							"aup_timeout_in_days":       computedInt("How often, in days, the AUP is shown"),
							"ofw_enabled":               computedBool("Whether the firewall is enabled"),
							"ips_control":               computedBool("Whether IPS is enabled"),
							"enforce_bandwidth_control": computedBool("Whether bandwidth limits are enforced"),
							"up_bandwidth":              computedInt("Upload bandwidth limit. 0 means no limit"),
							"dn_bandwidth":              computedInt("Download bandwidth limit. 0 means no limit"),
							"display_time_unit":         computedString("Time unit used to display the idle time: MINUTE, HOUR or DAY"),
							"idle_time_in_minutes":      computedInt("Idle time, in minutes, after which a user is logged out"),
							"surrogate_ip":              computedBool("Whether IP Surrogate is enabled"),
							"surrogate_ip_enforced_for_known_browsers": computedBool("Whether IP Surrogate is enforced for known browsers"),
							"surrogate_refresh_time_unit":              computedString("Time unit of the IP Surrogate refresh time: MINUTE, HOUR or DAY"),
							"surrogate_refresh_time_in_minutes":        computedInt("IP Surrogate refresh time, in minutes"),
						},
					},
				},
			},
		},
	}
}

func flattenZtGatewayLocationTemplateDetails(lt *ztgateway.LocationTemplate) []interface{} {
	if lt == nil || lt.ID == 0 {
		return nil
	}
	var template []interface{}
	if t := lt.Template; t != nil {
		template = []interface{}{
			map[string]interface{}{
				"template_prefix":           t.TemplatePrefix,
				"xff_forward_enabled":       t.XffForwardEnabled,
				"auth_required":             t.AuthRequired,
				"caution_enabled":           t.CautionEnabled,
				"aup_enabled":               t.AupEnabled,
				"aup_timeout_in_days":       t.AupTimeoutInDays,
				"ofw_enabled":               t.OfwEnabled,
				"ips_control":               t.IpsControl,
				"enforce_bandwidth_control": t.EnforceBandwidthControl,
				"up_bandwidth":              t.UpBandwidth,
				"dn_bandwidth":              t.DnBandwidth,
				"display_time_unit":         t.DisplayTimeUnit,
				"idle_time_in_minutes":      t.IdleTimeInMinutes,
				"surrogate_ip":              t.SurrogateIP,
				"surrogate_ip_enforced_for_known_browsers": t.SurrogateIPEnforcedForKnownBrowsers,
				"surrogate_refresh_time_unit":              t.SurrogateRefreshTimeUnit,
				"surrogate_refresh_time_in_minutes":        t.SurrogateRefreshTimeInMinutes,
			},
		}
	}
	var lastModUid []map[string]interface{}
	if lt.LastModUid != nil {
		lastModUid = flattenGeneralPurpose(lt.LastModUid)
	}
	return []interface{}{
		map[string]interface{}{
			"id":            lt.ID,
			"name":          lt.Name,
			"desc":          lt.Desc,
			"editable":      lt.Editable,
			"last_mod_time": lt.LastModTime,
			"last_mod_uid":  lastModUid,
			"template":      template,
		},
	}
}

func dataSourceZeroTrustGatewayRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	zClient := meta.(*Client)
	service := zClient.Service

	var resp *ztgateway.ZtGateway
	id, ok := getIntFromResourceData(d, "id")
	if ok {
		log.Printf("[INFO] Getting data for ztc zero trust gateway id: %d\n", id)
		res, err := ztgateway.Get(ctx, service, id)
		if err != nil {
			return diag.FromErr(err)
		}
		resp = res
	}
	name, _ := d.Get("name").(string)
	if resp == nil && name != "" {
		log.Printf("[INFO] Getting data for ztc zero trust gateway name: %s\n", name)
		res, err := ztgateway.GetZtGatewayByName(ctx, service, name)
		if err != nil {
			return diag.FromErr(err)
		}
		resp = res
	}

	if resp != nil {
		d.SetId(fmt.Sprintf("%d", resp.ID))
		_ = d.Set("name", resp.Name)
		_ = d.Set("platform", resp.Platform)
		_ = d.Set("region", resp.Region)
		_ = d.Set("availability_zone_ids", resp.AvailabilityZoneIds)
		_ = d.Set("intercept_deployment_group", resp.InterceptDeploymentGroup)
		_ = d.Set("health_status", resp.HealthStatus)
		_ = d.Set("endpoint_service_name", resp.EndpointServiceName)
		_ = d.Set("endpoints_count", resp.EndpointsCount)
		_ = d.Set("intercept_endpoint_groups_count", resp.InterceptEndpointGroupsCount)
		_ = d.Set("create_time", resp.CreateTime)
		_ = d.Set("last_mod_time", resp.LastModTime)

		if err := d.Set("egress_ips", flattenZtGatewayAnyMap(resp.EgressIPs)); err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("endpoints", flattenZtGatewayAnyMapList(resp.Endpoints)); err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("intercept_endpoint_groups", flattenZtGatewayAnyMapList(resp.InterceptEndpointGroups)); err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("last_mod_uid", flattenZtGatewayLastModUid(resp.LastModUid)); err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("prov_data", flattenZtGatewayProvDataDetails(resp.ProvData)); err != nil {
			return diag.FromErr(err)
		}
	} else {
		return diag.FromErr(fmt.Errorf("couldn't find any zero trust gateway with name '%s' or id '%d'", name, id))
	}

	return nil
}

func flattenZtGatewayProvDataDetails(provData *ztgateway.ProvData) []map[string]interface{} {
	if provData == nil {
		return nil
	}

	accountGroups := make([]interface{}, 0, len(provData.AccountGroups))
	for _, item := range provData.AccountGroups {
		accountGroups = append(accountGroups, map[string]interface{}{"id": item.ID, "name": item.Name})
	}
	allowedAccounts := make([]interface{}, 0, len(provData.AllowedAccounts))
	for _, item := range provData.AllowedAccounts {
		allowedAccounts = append(allowedAccounts, map[string]interface{}{"id": item.ID, "name": item.Name})
	}

	var globalProfile []interface{}
	if provData.GlobalProfile != nil {
		globalProfile = flattenZtGatewayIDName(provData.GlobalProfile.ID, provData.GlobalProfile.Name)
	}
	locationTemplate := flattenZtGatewayLocationTemplateDetails(provData.LocationTemplate)

	return []map[string]interface{}{
		{
			"location_name":           provData.LocationName,
			"dr_testing_mode":         provData.DrTestingMode,
			"additional_aws_accounts": provData.AdditionalAwsAccounts,
			"account_groups":          accountGroups,
			"allowed_accounts":        allowedAccounts,
			"global_profile":          globalProfile,
			"location_template":       locationTemplate,
			"iam_principals":          flattenZtGatewayIamPrincipals(provData.IamPrincipals),
		},
	}
}

func flattenZtGatewayIDName(id int, name string) []interface{} {
	if id == 0 {
		return nil
	}
	return []interface{}{
		map[string]interface{}{
			"id":   id,
			"name": name,
		},
	}
}

func flattenZtGatewayIamPrincipals(principals []ztgateway.IamPrincipal) []interface{} {
	if len(principals) == 0 {
		return nil
	}
	result := make([]interface{}, 0, len(principals))
	for _, p := range principals {
		result = append(result, map[string]interface{}{
			"type":     p.Type,
			"value":    p.Value,
			"added_on": p.AddedOn,
		})
	}
	return result
}

func flattenZtGatewayLastModUid(uid *ztgateway.LastModUid) []interface{} {
	if uid == nil || uid.ID == 0 {
		return nil
	}
	return []interface{}{
		map[string]interface{}{
			"id":   uid.ID,
			"name": uid.Name,
		},
	}
}

// flattenZtGatewayAnyMap converts a free-form API object into a map of strings.
// String values are kept as-is; any other value is JSON-encoded.
func flattenZtGatewayAnyMap(in map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(in))
	for k, v := range in {
		switch val := v.(type) {
		case nil:
			out[k] = ""
		case string:
			out[k] = val
		default:
			b, err := json.Marshal(val)
			if err != nil {
				out[k] = fmt.Sprintf("%v", val)
				continue
			}
			out[k] = string(b)
		}
	}
	return out
}

func flattenZtGatewayAnyMapList(in []map[string]interface{}) []interface{} {
	if len(in) == 0 {
		return nil
	}
	out := make([]interface{}, 0, len(in))
	for _, item := range in {
		out = append(out, flattenZtGatewayAnyMap(item))
	}
	return out
}
