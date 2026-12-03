data "ztc_location_template" "this" {
  name = "Example Location Template"
}

resource "ztc_zero_trust_gateway" "example" {
  name                  = "Example Zero Trust Gateway"
  platform              = "AWS"
  region                = "us-east-1"
  availability_zone_ids = ["use1-az1", "use1-az2"]

  prov_data {
    location_template {
      id = data.ztc_location_template.this.id
    }
  }
}
