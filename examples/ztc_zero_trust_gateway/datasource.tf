data "ztc_zero_trust_gateway" "example" {
  name = "Example Zero Trust Gateway"
}

output "ztc_zero_trust_gateway_endpoint_service_name" {
  value = data.ztc_zero_trust_gateway.example.endpoint_service_name
}
