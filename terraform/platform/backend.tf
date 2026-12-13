terraform {
  backend "s3" {
    bucket       = "togglemaster-tfstate-614246529551"
    key          = "platform/terraform.tfstate"
    region       = "us-east-1"
    encrypt      = true
    use_lockfile = true
  }
}
