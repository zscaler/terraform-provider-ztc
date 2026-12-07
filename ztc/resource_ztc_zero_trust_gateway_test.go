package ztc

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/zscaler/terraform-provider-ztc/ztc/common/resourcetype"
	"github.com/zscaler/terraform-provider-ztc/ztc/common/testing/method"
	"github.com/zscaler/terraform-provider-ztc/ztc/common/testing/variable"
	ztgateway "github.com/zscaler/zscaler-sdk-go/v3/zscaler/ztw/services/zt_gateway"
)

func TestAccResourceZeroTrustGateway_Basic(t *testing.T) {
	var gateway ztgateway.ZtGateway
	resourceTypeAndName, _, generatedName := method.GenerateRandomSourcesTypeAndName(resourcetype.ZeroTrustGateway)

	initialName := "tf-acc-test-" + generatedName
	updatedName := "tf-acc-updated-" + generatedName

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: testAccCheckZeroTrustGatewayDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccCheckZeroTrustGatewayConfigure(resourceTypeAndName, initialName, variable.ZeroTrustGatewayPlatform, variable.ZeroTrustGatewayRegion),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckZeroTrustGatewayExists(resourceTypeAndName, &gateway),
					resource.TestCheckResourceAttr(resourceTypeAndName, "name", initialName),
					resource.TestCheckResourceAttr(resourceTypeAndName, "platform", variable.ZeroTrustGatewayPlatform),
					resource.TestCheckResourceAttr(resourceTypeAndName, "region", variable.ZeroTrustGatewayRegion),
					resource.TestCheckResourceAttr(resourceTypeAndName, "availability_zone_ids.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceTypeAndName, "availability_zone_ids.*", variable.ZeroTrustGatewayAZ1),
					resource.TestCheckTypeSetElemAttr(resourceTypeAndName, "availability_zone_ids.*", variable.ZeroTrustGatewayAZ2),
					resource.TestCheckResourceAttr(resourceTypeAndName, "prov_data.#", "1"),
					resource.TestCheckResourceAttr(resourceTypeAndName, "prov_data.0.location_template.0.id", strconv.Itoa(variable.ZeroTrustGatewayLocationTemplateID)),
					// Create waits for the gateway to be ready, so it must already report healthy.
					resource.TestMatchResourceAttr(resourceTypeAndName, "health_status", regexp.MustCompile(`(?i)^healthy$`)),
				),
			},

			// Update test
			{
				Config: testAccCheckZeroTrustGatewayConfigure(resourceTypeAndName, updatedName, variable.ZeroTrustGatewayPlatform, variable.ZeroTrustGatewayRegion),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckZeroTrustGatewayExists(resourceTypeAndName, &gateway),
					resource.TestCheckResourceAttr(resourceTypeAndName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceTypeAndName, "platform", variable.ZeroTrustGatewayPlatform),
					resource.TestCheckResourceAttr(resourceTypeAndName, "region", variable.ZeroTrustGatewayRegion),
					resource.TestCheckResourceAttr(resourceTypeAndName, "availability_zone_ids.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceTypeAndName, "availability_zone_ids.*", variable.ZeroTrustGatewayAZ1),
					resource.TestCheckTypeSetElemAttr(resourceTypeAndName, "availability_zone_ids.*", variable.ZeroTrustGatewayAZ2),
					resource.TestCheckResourceAttr(resourceTypeAndName, "prov_data.#", "1"),
					resource.TestCheckResourceAttr(resourceTypeAndName, "prov_data.0.location_template.0.id", strconv.Itoa(variable.ZeroTrustGatewayLocationTemplateID)),
				),
			},
			// Import test
			{
				ResourceName:      resourceTypeAndName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckZeroTrustGatewayDestroy(s *terraform.State) error {
	apiClient := testAccProvider.Meta().(*Client)
	service := apiClient.Service

	for _, rs := range s.RootModule().Resources {
		if rs.Type != resourcetype.ZeroTrustGateway {
			continue
		}

		id, err := strconv.Atoi(rs.Primary.ID)
		if err != nil {
			log.Println("Failed in conversion with error:", err)
			return err
		}

		rule, err := ztgateway.Get(context.Background(), service, id)

		if err == nil {
			return fmt.Errorf("id %d already exists", id)
		}

		if rule != nil {
			return fmt.Errorf("zero trust gateway with id %d exists and wasn't destroyed", id)
		}
	}

	return nil
}

func testAccCheckZeroTrustGatewayExists(resource string, gateway *ztgateway.ZtGateway) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		rs, ok := state.RootModule().Resources[resource]
		if !ok {
			return fmt.Errorf("didn't find resource: %s", resource)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no record ID is set")
		}

		id, err := strconv.Atoi(rs.Primary.ID)
		if err != nil {
			log.Println("Failed in conversion with error:", err)
			return err
		}

		apiClient := testAccProvider.Meta().(*Client)
		service := apiClient.Service

		receivedGateway, err := ztgateway.Get(context.Background(), service, id)
		if err != nil {
			return fmt.Errorf("failed fetching resource %s. Recevied error: %s", resource, err)
		}
		*gateway = *receivedGateway

		return nil
	}
}

func testAccCheckZeroTrustGatewayConfigure(resourceTypeAndName, generatedName, platform, region string) string {
	resourceName := strings.Split(resourceTypeAndName, ".")[1]

	return fmt.Sprintf(`
resource "%s" "%s" {
  name                  = "%s"
  platform              = "%s"
  region                = "%s"
  availability_zone_ids = ["%s", "%s"]
  prov_data {
    location_template {
      id = %d
    }
  }
}

data "%s" "%s" {
  id = "${%s.%s.id}"
}
`,
		resourcetype.ZeroTrustGateway,
		resourceName,
		generatedName,
		platform,
		region,
		variable.ZeroTrustGatewayAZ1,
		variable.ZeroTrustGatewayAZ2,
		variable.ZeroTrustGatewayLocationTemplateID,

		resourcetype.ZeroTrustGateway,
		resourceName,

		resourcetype.ZeroTrustGateway,
		resourceName,
	)
}
