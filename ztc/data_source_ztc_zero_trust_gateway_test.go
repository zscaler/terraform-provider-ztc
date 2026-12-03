package ztc

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/zscaler/terraform-provider-ztc/ztc/common/resourcetype"
	"github.com/zscaler/terraform-provider-ztc/ztc/common/testing/method"
	"github.com/zscaler/terraform-provider-ztc/ztc/common/testing/variable"
)

func TestAccDataSourceZeroTrustGateway_Basic(t *testing.T) {
	resourceTypeAndName, dataSourceTypeAndName, generatedName := method.GenerateRandomSourcesTypeAndName(resourcetype.ZeroTrustGateway)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: testAccCheckZeroTrustGatewayDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccCheckZeroTrustGatewayConfigure(resourceTypeAndName, generatedName, variable.ZeroTrustGatewayPlatform, variable.ZeroTrustGatewayRegion),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(dataSourceTypeAndName, "id", resourceTypeAndName, "id"),
					resource.TestCheckResourceAttrPair(dataSourceTypeAndName, "name", resourceTypeAndName, "name"),
					resource.TestCheckResourceAttrPair(dataSourceTypeAndName, "platform", resourceTypeAndName, "platform"),
					resource.TestCheckResourceAttrPair(dataSourceTypeAndName, "region", resourceTypeAndName, "region"),
					resource.TestCheckResourceAttrPair(dataSourceTypeAndName, "availability_zone_ids.#", resourceTypeAndName, "availability_zone_ids.#"),
					resource.TestCheckResourceAttrPair(dataSourceTypeAndName, "prov_data.0.location_template.0.id", resourceTypeAndName, "prov_data.0.location_template.0.id"),
				),
			},
		},
	})
}
