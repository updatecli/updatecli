terraform {
  source = "${local.base_source_url}//modules/vpc-endpoints"
}

locals {
  base_source_url = "git::https://github.com/terraform-aws-modules/terraform-aws-vpc.git"
}
