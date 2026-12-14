data "ztc_location_template" "this" {
  name = "Default Location Template"
}

resource "ztc_zero_trust_gateway" "gcp" {
  name                  = "Example GCP Zero Trust Gateway"
  platform              = "GCP"
  region                = "us-central1"
  availability_zone_ids = ["us-central1-a", "us-central1-b"]

  prov_data {
    location_template {
      id = data.ztc_location_template.this.id
    }

    iam_principals {
      type  = "SERVICE_ACCOUNT"
      value = "workload@example-project.iam.gserviceaccount.com"
    }

    iam_principals {
      type  = "GROUP"
      value = "network-admins@example.com"
    }
  }
}
