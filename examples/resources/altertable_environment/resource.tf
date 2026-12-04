resource "altertable_environment" "example" {
  name                  = "Production"
  cloud_provider        = "aws"
  cloud_provider_region = "eu-west-1"
  storage_provider      = "s3"
  storage_region        = "eu-west-1"
}
