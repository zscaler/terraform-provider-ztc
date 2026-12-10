package ztc

import (
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/zscaler/zscaler-sdk-go/v3/zscaler/ztw/services/common"
	ztgateway "github.com/zscaler/zscaler-sdk-go/v3/zscaler/ztw/services/zt_gateway"
)

// TestZtGatewayProvData_GcpIamPrincipalsRequest checks the provData a GCP gateway sends:
// the location template and the IAM principals with type and value only.
func TestZtGatewayProvData_GcpIamPrincipalsRequest(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceZeroTrustGateway().Schema, map[string]interface{}{
		"name":     "gcp-gw",
		"platform": "GCP",
		"region":   "us-central1",
		"prov_data": []interface{}{
			map[string]interface{}{
				"location_template": []interface{}{map[string]interface{}{"id": 42}},
				"iam_principals": []interface{}{
					map[string]interface{}{"type": "SERVICE_ACCOUNT", "value": "sa@project.iam.gserviceaccount.com"},
				},
			},
		},
	})

	req := expandZeroTrustGateway(d)
	got, err := json.Marshal(req.ProvData)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"locationTemplate":{"id":42},"iamPrincipals":[{"type":"SERVICE_ACCOUNT","value":"sa@project.iam.gserviceaccount.com"}]}`
	if string(got) != want {
		t.Errorf("provData = %s\nwant      %s", got, want)
	}
}

// TestZtGatewayProvData_GcpIamPrincipalsRead checks that a GCP gateway read back from the
// API sets iam_principals in state, without the API-assigned addedOn.
func TestZtGatewayProvData_GcpIamPrincipalsRead(t *testing.T) {
	provData := &ztgateway.ProvData{
		LocationTemplate: &ztgateway.LocationTemplate{ID: 42, Name: "Default"},
		IamPrincipals: []ztgateway.IamPrincipal{
			{Type: "USER", Value: "user@example.com", AddedOn: 1765000000000},
			{Type: "GROUP", Value: "group@example.com", AddedOn: 1765000000001},
		},
	}

	d := schema.TestResourceDataRaw(t, resourceZeroTrustGateway().Schema, map[string]interface{}{})
	if err := d.Set("prov_data", flattenZtGatewayProvData(provData)); err != nil {
		t.Fatalf("setting prov_data: %v", err)
	}

	if got := d.Get("prov_data.0.location_template.0.id").(int); got != 42 {
		t.Errorf("location_template id = %d, want 42", got)
	}
	principals := d.Get("prov_data.0.iam_principals").(*schema.Set).List()
	if len(principals) != 2 {
		t.Fatalf("iam_principals has %d items, want 2", len(principals))
	}
	seen := map[string]string{}
	for _, p := range principals {
		m := p.(map[string]interface{})
		seen[m["value"].(string)] = m["type"].(string)
		if _, ok := m["added_on"]; ok {
			t.Errorf("iam_principals item has added_on; it is API-assigned and not part of the resource")
		}
	}
	if seen["user@example.com"] != "USER" || seen["group@example.com"] != "GROUP" {
		t.Errorf("iam_principals = %v", seen)
	}
}

// TestZtGatewayProvData_AwsRequestUnchanged checks that an AWS gateway's provData is
// unchanged and carries no GCP fields.
func TestZtGatewayProvData_AwsRequestUnchanged(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceZeroTrustGateway().Schema, map[string]interface{}{
		"name":     "aws-gw",
		"platform": "AWS",
		"region":   "us-east-1",
		"prov_data": []interface{}{
			map[string]interface{}{
				"location_template":       []interface{}{map[string]interface{}{"id": 42}},
				"account_groups":          []interface{}{map[string]interface{}{"id": []interface{}{7}}},
				"additional_aws_accounts": []interface{}{"644370868001"},
			},
		},
	})

	got, err := json.Marshal(expandZeroTrustGateway(d).ProvData)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"accountGroups":[{"id":7}],"additionalAwsAccounts":["644370868001"],"locationTemplate":{"id":42}}`
	if string(got) != want {
		t.Errorf("provData = %s\nwant      %s", got, want)
	}
}

