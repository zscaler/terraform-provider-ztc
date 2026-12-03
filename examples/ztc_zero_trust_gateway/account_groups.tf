data "ztc_location_template" "this" {
  name = "Default Location Template"
}

data "ztc_account_groups" "this" {
  name = "AWS_Account_Group01"
}

resource "ztc_zero_trust_gateway" "with_account_groups" {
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
  value = ztc_zero_trust_gateway.with_account_groups.endpoint_service_name
}