// TestZtGatewayProvData_SharedFieldsRequest checks that global_profile, location_name and
// dr_testing_mode are sent for both platforms.
func TestZtGatewayProvData_SharedFieldsRequest(t *testing.T) {
	for _, platform := range []string{"AWS", "GCP"} {
		d := schema.TestResourceDataRaw(t, resourceZeroTrustGateway().Schema, map[string]interface{}{
			"name":     "gw",
			"platform": platform,
			"prov_data": []interface{}{
				map[string]interface{}{
					"location_template": []interface{}{map[string]interface{}{"id": 42}},
					"global_profile":    []interface{}{map[string]interface{}{"id": 9}},
					"location_name":     "gw-location",
					"dr_testing_mode":   true,
				},
			},
		})

		got, err := json.Marshal(expandZeroTrustGateway(d).ProvData)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"drTestingMode":true,"globalProfile":{"id":9},"locationName":"gw-location","locationTemplate":{"id":42}}`
		if string(got) != want {
			t.Errorf("%s: provData = %s\nwant      %s", platform, got, want)
		}
	}
}

// TestZtGatewayProvData_SharedFieldsRead checks that global_profile, location_name and
// dr_testing_mode returned by the API are set in state.
func TestZtGatewayProvData_SharedFieldsRead(t *testing.T) {
	provData := &ztgateway.ProvData{
		LocationTemplate: &ztgateway.LocationTemplate{ID: 42},
		GlobalProfile:    &ztgateway.GlobalProfile{ID: 9, Name: "Global"},
		LocationName:     "gw-location",
		DrTestingMode:    true,
	}

	d := schema.TestResourceDataRaw(t, resourceZeroTrustGateway().Schema, map[string]interface{}{})
	if err := d.Set("prov_data", flattenZtGatewayProvData(provData)); err != nil {
		t.Fatalf("setting prov_data: %v", err)
	}

	if got := d.Get("prov_data.0.global_profile.0.id").(int); got != 9 {
		t.Errorf("global_profile id = %d, want 9", got)
	}
	if got := d.Get("prov_data.0.location_name").(string); got != "gw-location" {
		t.Errorf("location_name = %q, want gw-location", got)
	}
	if got := d.Get("prov_data.0.dr_testing_mode").(bool); !got {
		t.Errorf("dr_testing_mode = false, want true")
	}
}

func ztGatewayTestLocationTemplate() *ztgateway.LocationTemplate {
	return &ztgateway.LocationTemplate{
		ID:          42,
		Name:        "Default Location Template",
		Desc:        "default",
		Editable:    true,
		LastModTime: 1765000000,
		LastModUid:  &common.CommonIDNameExternalID{ID: 9001, Name: "admin", ExternalID: "ext-1"},
		Template: &ztgateway.Template{
			TemplatePrefix:                      "ztgw",
			XffForwardEnabled:                   true,
			AuthRequired:                        true,
			CautionEnabled:                      true,
			AupEnabled:                          true,
			AupTimeoutInDays:                    7,
			OfwEnabled:                          true,
			IpsControl:                          true,
			EnforceBandwidthControl:             true,
			UpBandwidth:                         10,
			DnBandwidth:                         20,
			DisplayTimeUnit:                     "HOUR",
			IdleTimeInMinutes:                   30,
			SurrogateIP:                         true,
			SurrogateIPEnforcedForKnownBrowsers: true,
			SurrogateRefreshTimeUnit:            "MINUTE",
			SurrogateRefreshTimeInMinutes:       15,
		},
	}
}

// TestZtGatewayProvData_DataSourceAllFields checks that the data source sets every
// provData field the API documents, for an AWS and a GCP gateway, including the full
// location template.
func TestZtGatewayProvData_DataSourceAllFields(t *testing.T) {
	cases := map[string]*ztgateway.ProvData{
		"AWS": {
			AccountGroups:         []ztgateway.AccountGroup{{ID: 11, Name: "group"}},
			AdditionalAwsAccounts: []string{"644370868001"},
			AllowedAccounts:       []ztgateway.AllowedAccount{{ID: 12, Name: "account"}},
			DrTestingMode:         true,
			GlobalProfile:         &ztgateway.GlobalProfile{ID: 13, Name: "global"},
			LocationName:          "aws-gw-location",
			LocationTemplate:      ztGatewayTestLocationTemplate(),
		},
		"GCP": {
			DrTestingMode:    true,
			GlobalProfile:    &ztgateway.GlobalProfile{ID: 13, Name: "global"},
			IamPrincipals:    []ztgateway.IamPrincipal{{AddedOn: 1765000000123, Type: "SERVICE_ACCOUNT", Value: "sa@p.iam.gserviceaccount.com"}},
			LocationName:     "gcp-gw-location",
			LocationTemplate: ztGatewayTestLocationTemplate(),
		},
	}

	for platform, provData := range cases {
		d := schema.TestResourceDataRaw(t, dataSourceZeroTrustGateway().Schema, map[string]interface{}{})
		if err := d.Set("prov_data", flattenZtGatewayProvDataDetails(provData)); err != nil {
			t.Fatalf("%s: setting prov_data: %v", platform, err)
		}

		want := map[string]interface{}{
			"prov_data.0.dr_testing_mode":                                                         true,
			"prov_data.0.global_profile.0.id":                                                     13,
			"prov_data.0.global_profile.0.name":                                                   "global",
			"prov_data.0.location_template.0.id":                                                  42,
			"prov_data.0.location_template.0.name":                                                "Default Location Template",
			"prov_data.0.location_template.0.desc":                                                "default",
			"prov_data.0.location_template.0.editable":                                            true,
			"prov_data.0.location_template.0.last_mod_time":                                       1765000000,
			"prov_data.0.location_template.0.template.0.template_prefix":                          "ztgw",
			"prov_data.0.location_template.0.template.0.xff_forward_enabled":                      true,
			"prov_data.0.location_template.0.template.0.auth_required":                            true,
			"prov_data.0.location_template.0.template.0.caution_enabled":                          true,
			"prov_data.0.location_template.0.template.0.aup_enabled":                              true,
			"prov_data.0.location_template.0.template.0.aup_timeout_in_days":                      7,
			"prov_data.0.location_template.0.template.0.ofw_enabled":                              true,
			"prov_data.0.location_template.0.template.0.ips_control":                              true,
			"prov_data.0.location_template.0.template.0.enforce_bandwidth_control":                true,
			"prov_data.0.location_template.0.template.0.up_bandwidth":                             10,
			"prov_data.0.location_template.0.template.0.dn_bandwidth":                             20,
			"prov_data.0.location_template.0.template.0.display_time_unit":                        "HOUR",
			"prov_data.0.location_template.0.template.0.idle_time_in_minutes":                     30,
			"prov_data.0.location_template.0.template.0.surrogate_ip":                             true,
			"prov_data.0.location_template.0.template.0.surrogate_ip_enforced_for_known_browsers": true,
			"prov_data.0.location_template.0.template.0.surrogate_refresh_time_unit":              "MINUTE",
			"prov_data.0.location_template.0.template.0.surrogate_refresh_time_in_minutes":        15,
		}
		if platform == "AWS" {
			want["prov_data.0.location_name"] = "aws-gw-location"
			want["prov_data.0.account_groups.0.id"] = 11
			want["prov_data.0.allowed_accounts.0.id"] = 12
			want["prov_data.0.additional_aws_accounts.0"] = "644370868001"
			want["prov_data.0.iam_principals.#"] = 0
		} else {
			want["prov_data.0.location_name"] = "gcp-gw-location"
			want["prov_data.0.iam_principals.0.type"] = "SERVICE_ACCOUNT"
			want["prov_data.0.iam_principals.0.value"] = "sa@p.iam.gserviceaccount.com"
			want["prov_data.0.iam_principals.0.added_on"] = 1765000000123
			want["prov_data.0.account_groups.#"] = 0
		}
		for key, w := range want {
			if got := d.Get(key); got != w {
				t.Errorf("%s: %s = %v (%T), want %v", platform, key, got, got, w)
			}
		}

		uids := d.Get("prov_data.0.location_template.0.last_mod_uid").(*schema.Set).List()
		if len(uids) != 1 {
			t.Fatalf("%s: location_template last_mod_uid has %d items, want 1", platform, len(uids))
		}
		uid := uids[0].(map[string]interface{})
		if uid["id"] != 9001 || uid["name"] != "admin" || uid["external_id"] != "ext-1" {
			t.Errorf("%s: location_template last_mod_uid = %v", platform, uid)
		}
	}
}
